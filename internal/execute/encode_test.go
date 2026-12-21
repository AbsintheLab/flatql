package execute

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/AbsintheLab/flatql/internal/testbody"
	"github.com/AbsintheLab/flatql/internal/wire"
)

func TestResultEncode(t *testing.T) {
	t.Run("resolver values come from the memo", func(t *testing.T) {
		fx := newFixture(t)
		res := mustExecute(t, fx.executor(false), context.Background(),
			query(fx.root(false, "users", nil, sel(fx.user, "name"), sel(fx.user, "posts", sel(fx.post, "title")))))
		buf, err := res.Encode()
		if err != nil {
			t.Fatal(err)
		}
		data := testbody.Child(testbody.Table(testbody.Root(buf), 0, 0), 0)
		users := fx.schema.Queries["users"].ID
		var got []string
		for i := range testbody.Len(data, users) {
			u := testbody.Table(data, users, i)
			for j := range testbody.Len(u, 3) { // posts: User slot 3, after id, name, friend
				got = append(got, testbody.String(u, 1)+":"+testbody.String(testbody.Table(u, 3, j), 0))
			}
		}
		if want := "ann:ann-1 ann:ann-2 bob:bob-1 bob:bob-2 cid:cid-1 cid:cid-2"; strings.Join(got, " ") != want {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("failed resolver field is absent", func(t *testing.T) {
		fx := newFixture(t)
		res := mustExecute(t, fx.executor(false), context.Background(),
			query(fx.root(false, "users", nil, sel(fx.user, "name"), sel(fx.user, "bad", sel(fx.post, "title")))))
		buf, err := res.Encode()
		if err != nil {
			t.Fatal(err)
		}
		response := testbody.Table(testbody.Root(buf), 0, 0)
		u := testbody.Table(testbody.Child(response, 0), fx.schema.Queries["users"].ID, 0)
		if testbody.String(u, 1) != "ann" || u.Offset(testbody.Slot(field(fx.user, "bad").ID)) != 0 {
			t.Fatal("want name present and bad absent")
		}
		if n := testbody.Len(response, 1); n != 3 {
			t.Fatalf("%d errors, want 3", n)
		}
	})

	for _, dev := range []bool{false, true} {
		t.Run("encoding failure isolated", func(t *testing.T) {
			fx := newFixture(t)
			res := mustExecute(t, fx.executor(dev), context.Background(),
				query(fx.root(false, "nullable", nil, sel(fx.user, "name")), fx.root(false, "users", nil, sel(fx.user, "name"))),
				query(fx.root(false, "users", nil, sel(fx.user, "id"))))

			isolated := res.isolate()
			first := isolated[0]
			if got := rootNames(first); got != "users" {
				t.Fatalf("roots %q: nullable must be dropped, users kept", got)
			}
			detail := ""
			if dev {
				detail = "nullable.1: nil element in a vector"
			}
			want := []wire.Error{{Title: "Internal Server Error", Status: 500, Detail: detail, Path: []string{"nullable"}}}
			if !reflect.DeepEqual(first.Errors, want) {
				t.Fatalf("errors %+v, want %+v", first.Errors, want)
			}
			if rootNames(isolated[1]) != "users" || isolated[1].Errors != nil {
				t.Fatalf("other operation changed: %+v", isolated[1])
			}
			if rootNames(res.Responses[0]) != "nullable users" {
				t.Fatal("isolate must not modify Result.Responses")
			}

			buf, err := res.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if n := testbody.Len(testbody.Root(buf), 0); n != 2 {
				t.Fatalf("%d responses, want 2", n)
			}
		})
	}
}
