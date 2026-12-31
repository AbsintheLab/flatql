package execute

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// field returns the plan's field by name, as a lookup receives it.
func field(p *reflection.Plan, name string) *reflection.Field {
	return sel(p, name).Field
}

// titles reads the posts the lookup returns for one parent.
func titles(t *testing.T, res *Result, f *reflection.Field, parent reflect.Value) string {
	t.Helper()
	v, err := res.Lookup(f, parent)
	if err != nil {
		t.Fatal(err)
	}
	if !v.IsValid() {
		return "<absent>"
	}
	var out []string
	for _, p := range v.Interface().([]Post) {
		out = append(out, p.Title)
	}
	return strings.Join(out, ",")
}

func TestBatch(t *testing.T) {
	fx := newFixture(t)
	posts := sel(fx.user, "posts", sel(fx.post, "title"))
	res := mustExecute(t, fx.executor(false), context.Background(), query(fx.root(false, "users", nil, posts)))

	// One call with every parent, in tree order.
	if got := fx.rec.log(); got != "users posts[ann,bob,cid]" {
		t.Fatalf("calls %s", got)
	}
	// Data[i] belongs to parent i.
	users := res.Responses[0].Data[0].Value
	for i, want := range []string{"ann-1,ann-2", "bob-1,bob-2", "cid-1,cid-2"} {
		if got := titles(t, res, posts.Field, users.Index(i)); got != want {
			t.Fatalf("user %d posts %s, want %s", i, got, want)
		}
	}
}

func TestBatchLevels(t *testing.T) {
	fx := newFixture(t)
	// users { name posts { author { posts { title } } } friend { posts { title } } }
	userPosts := sel(fx.user, "posts", sel(fx.post, "title"))
	tree := []wire.Selection{
		sel(fx.user, "name"),
		sel(fx.user, "posts", sel(fx.post, "author", userPosts)),
		sel(fx.user, "friend", userPosts),
	}
	mustExecute(t, fx.executor(false), context.Background(), query(fx.root(false, "users", nil, tree...)))

	// Round 1: posts of the users and of the friend reached through a struct field, in
	// tree order (dan once: ann and bob share him). Round 2: authors. Round 3: the
	// authors' posts.
	want := "users posts[ann,dan,bob,cid] author[ann-1,ann-2,bob-1,bob-2,cid-1,cid-2] " +
		"posts[by-ann-1,by-ann-2,by-bob-1,by-bob-2,by-cid-1,by-cid-2]"
	if got := fx.rec.log(); got != want {
		t.Fatalf("calls:\n got %s\nwant %s", got, want)
	}
}

func TestBatchMemo(t *testing.T) {
	fx := newFixture(t)
	posts := sel(fx.user, "posts", sel(fx.post, "title"))
	// ann and bob share one friend pointer: dan is one parent, reached twice.
	res := mustExecute(t, fx.executor(false), context.Background(),
		query(fx.root(false, "users", nil, sel(fx.user, "friend", posts))))

	if got := fx.rec.log(); got != "users posts[dan]" {
		t.Fatalf("shared friend must be passed once: %s", got)
	}
	users := res.Responses[0].Data[0].Value
	friend := field(fx.user, "friend")
	for i := range 2 {
		parent := users.Index(i).FieldByIndex(friend.Index).Elem()
		if got := titles(t, res, posts.Field, parent); got != "dan-1,dan-2" {
			t.Fatalf("user %d friend posts %s", i, got)
		}
	}

	// A parent already resolved in an earlier batch is not passed again.
	fx2 := newFixture(t)
	r := &run{ctx: context.Background(), memo: map[*reflection.Field]*memo{}}
	u := reflect.New(reflect.TypeFor[User]()).Elem()
	u.Set(reflect.ValueOf(User{Name: "eve"}))
	pf := field(fx2.user, "posts")
	for range 2 {
		tree := []wire.Selection{{Field: pf, Children: []wire.Selection{sel(fx2.post, "title")}}}
		if _, err := r.resolve(u, &reflection.Type{Kind: reflection.KindTable, Table: fx2.user}, tree, path{name: "user"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := fx2.rec.log(); got != "posts[eve]" {
		t.Fatalf("memoized parent resolved again: %s", got)
	}
}

func TestBatchSkipsNil(t *testing.T) {
	fx := newFixture(t)
	posts := sel(fx.user, "posts", sel(fx.post, "title"))
	mustExecute(t, fx.executor(false), context.Background(),
		query(
			fx.root(false, "nullable", nil, posts),                      // []*User{ann, nil}
			fx.root(false, "users", nil, sel(fx.user, "friend", posts)), // cid has no friend
		))
	if got := fx.rec.log(); got != "nullable posts[ann] users posts[dan]" {
		t.Fatalf("calls %s", got)
	}
}

func TestBatchFailure(t *testing.T) {
	for _, tc := range []struct {
		field  string
		call   string
		status int32
		title  string
		detail string // dev mode
	}{
		{"bad", "bad[ann,bob,cid]", 410, "Gone", ""},
		{"short", "short[ann,bob,cid]", 500, "Internal Server Error", "User.short returned 2 results for 3 parents"},
		{"panics", "panics[ann,bob,cid]", 500, "Internal Server Error", "panic: resolver kaboom"},
		{"fnBad", "fnBad[ann,bob,cid]", 410, "Gone", ""},
		{"fnShort", "fnShort[ann,bob,cid]", 500, "Internal Server Error", "User.fnShort returned 2 results for 3 parents"},
		{"fnPanics", "fnPanics[ann,bob,cid]", 500, "Internal Server Error", "panic: resolver kaboom"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			fx := newFixture(t)
			s := sel(fx.user, tc.field, sel(fx.post, "title"))
			res := mustExecute(t, fx.executor(true), context.Background(),
				query(fx.root(false, "users", nil, sel(fx.user, "name"), s)))

			if got := fx.rec.log(); got != "users "+tc.call {
				t.Fatalf("calls %s", got)
			}
			r := res.Responses[0]
			if rootNames(r) != "users" {
				t.Fatal("the root field must stay: only the resolver field fails")
			}
			var paths []string
			for _, e := range r.Errors {
				if e.Status != tc.status || e.Title != tc.title || e.Detail != tc.detail {
					t.Fatalf("error %+v", e)
				}
				paths = append(paths, strings.Join(e.Path, "."))
			}
			want := []string{"users.0." + tc.field, "users.1." + tc.field, "users.2." + tc.field}
			if !slices.Equal(paths, want) {
				t.Fatalf("paths %v, want %v", paths, want)
			}
			users := r.Data[0].Value
			for i := range 3 {
				if got := titles(t, res, s.Field, users.Index(i)); got != "<absent>" {
					t.Fatalf("user %d: field %s, want absent", i, got)
				}
			}
		})
	}

	t.Run("prod mode hides internal details", func(t *testing.T) {
		fx := newFixture(t)
		res := mustExecute(t, fx.executor(false), context.Background(),
			query(fx.root(false, "users", nil, sel(fx.user, "short", sel(fx.post, "title")))))
		if d := res.Responses[0].Errors[0].Detail; d != "" {
			t.Fatalf("detail %q exposed outside dev mode", d)
		}
	})

	t.Run("lookup guards", func(t *testing.T) {
		fx := newFixture(t)
		r := &run{memo: map[*reflection.Field]*memo{}}
		pf := field(fx.user, "posts")
		if _, err := r.lookup(pf, reflect.ValueOf(User{})); err == nil {
			t.Fatal("unaddressable parent: want an error")
		}
		u := reflect.New(reflect.TypeFor[User]()).Elem()
		if _, err := r.lookup(pf, u); err == nil {
			t.Fatal("unresolved parent: want an error")
		}
	})
}
