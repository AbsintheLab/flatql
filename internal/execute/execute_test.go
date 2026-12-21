package execute

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/testbody"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// mustExecute runs results with no parse error and fails on a context error.
func mustExecute(t *testing.T, x *Executor, ctx context.Context, results ...request.Result) *Result {
	t.Helper()
	res, err := x.execute(ctx, results, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Responses) != len(results) {
		t.Fatalf("%d responses for %d operations", len(res.Responses), len(results))
	}
	return res
}

func rootNames(resp wire.Response) string {
	n := make([]string, len(resp.Data))
	for i, rv := range resp.Data {
		n[i] = rv.Op.Name
	}
	return strings.Join(n, " ")
}

func TestExecuteOrder(t *testing.T) {
	fx := newFixture(t)
	x := fx.executor(false)
	ctx := context.WithValue(context.Background(), ctxKey{}, "tenant")

	res := mustExecute(t, x, ctx,
		query(
			fx.root(false, "user", UserInput{ID: 7}, sel(fx.user, "name"), sel(fx.user, "posts", sel(fx.post, "title"))),
			fx.root(false, "users", nil, sel(fx.user, "posts", sel(fx.post, "title"))),
		),
		mutation(fx.root(true, "log", UserInput{ID: 1}, sel(fx.user, "id")), fx.root(true, "log", UserInput{ID: 2}, sel(fx.user, "id"))),
		query(fx.root(false, "user", UserInput{ID: 8}, sel(fx.user, "id"))),
	)

	// Context and input reach Perform; each root's nested batch runs before the next root.
	want := "user(7,tenant) posts[u7] users posts[ann,bob,cid] log(1) log(2) user(8,tenant)"
	if got := fx.rec.log(); got != want {
		t.Fatalf("calls:\n got %s\nwant %s", got, want)
	}
	for i, roots := range []string{"user users", "log log", "user"} {
		if got := rootNames(res.Responses[i]); got != roots {
			t.Fatalf("response %d roots %q, want %q", i, got, roots)
		}
	}

	// O.Data is the root value, with the root's selection.
	rv := res.Responses[0].Data[0]
	if u := rv.Value.Interface().(User); u.ID != 7 || u.Name != "u7" {
		t.Fatalf("root value %+v", u)
	}
	if len(rv.Selection) != 2 || rv.Selection[0].Field.Name != "name" {
		t.Fatalf("root selection %+v", rv.Selection)
	}
	if res.Responses[0].Errors != nil {
		t.Fatalf("errors %+v", res.Responses[0].Errors)
	}
}

func TestRunBadRequest(t *testing.T) {
	fx := newFixture(t)
	res, err := fx.executor(false).Run(context.Background(), []byte("garbage"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Responses) != 1 {
		t.Fatalf("%d responses, want 1", len(res.Responses))
	}
	r := res.Responses[0]
	if r.Data != nil || len(r.Errors) != 1 {
		t.Fatalf("response %+v", r)
	}
	if e := r.Errors[0]; e.Status != 400 || e.Title != "Bad Request" || !strings.HasPrefix(e.Detail, "request:") {
		t.Fatalf("error %+v", e)
	}
	if fx.rec.log() != "" {
		t.Fatalf("calls %s", fx.rec.log())
	}
}

func TestExecuteInvalidOperation(t *testing.T) {
	fx := newFixture(t)
	invalid := request.Result{Err: &request.Error{Path: []string{"user"}, Detail: `no field "x" on User`}}
	res := mustExecute(t, fx.executor(false), context.Background(),
		query(fx.root(false, "users", nil, sel(fx.user, "id"))), invalid, query(fx.root(false, "user", UserInput{ID: 1}, sel(fx.user, "id"))))

	r := res.Responses[1]
	want := []wire.Error{{Title: "Bad Request", Status: 400, Detail: `no field "x" on User`, Path: []string{"user"}}}
	if r.Data != nil || !reflect.DeepEqual(r.Errors, want) {
		t.Fatalf("invalid operation response %+v", r)
	}
	if fx.rec.log() != "users user(1,<nil>)" {
		t.Fatalf("other operations must run: %s", fx.rec.log())
	}
}

func TestRootFailure(t *testing.T) {
	fx := newFixture(t)
	for _, dev := range []bool{false, true} {
		res := mustExecute(t, fx.executor(dev), context.Background(),
			query(
				fx.root(false, "fail", nil, sel(fx.user, "id")),
				fx.root(false, "typedNil", nil, sel(fx.user, "name")),
				fx.root(false, "boom", nil, sel(fx.user, "id")),
				fx.root(false, "plain", nil, sel(fx.user, "id")),
				fx.root(false, "users", nil, sel(fx.user, "id")),
			),
			mutation(fx.root(true, "log", UserInput{ID: 1}, sel(fx.user, "id"))),
		)

		r := res.Responses[0]
		if got := rootNames(r); got != "typedNil users" {
			t.Fatalf("dev=%v: roots %q: failed roots must be absent, typed nil is success", dev, got)
		}
		panicDetail, plainDetail := "", ""
		if dev {
			panicDetail, plainDetail = "panic: kaboom", "db: context deadline exceeded"
		}
		want := []wire.Error{
			{Type: "about:blank", Title: "Not Found", Status: 404, Detail: "no user", Instance: "/u/9", Path: []string{"fail"}},
			{Title: "Internal Server Error", Status: 500, Detail: panicDetail, Path: []string{"boom"}},
			{Title: "Internal Server Error", Status: 500, Detail: plainDetail, Path: []string{"plain"}},
		}
		if !reflect.DeepEqual(r.Errors, want) {
			t.Fatalf("dev=%v: errors\n got %+v\nwant %+v", dev, r.Errors, want)
		}
		if got := rootNames(res.Responses[1]); got != "log" {
			t.Fatalf("dev=%v: mutation after failures did not run", dev)
		}
	}

	t.Run("failed mutation does not stop the next", func(t *testing.T) {
		fx := newFixture(t)
		fail := fx.root(false, "fail", nil, sel(fx.user, "id"))
		res := mustExecute(t, fx.executor(false), context.Background(),
			mutation(fx.root(true, "log", UserInput{ID: 1}, sel(fx.user, "id")), fail, fx.root(true, "log", UserInput{ID: 2}, sel(fx.user, "id"))))
		if fx.rec.log() != "log(1) fail log(2)" || len(res.Responses[0].Errors) != 1 {
			t.Fatalf("calls %s errors %+v", fx.rec.log(), res.Responses[0].Errors)
		}
	})
}

// TestFuncCall runs the function form: (v, nil) is data, an error is a problem, an
// error holding a nil pointer is success, and a panic is a 500.
func TestFuncCall(t *testing.T) {
	fx := newFixture(t)
	res := mustExecute(t, fx.executor(true), context.Background(), query(
		fx.root(false, "fnUser", UserInput{ID: 3}, sel(fx.user, "name")),
		fx.root(false, "fnFail", nil, sel(fx.user, "id")),
		fx.root(false, "fnTypedNil", nil, sel(fx.user, "name")),
		fx.root(false, "fnBoom", nil, sel(fx.user, "id")),
	))
	if got := fx.rec.log(); got != "fnUser(3) fnFail fnTypedNil fnBoom" {
		t.Fatalf("calls %s", got)
	}
	r := res.Responses[0]
	if got := rootNames(r); got != "fnUser fnTypedNil" {
		t.Fatalf("roots %q: failed roots must be absent, typed nil is success", got)
	}
	if got := r.Data[0].Value.Interface().(User); got.Name != "u3" {
		t.Fatalf("fnUser data %+v", got)
	}
	want := []wire.Error{
		{Title: "Not Found", Status: 404, Path: []string{"fnFail"}},
		{Title: "Internal Server Error", Status: 500, Detail: "panic: kaboom", Path: []string{"fnBoom"}},
	}
	if !reflect.DeepEqual(r.Errors, want) {
		t.Fatalf("errors\n got %+v\nwant %+v", r.Errors, want)
	}
}

func TestCancel(t *testing.T) {
	t.Run("cancelled before run", func(t *testing.T) {
		fx := newFixture(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := fx.executor(false).execute(ctx, []request.Result{query(fx.root(false, "users", nil, sel(fx.user, "id")))}, nil)
		if !errors.Is(err, context.Canceled) || fx.rec.log() != "" {
			t.Fatalf("err %v calls %q", err, fx.rec.log())
		}
	})

	t.Run("cancelled by a root field", func(t *testing.T) {
		fx := newFixture(t)
		ctx, cancel := context.WithCancel(context.Background())
		fx.rec.cancel = cancel
		res, err := fx.executor(false).execute(ctx, []request.Result{
			query(fx.root(false, "cancel", nil, sel(fx.user, "posts", sel(fx.post, "title"))), fx.root(false, "users", nil, sel(fx.user, "id"))),
		}, nil)
		if !errors.Is(err, context.Canceled) || res != nil {
			t.Fatalf("err %v res %v", err, res)
		}
		// Neither the nested batch nor the next root runs.
		if fx.rec.log() != "cancel" {
			t.Fatalf("calls %q", fx.rec.log())
		}
	})
}

func TestRunConcurrent(t *testing.T) {
	fx := newFixture(t)
	x := fx.executor(false)
	b := body("users", "name")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				res, err := x.Run(context.Background(), b)
				if err != nil {
					t.Error(err)
					return
				}
				if got := rootNames(res.Responses[0]); got != "users" {
					t.Errorf("roots %q", got)
					return
				}
				if _, err := res.Encode(); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestRunEndToEnd(t *testing.T) {
	fx := newFixture(t)
	res, err := fx.executor(false).Run(context.Background(), body("users", "name"))
	if err != nil {
		t.Fatal(err)
	}
	buf, err := res.Encode()
	if err != nil {
		t.Fatal(err)
	}

	// Batch.responses[0].data.users (query id 1)[i].name
	batch := testbody.Root(buf)
	response := testbody.Table(batch, 0, 0)
	data := testbody.Child(response, 0)
	n := testbody.Len(data, 1)
	var got []string
	for i := range n {
		u := testbody.Table(data, 1, i)
		got = append(got, testbody.String(u, 1))
	}
	if strings.Join(got, ",") != "ann,bob,cid" {
		t.Fatalf("names %v", got)
	}
	if errs := response.Offset(testbody.Slot(1)); errs != 0 {
		t.Fatal("errors present in a successful response")
	}
}
