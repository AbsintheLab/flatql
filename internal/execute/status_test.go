package execute

import (
	"context"
	"testing"

	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/wire"
)

func TestStatus(t *testing.T) {
	data := []wire.RootValue{{}}
	problems := func(statuses ...int32) []wire.Error {
		errs := make([]wire.Error, len(statuses))
		for i, s := range statuses {
			errs[i] = wire.Error{Status: s}
		}
		return errs
	}

	t.Run("table", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			responses []wire.Response
			statuses  []int
			want      int
		}{
			{"no errors", []wire.Response{{Data: data}}, []int{200}, 200},
			{"no errors, shared 201", []wire.Response{{Data: data}, {Data: data}}, []int{201, 201}, 201},
			{"no errors, mixed success", []wire.Response{{Data: data}}, []int{201, 200}, 200},
			{"no errors, no roots", []wire.Response{{}}, nil, 200},
			{"partial", []wire.Response{{Data: data, Errors: problems(404)}}, []int{200}, 200},
			{"partial across operations", []wire.Response{{Data: data}, {Errors: problems(500)}}, []int{201}, 200},
			{"no data, one status", []wire.Response{{Errors: problems(404)}}, nil, 404},
			{"no data, shared status", []wire.Response{{Errors: problems(403)}, {Errors: problems(403, 403)}}, nil, 403},
			{"no data, malformed request", []wire.Response{{Errors: problems(400)}}, nil, 400},
			{"no data, mixed with 5xx", []wire.Response{{Errors: problems(404, 503)}}, nil, 500},
			{"no data, mixed 4xx", []wire.Response{{Errors: problems(404, 422)}}, nil, 400},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := &Result{Responses: tc.responses, statuses: tc.statuses}
				if got := r.Status(); got != tc.want {
					t.Fatalf("got %d, want %d", got, tc.want)
				}
			})
		}
	})

	t.Run("HTTPStatus captured from outputs", func(t *testing.T) {
		fx := newFixture(t)
		x := fx.executor(false)
		id := sel(fx.user, "id")
		for _, tc := range []struct {
			name    string
			results []request.Result
			want    int
		}{
			{"201 from the output", []request.Result{mutation(fx.root(true, "create", nil, id))}, 201},
			{"201 shared by two operations", []request.Result{mutation(fx.root(true, "create", nil, id)), mutation(fx.root(true, "create", nil, id))}, 201},
			{"201 mixed with a plain root", []request.Result{mutation(fx.root(true, "create", nil, id), fx.root(true, "log", UserInput{ID: 1}, id))}, 200},
			{"not 2xx ignored", []request.Result{query(fx.root(false, "teapot", nil, id))}, 200},
			{"pointer receiver ignored", []request.Result{query(fx.root(false, "pointerStatus", nil, id))}, 200},
			{"failed root does not count", []request.Result{mutation(fx.root(true, "create", nil, id), fx.root(false, "fail", nil, id))}, 200},
			{"404 from the problem", []request.Result{query(fx.root(false, "fail", nil, id))}, 404},
		} {
			t.Run(tc.name, func(t *testing.T) {
				res := mustExecute(t, x, context.Background(), tc.results...)
				if got := res.Status(); got != tc.want {
					t.Fatalf("got %d, want %d", got, tc.want)
				}
			})
		}
	})

	t.Run("Encode keeps isolated responses", func(t *testing.T) {
		fx := newFixture(t)
		res := mustExecute(t, fx.executor(false), context.Background(),
			query(fx.root(false, "nullable", nil, sel(fx.user, "name"))))
		if got := res.Status(); got != 200 {
			t.Fatalf("before encoding: %d", got)
		}
		if _, err := res.Encode(); err != nil {
			t.Fatal(err)
		}
		if got := res.Status(); got != 500 {
			t.Fatalf("after isolating the only root: %d, want 500", got)
		}
	})
}
