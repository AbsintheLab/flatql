package execute

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/testbody"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// Fixture types.

type Post struct {
	Title string
}

type User struct {
	ID     int32
	Name   string
	Friend *User
}

type UserInput struct {
	ID int32
}

// problem is an RFC 9457 error as users write it: duck-typed through json tags.
type problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance"`
}

func (p *problem) Error() string { return p.Title }

// failure is the user's Failure pattern: the error travels inside the output.
type failure struct{ err error }

func (f failure) Failed() error { return f.err }

// Fixture data: ann and bob share one friend pointer, so dan is one parent value.
func fixtureUsers() []User {
	dan := &User{ID: 4, Name: "dan"}
	return []User{{ID: 1, Name: "ann", Friend: dan}, {ID: 2, Name: "bob", Friend: dan}, {ID: 3, Name: "cid"}}
}

// recorder logs every Perform call, so tests can assert calls, batches and order.
type recorder struct {
	mu     sync.Mutex
	calls  []string
	cancel context.CancelFunc
}

func (r *recorder) add(format string, a ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, fmt.Sprintf(format, a...))
}

func (r *recorder) log() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.calls, " ")
}

type ctxKey struct{}

// Root use cases.

type userOut struct {
	failure
	Data User
}
type usersOut struct{ Data []User }
type nullableOut struct{ Data []*User }

type getUser struct{ rec *recorder }
type listUsers struct{ rec *recorder }
type nullableUsers struct{ rec *recorder }
type failUser struct{ rec *recorder }
type typedNilUser struct{ rec *recorder }
type plainFailUser struct{ rec *recorder }
type boomUser struct{ rec *recorder }
type cancelUser struct{ rec *recorder }
type logUser struct{ rec *recorder }

func (u getUser) Perform(ctx context.Context, in UserInput) userOut {
	u.rec.add("user(%d,%v)", in.ID, ctx.Value(ctxKey{}))
	return userOut{Data: User{ID: in.ID, Name: fmt.Sprintf("u%d", in.ID)}}
}

func (u listUsers) Perform(context.Context, struct{}) usersOut {
	u.rec.add("users")
	return usersOut{Data: fixtureUsers()}
}

func (u nullableUsers) Perform(context.Context, struct{}) nullableOut {
	u.rec.add("nullable")
	return nullableOut{Data: []*User{{Name: "ann"}, nil}}
}

func (u failUser) Perform(context.Context, struct{}) userOut {
	u.rec.add("fail")
	return userOut{failure: failure{&problem{Type: "about:blank", Title: "Not Found", Status: 404, Detail: "no user", Instance: "/u/9"}}}
}

func (u typedNilUser) Perform(context.Context, struct{}) userOut {
	u.rec.add("typedNil")
	var p *problem
	return userOut{failure: failure{p}, Data: User{Name: "ok"}}
}

func (u plainFailUser) Perform(context.Context, struct{}) userOut {
	u.rec.add("plain")
	return userOut{failure: failure{fmt.Errorf("db: %w", context.DeadlineExceeded)}}
}

func (u boomUser) Perform(context.Context, struct{}) userOut {
	u.rec.add("boom")
	panic("kaboom")
}

func (u cancelUser) Perform(context.Context, struct{}) userOut {
	u.rec.add("cancel")
	u.rec.cancel()
	return userOut{Data: User{Name: "c"}}
}

func (u logUser) Perform(_ context.Context, in UserInput) userOut {
	u.rec.add("log(%d)", in.ID)
	return userOut{Data: User{ID: in.ID}}
}

// Outputs reporting a success status through HTTPStatus().

type createdOut struct{ Data User }
type teapotOut struct{ Data User }
type pointerStatusOut struct{ Data User }

func (createdOut) HTTPStatus() int        { return 201 }
func (teapotOut) HTTPStatus() int         { return 418 } // not 2xx: ignored
func (*pointerStatusOut) HTTPStatus() int { return 202 } // pointer receiver: ignored

type createUserStatus struct{ rec *recorder }
type teapotUser struct{ rec *recorder }
type pointerStatusUser struct{ rec *recorder }

func (u createUserStatus) Perform(context.Context, struct{}) createdOut {
	u.rec.add("create")
	return createdOut{Data: User{Name: "new"}}
}

func (u teapotUser) Perform(context.Context, struct{}) teapotOut {
	u.rec.add("teapot")
	return teapotOut{}
}

func (u pointerStatusUser) Perform(context.Context, struct{}) pointerStatusOut {
	u.rec.add("pointerStatus")
	return pointerStatusOut{}
}

// Resolvers: each receives the whole batch of parents.

type postsOut struct {
	failure
	Data [][]Post
}
type authorOut struct{ Data []User }

type postsByUsers struct{ rec *recorder }
type badByUsers struct{ rec *recorder }
type shortByUsers struct{ rec *recorder }
type panicByUsers struct{ rec *recorder }
type authorByPosts struct{ rec *recorder }

func names(users []User) string {
	n := make([]string, len(users))
	for i, u := range users {
		n[i] = u.Name
	}
	return strings.Join(n, ",")
}

func (r postsByUsers) Perform(_ context.Context, users []User) postsOut {
	r.rec.add("posts[%s]", names(users))
	out := make([][]Post, len(users))
	for i, u := range users {
		out[i] = []Post{{Title: u.Name + "-1"}, {Title: u.Name + "-2"}}
	}
	return postsOut{Data: out}
}

func (r badByUsers) Perform(_ context.Context, users []User) postsOut {
	r.rec.add("bad[%s]", names(users))
	return postsOut{failure: failure{&problem{Title: "Gone", Status: 410}}}
}

func (r shortByUsers) Perform(_ context.Context, users []User) postsOut {
	r.rec.add("short[%s]", names(users))
	return postsOut{Data: make([][]Post, len(users)-1)}
}

func (r panicByUsers) Perform(_ context.Context, users []User) postsOut {
	r.rec.add("panics[%s]", names(users))
	panic("resolver kaboom")
}

func (r authorByPosts) Perform(_ context.Context, posts []Post) authorOut {
	t := make([]string, len(posts))
	out := make([]User, len(posts))
	for i, p := range posts {
		t[i] = p.Title
		out[i] = User{Name: "by-" + p.Title}
	}
	r.rec.add("author[%s]", strings.Join(t, ","))
	return authorOut{Data: out}
}

// fixture is the schema, its plans and the recorder every use case writes to.
type fixture struct {
	t      testing.TB
	rec    *recorder
	schema *reflection.Schema
	user   *reflection.Plan
	post   *reflection.Plan
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	rec := &recorder{cancel: func() {}}
	s := reflection.New()
	for _, err := range []error{
		s.AddQuery("user", getUser{rec}),
		s.AddQuery("users", listUsers{rec}),
		s.AddQuery("nullable", nullableUsers{rec}),
		s.AddQuery("fail", failUser{rec}),
		s.AddQuery("typedNil", typedNilUser{rec}),
		s.AddQuery("plain", plainFailUser{rec}),
		s.AddQuery("boom", boomUser{rec}),
		s.AddQuery("cancel", cancelUser{rec}),
		s.AddMutation("log", logUser{rec}),
		s.AddMutation("create", createUserStatus{rec}),
		s.AddQuery("teapot", teapotUser{rec}),
		s.AddQuery("pointerStatus", pointerStatusUser{rec}),
		s.AddField("User.posts", postsByUsers{rec}),
		s.AddField("User.bad", badByUsers{rec}),
		s.AddField("User.short", shortByUsers{rec}),
		s.AddField("User.panics", panicByUsers{rec}),
		s.AddField("Post.author", authorByPosts{rec}),
		// The function form (D-17): the same cases as plain functions.
		s.AddQuery("fnUser", func(_ context.Context, in UserInput) (User, error) {
			rec.add("fnUser(%d)", in.ID)
			return User{ID: in.ID, Name: fmt.Sprintf("u%d", in.ID)}, nil
		}),
		s.AddQuery("fnFail", func(context.Context, struct{}) (User, error) {
			rec.add("fnFail")
			return User{}, &problem{Title: "Not Found", Status: 404}
		}),
		s.AddQuery("fnTypedNil", func(context.Context, struct{}) (User, error) {
			rec.add("fnTypedNil")
			var p *problem
			return User{Name: "ok"}, p
		}),
		s.AddQuery("fnBoom", func(context.Context, struct{}) (User, error) {
			rec.add("fnBoom")
			panic("kaboom")
		}),
		s.AddField("User.fnBad", func(_ context.Context, users []User) ([][]Post, error) {
			rec.add("fnBad[%s]", names(users))
			return nil, &problem{Title: "Gone", Status: 410}
		}),
		s.AddField("User.fnShort", func(_ context.Context, users []User) ([][]Post, error) {
			rec.add("fnShort[%s]", names(users))
			return make([][]Post, len(users)-1), nil
		}),
		s.AddField("User.fnPanics", func(_ context.Context, users []User) ([][]Post, error) {
			rec.add("fnPanics[%s]", names(users))
			panic("resolver kaboom")
		}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	user, err := s.Analyze(reflect.TypeFor[User]())
	if err != nil {
		t.Fatal(err)
	}
	post, err := s.Analyze(reflect.TypeFor[Post]())
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, rec: rec, schema: s, user: user, post: post}
}

func (fx *fixture) parser() *request.Parser {
	fx.t.Helper()
	p, err := request.New(fx.schema, request.Config{MaxDepth: 10, MaxSelections: 500, MaxBatch: 10, CacheSize: 16})
	if err != nil {
		fx.t.Fatal(err)
	}
	return p
}

func (fx *fixture) executor(dev bool) *Executor {
	return New(fx.parser(), dev)
}

// sel selects field name of plan p; a nested field's plan comes from its table type.
func sel(p *reflection.Plan, name string, children ...wire.Selection) wire.Selection {
	for i := range p.Fields {
		if p.Fields[i].Name == name {
			return wire.Selection{Field: &p.Fields[i], Children: children}
		}
	}
	panic("fixture has no field " + p.Name + "." + name)
}

// root builds a root field as request.Parse would return it.
func (fx *fixture) root(mutation bool, name string, input any, children ...wire.Selection) request.Field {
	ops := fx.schema.Queries
	if mutation {
		ops = fx.schema.Mutations
	}
	op, ok := ops[name]
	if !ok {
		fx.t.Fatalf("fixture has no root %s", name)
	}
	in := reflect.Zero(op.Input)
	if input != nil {
		in = reflect.ValueOf(input)
	}
	return request.Field{Op: op, Input: in, Selection: children}
}

func query(fields ...request.Field) request.Result {
	return request.Result{Operation: &request.Operation{Fields: fields}}
}

func mutation(fields ...request.Field) request.Result {
	return request.Result{Operation: &request.Operation{Mutation: true, Fields: fields}}
}

// body builds a one-operation request selecting root { children... } by name.
func body(root string, children ...string) []byte {
	kids := make([]testbody.Selection, len(children))
	for i, c := range children {
		kids[i] = testbody.Selection{Name: c}
	}
	return testbody.Request(testbody.Operation{Selections: []testbody.Selection{{Name: root, Selections: kids}}})
}

func TestHelpers(t *testing.T) {
	fx := newFixture(t)
	results, err := fx.parser().Parse(body("users", "id", "name"))
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("results %+v", results)
	}
	if got := results[0].Operation.Fields[0].Op.Name; got != "users" {
		t.Fatalf("root %s", got)
	}
}

// encoded returns a copy of the encoded result.
func encoded(res *Result) ([]byte, error) {
	var out []byte
	err := res.Encode(func(b []byte) { out = bytes.Clone(b) })
	return out, err
}

// execute runs results parsed or built by a test.
func (x *Executor) execute(ctx context.Context, results []request.Result, parseErr error) (*Result, error) {
	return x.executeInto(new(Result), ctx, results, parseErr)
}
