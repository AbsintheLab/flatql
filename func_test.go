package flatql_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AbsintheLab/flatql"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

// The function form (D-17) against the Perform form: same schema, same answers.

type Person struct {
	ID   int32
	Name string
}

type PersonInput struct{ ID int32 }

type personOut struct {
	Data Person
	Err  error
}

func (o personOut) Failed() error { return o.Err }

type getPerson struct{}

func (getPerson) Perform(context.Context, PersonInput) personOut { return personOut{} }

// findPerson answers ID 1, a 404 for ID 2, and a nil *Problem (success) for any other.
func findPerson(_ context.Context, in PersonInput) (Person, error) {
	switch in.ID {
	case 1:
		return Person{ID: 1, Name: "Ana"}, nil
	case 2:
		return Person{}, flatql.NotFound("person not found")
	}
	var none *flatql.Problem
	return Person{ID: in.ID, Name: "other"}, none
}

func TestFunctionForm(t *testing.T) {
	t.Run("plain", func(t *testing.T) { testFunctionForm(t, findPerson) })
	t.Run("Func", func(t *testing.T) { testFunctionForm(t, flatql.Func(findPerson)) })
}

func testFunctionForm(t *testing.T, find any) {
	fn, method := flatql.Default(), flatql.Default()
	if err := fn.Query("user", find); err != nil {
		t.Fatal(err)
	}
	if err := method.Query("user", getPerson{}); err != nil {
		t.Fatal(err)
	}
	if fn.FBS() != method.FBS() {
		t.Fatalf("FBS differs between the forms:\n%s\n---\n%s", fn.FBS(), method.FBS())
	}

	for _, tc := range []struct {
		id     int32
		status int
		name   string
	}{
		{1, http.StatusOK, "Ana"},
		{2, http.StatusNotFound, ""},
		{3, http.StatusOK, "other"},
	} {
		w := httptest.NewRecorder()
		fn.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(testbody.UserRequest(tc.id, "name"))))
		if w.Code != tc.status {
			t.Fatalf("ID %d: status %d, want %d", tc.id, w.Code, tc.status)
		}
		if tc.name == "" {
			continue
		}
		data, err := testbody.Data(w.Body.Bytes())
		if err != nil {
			t.Fatalf("ID %d: %v", tc.id, err)
		}
		if got := testbody.String(testbody.Child(data, 0), 1); got != tc.name {
			t.Fatalf("ID %d: name %q, want %q", tc.id, got, tc.name)
		}
	}
}

// TestFunc registers the benchmark fixture through Func, batched field and input-less
// query included, and wants the same bytes as the Perform form.
func TestFunc(t *testing.T) {
	typed, method := flatql.Default(), flatql.Default()
	if err := errors.Join(registerFuncs(typed), testbody.Register(method)); err != nil {
		t.Fatal(err)
	}
	serve := func(e *flatql.Engine, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)))
		return w
	}
	for name, body := range map[string][]byte{"user": testbody.UserRequest(7, "id", "name"), "users": testbody.UsersRequest()} {
		got, want := serve(typed, body), serve(method, body)
		if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), want.Body.Bytes()) {
			t.Fatalf("%s: status %d, %d bytes, want %d bytes", name, got.Code, got.Body.Len(), want.Body.Len())
		}
	}

	e := flatql.Default()
	if err := e.Query("nil", flatql.Func[PersonInput, Person](nil)); err == nil {
		t.Fatal("nil function: want an error")
	}
	if err := e.Query("bad", flatql.Func(func(context.Context, int) (Person, error) { return Person{}, nil })); err == nil {
		t.Fatal("input that is not a struct: want an error")
	}
	if err := e.Query("user", flatql.Func(func(context.Context, PersonInput) (Person, error) { panic("boom") })); err != nil {
		t.Fatal(err)
	}
	if w := serve(e, testbody.UserRequest(1, "name")); w.Code != http.StatusInternalServerError {
		t.Fatalf("panic: status %d", w.Code)
	}
}

// registerFuncs is testbody.Register with every operation as a Func.
func registerFuncs(e *flatql.Engine) error {
	return errors.Join(
		e.Query("user", flatql.Func(func(ctx context.Context, in testbody.UserInput) (testbody.User, error) {
			return testbody.GetUser{}.Perform(ctx, in).Data, nil
		})),
		e.Query("users", flatql.Func(func(ctx context.Context, in struct{}) ([]testbody.User, error) {
			return testbody.ListUsers{}.Perform(ctx, in).Data, nil
		})),
		e.Field("User.posts", flatql.Func(func(ctx context.Context, users []testbody.User) ([][]testbody.Post, error) {
			return testbody.UserPosts{}.Perform(ctx, users).Data, nil
		})),
	)
}
