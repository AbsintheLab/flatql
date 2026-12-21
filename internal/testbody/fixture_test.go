package testbody_test

import (
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

// schemaRegistrar registers on a reflection.Schema, the schema the engine builds.
type schemaRegistrar struct{ *reflection.Schema }

func (s schemaRegistrar) Query(name string, uc any) error { return s.AddQuery(name, uc) }
func (s schemaRegistrar) Field(path string, uc any) error { return s.AddField(path, uc) }

func TestRegisterAndBodies(t *testing.T) {
	s := schemaRegistrar{reflection.New()}
	if err := testbody.Register(s); err != nil {
		t.Fatal(err)
	}
	if err := testbody.Register(s); err == nil {
		t.Fatal("a second Register must report the duplicate names")
	}
	p, err := request.New(s.Schema, request.Config{MaxDepth: 10, MaxSelections: 500, MaxBatch: 10, CacheSize: 4})
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		body   []byte
		root   string
		fields []string
	}{
		"user":  {testbody.UserRequest(7, "email", "id"), "user", []string{"email", "id"}},
		"users": {testbody.UsersRequest(), "users", []string{"id", "name", "posts"}},
	} {
		results, err := p.Parse(tc.body)
		if err != nil || len(results) != 1 || results[0].Err != nil {
			t.Fatalf("%s: results %+v: %v", name, results, err)
		}
		f := results[0].Operation.Fields[0]
		if f.Op.Name != tc.root || len(f.Selection) != len(tc.fields) {
			t.Fatalf("%s: field %s with %d selections", name, f.Op.Name, len(f.Selection))
		}
		for i, want := range tc.fields {
			if got := f.Selection[i].Field.Name; got != want {
				t.Errorf("%s: selection %d = %s, want %s", name, i, got, want)
			}
		}
	}
	results, err := p.Parse(testbody.UserRequest(7, "id"))
	if err != nil || results[0].Err != nil {
		t.Fatalf("results %+v: %v", results, err)
	}
	if in := results[0].Operation.Fields[0].Input.Interface(); in != (testbody.UserInput{ID: 7}) {
		t.Fatalf("input %+v", in)
	}
	if id := testbody.Root(testbody.UserInputTable(7)).GetInt32Slot(testbody.Slot(0), 0); id != 7 {
		t.Fatalf("UserInputTable(7) holds id %d", id)
	}
}
