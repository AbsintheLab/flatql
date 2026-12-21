package execute

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/AbsintheLab/flatql/internal/wire"
)

type valueProblem struct {
	Title  string `json:"title"`
	Status uint16 `json:"status"`
	Note   string // untagged: ignored
}

func (p valueProblem) Error() string { return p.Title }

type wrongKinds struct {
	Title  int    `json:"title"`  // not a string: ignored
	Status string `json:"status"` // not an integer: not a problem
}

func (wrongKinds) Error() string { return "wrong kinds" }

type stringErr string

func (e stringErr) Error() string { return string(e) }

func TestProblem(t *testing.T) {
	full := &problem{Type: "https://e/x", Title: "Not Found", Status: 404, Detail: "no user", Instance: "/u/9"}
	fullWant := wire.Error{Type: "https://e/x", Title: "Not Found", Status: 404, Detail: "no user", Instance: "/u/9"}
	internalProd := wire.Error{Title: "Internal Server Error", Status: 500}

	for _, tc := range []struct {
		name string
		err  error
		dev  bool
		want wire.Error
	}{
		{"pointer problem", full, false, fullWant},
		{"value problem", valueProblem{Title: "Teapot", Status: 418, Note: "x"}, false, wire.Error{Title: "Teapot", Status: 418}},
		{"wrapped problem", fmt.Errorf("layer: %w", fmt.Errorf("deeper: %w", full)), false, fullWant},
		{"user problem shown outside dev mode", &problem{Status: 503, Detail: "maintenance"}, false, wire.Error{Status: 503, Detail: "maintenance"}},
		{"status below range", &problem{Title: "x", Status: 99}, false, wire.Error{Title: "x", Status: 500}},
		{"status above range", &problem{Title: "x", Status: 600}, false, wire.Error{Title: "x", Status: 500}},
		{"status zero", &problem{Title: "x"}, false, wire.Error{Title: "x", Status: 500}},
		{"plain error in prod", errors.New("db password wrong"), false, internalProd},
		{"plain error in dev", errors.New("db password wrong"), true, wire.Error{Title: "Internal Server Error", Status: 500, Detail: "db password wrong"}},
		{"wrong kinds", wrongKinds{}, false, internalProd},
		{"non-struct error", stringErr("s"), false, internalProd},
		{"nil pointer in chain", fmt.Errorf("w: %w", (*problem)(nil)), false, internalProd},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &run{dev: tc.dev}
			if got := r.problem(tc.err); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}

	t.Run("analysis cached per type", func(t *testing.T) {
		r := &run{}
		r.problem(valueProblem{Status: 400})
		first, ok := problemTypes.Load(reflect.TypeFor[valueProblem]())
		if !ok {
			t.Fatal("type not cached")
		}
		r.problem(valueProblem{Status: 401})
		if again, _ := problemTypes.Load(reflect.TypeFor[valueProblem]()); again != first {
			t.Fatal("type analyzed again")
		}
	})

	t.Run("bad request", func(t *testing.T) {
		got := badRequest("no field \"x\"", []string{"user"})
		want := wire.Error{Title: "Bad Request", Status: 400, Detail: "no field \"x\"", Path: []string{"user"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("path is copied", func(t *testing.T) {
		path := []string{"a", "b"}
		e := withPath(wire.Error{Status: 500}, path)
		path[0] = "changed"
		if !slices.Equal(e.Path, []string{"a", "b"}) {
			t.Fatalf("path %v shares memory with the caller", e.Path)
		}
	})
}
