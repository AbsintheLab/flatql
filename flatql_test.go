package flatql

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/testbody"
)

// Fixture: use cases as users write them, with the error inside the output.

type Post struct{ Title string }

type User struct {
	ID   int32
	Name string
}

type failure struct{ err error }

func (f failure) Failed() error { return f.err }

type userOut struct {
	failure
	Data User
}

type usersOut struct{ Data []*User }
type postsOut struct{ Data [][]Post }

type createdOut struct {
	failure
	Data User
}

func (createdOut) HTTPStatus() int { return http.StatusCreated }

type ctxKey struct{}

// calls counts Perform calls, to prove a request executed nothing.
var calls atomic.Int64

type me struct{}
type missing struct{}
type forbidden struct{}
type broken struct{}
type create struct{}
type nullable struct{}
type posts struct{}

type UploadInput struct{ Avatar File }
type upload struct{}

func (me) Perform(ctx context.Context, _ struct{}) userOut {
	calls.Add(1)
	name, _ := ctx.Value(ctxKey{}).(string)
	if v, ok := ctx.Value("tenant").(string); ok {
		name = v
	}
	return userOut{Data: User{ID: 1, Name: name}}
}

func (missing) Perform(context.Context, struct{}) userOut {
	calls.Add(1)
	return userOut{failure: failure{NotFound("no user")}}
}

func (forbidden) Perform(context.Context, struct{}) userOut {
	calls.Add(1)
	return userOut{failure: failure{&Problem{Title: "Forbidden", Status: http.StatusForbidden}}}
}

func (broken) Perform(context.Context, struct{}) userOut {
	calls.Add(1)
	return userOut{failure: failure{errors.New("db down")}}
}

func (create) Perform(context.Context, struct{}) createdOut {
	calls.Add(1)
	return createdOut{Data: User{ID: 2, Name: "new"}}
}

func (nullable) Perform(context.Context, struct{}) usersOut {
	calls.Add(1)
	return usersOut{Data: []*User{nil}}
}

func (posts) Perform(_ context.Context, users []User) postsOut {
	out := make([][]Post, len(users))
	for i, u := range users {
		out[i] = []Post{{Title: u.Name + "-post"}}
	}
	return postsOut{Data: out}
}

func (upload) Perform(_ context.Context, in UploadInput) userOut {
	calls.Add(1)
	a := in.Avatar
	return userOut{Data: User{Name: fmt.Sprintf("%s|%s|%d", a.Name, a.ContentType, len(a.Data))}}
}

func engine(t testing.TB, c Config) *Engine {
	t.Helper()
	e := New(c)
	for _, err := range []error{
		e.Query("me", me{}),
		e.Query("missing", missing{}),
		e.Query("forbidden", forbidden{}),
		e.Query("broken", broken{}),
		e.Query("nullable", nullable{}),
		e.Query("upload", upload{}),
		e.Mutation("create", create{}),
		e.Field("User.posts", posts{}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// op selects root { children } by name.
func op(root string, children ...string) testbody.Operation {
	kids := make([]testbody.Selection, len(children))
	for i, c := range children {
		kids[i] = testbody.Selection{Name: c}
	}
	return testbody.Operation{Selections: []testbody.Selection{{Name: root, Selections: kids}}}
}

func post(t testing.TB, h http.Handler, body []byte, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/wire", strings.NewReader(string(body)))
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// responses reads the number of responses in a Batch with the official reader.
func responses(t testing.TB, buf []byte) int {
	t.Helper()
	if len(buf) < 4 {
		t.Fatalf("body of %d bytes is not a Batch", len(buf))
	}
	tab := &flatbuffers.Table{Bytes: buf, Pos: flatbuffers.UOffsetT(binary.LittleEndian.Uint32(buf))}
	off := tab.Offset(4)
	if off == 0 {
		t.Fatal("Batch has no responses")
	}
	return tab.VectorLen(flatbuffers.UOffsetT(off))
}

func TestNewDefaults(t *testing.T) {
	want := Config{MaxDepth: 10, MaxSelections: 500, MaxBatch: 10, PlanCacheSize: 1024, FieldRefs: RefsBoth}
	if got := New(Config{}).cfg; !configEqual(got, want) {
		t.Fatalf("New(Config{}) = %+v, want %+v", got, want)
	}
	if got := Default().cfg; !configEqual(got, want) {
		t.Fatalf("Default() = %+v", got)
	}
	set := Config{DevMode: true, MaxDepth: 30, MaxSelections: 7, MaxBatch: 2, FieldRefs: RefsIDs, PlanCacheSize: 3, HMACKey: []byte("k")}
	if got := New(set).cfg; !configEqual(got, set) {
		t.Fatalf("explicit values changed: %+v", got)
	}
}

func configEqual(a, b Config) bool {
	return a.DevMode == b.DevMode && a.MaxDepth == b.MaxDepth && a.MaxSelections == b.MaxSelections &&
		a.MaxBatch == b.MaxBatch && a.FieldRefs == b.FieldRefs && a.PlanCacheSize == b.PlanCacheSize &&
		string(a.HMACKey) == string(b.HMACKey)
}

func TestNewInvalid(t *testing.T) {
	for _, tc := range []struct {
		field string
		c     Config
	}{
		{"MaxDepth", Config{MaxDepth: -1}},
		{"MaxDepth", Config{MaxDepth: 31}},
		{"MaxSelections", Config{MaxSelections: -1}},
		{"MaxBatch", Config{MaxBatch: -1}},
		{"PlanCacheSize", Config{PlanCacheSize: -1}},
		{"FieldRefs", Config{FieldRefs: RefsNames + 1}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			defer func() {
				msg := fmt.Sprint(recover())
				if !strings.Contains(msg, "Config."+tc.field) {
					t.Fatalf("panic %q does not name Config.%s", msg, tc.field)
				}
			}()
			New(tc.c)
		})
	}
}

func TestRegister(t *testing.T) {
	e := New(Config{})
	if err := e.Query("me", me{}); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"duplicate query":  e.Query("me", me{}),
		"invalid mutation": e.Mutation("bad name", create{}),
		"not a use case":   e.Query("x", 42),
		"invalid field":    e.Field("nodot", posts{}),
	} {
		if err == nil {
			t.Fatalf("%s: want an error", name)
		}
	}
	if err := e.Mutation("create", create{}); err != nil {
		t.Fatal(err)
	}
	if err := e.Field("User.posts", posts{}); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterAfterServe(t *testing.T) {
	e := engine(t, Config{})
	post(t, e, testbody.Request(op("me", "name")))
	for name, err := range map[string]error{
		"query":    e.Query("late", me{}),
		"mutation": e.Mutation("late", create{}),
		"field":    e.Field("User.late", posts{}),
	} {
		if err == nil || !strings.Contains(err.Error(), "already serving") {
			t.Fatalf("%s: got %v", name, err)
		}
	}
	// The schema is unchanged: "late" is unknown.
	if w := post(t, e, testbody.Request(op("late", "name"))); w.Code != http.StatusBadRequest {
		t.Fatalf("late query: status %d, want 400", w.Code)
	}
}

func TestFile(t *testing.T) {
	b := flatbuffers.NewBuilder(0)
	name, ctype, data := b.CreateString("a.png"), b.CreateString("image/png"), b.CreateByteVector([]byte{1, 2, 3})
	b.StartObject(3)
	b.PrependUOffsetTSlot(0, name, 0)
	b.PrependUOffsetTSlot(1, ctype, 0)
	b.PrependUOffsetTSlot(2, data, 0)
	file := b.EndObject()
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, file, 0)
	b.Finish(b.EndObject())

	o := op("upload", "name")
	o.Selections[0].Arguments = "in"
	o.Variables = []testbody.Variable{{Name: "in", Input: b.FinishedBytes()}}
	w := post(t, engine(t, Config{DevMode: true}), testbody.Request(o), "Accept", "application/json")
	if want := `{"responses":[{"data":{"upload":{"name":"a.png|image/png|3"}}}]}`; w.Code != 200 || w.Body.String() != want {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
}

func TestNotFound(t *testing.T) {
	p := NotFound("no user")
	if p.Status != 404 || p.Title != "Not Found" || p.Detail != "no user" || p.Error() != "no user" {
		t.Fatalf("NotFound = %+v, Error %q", p, p.Error())
	}
	if got := (&Problem{Title: "Teapot"}).Error(); got != "Teapot" {
		t.Fatalf("Error without detail = %q", got)
	}

	w := post(t, engine(t, Config{DevMode: true}), testbody.Request(op("missing", "name")), "Accept", "application/json")
	want := `{"responses":[{"errors":[{"title":"Not Found","detail":"no user","status":404,"path":["missing"]}]}]}`
	if w.Code != http.StatusNotFound || w.Body.String() != want {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
}
