package flatql_test

import (
	"bytes"
	"context"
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
	fn, method := flatql.Default(), flatql.Default()
	if err := fn.Query("user", findPerson); err != nil {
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
