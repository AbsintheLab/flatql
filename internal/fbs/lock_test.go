package fbs

import (
	"reflect"
	"strings"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

func TestParse(t *testing.T) {
	text := Write(fixture(t))
	fields, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]Field{
		"api.Item.opt":              {ID: 2, Type: "int = null"},
		"api.Item.code":             {ID: 5, Type: "[ubyte] length 4"},
		"api.Item.kids":             {ID: 8, Type: "[Kid]"},
		"api.Kid.badges":            {ID: 1, Type: "[Badge]"},
		"flatql.Query.item":         {ID: 0, Type: "api.Item"},
		"flatql.Query.count":        {ID: 2, Type: "int = null"},
		"flatql.Operation.document": {ID: 0, Type: "[ubyte]"},
		"flatql.Selection.id":       {ID: 0, Type: "ushort = null"},
	} {
		if got, ok := fields[key]; !ok || got != want {
			t.Errorf("%s = %+v (present %v), want %+v", key, got, ok, want)
		}
	}
	if _, ok := fields["api.Item._slot1"]; ok {
		t.Error("deprecated placeholders must be skipped")
	}
	lines := strings.Count(text, " (id: ") - strings.Count(text, ", deprecated)")
	if len(fields) != lines {
		t.Fatalf("%d fields, %d field lines", len(fields), lines)
	}

	t.Run("errors", func(t *testing.T) {
		for _, tc := range []struct {
			name, text, want string
		}{
			{"unknown line", "namespace api;\ngarbage\n", "line 2"},
			{"table without namespace", "table A {\n}\n", "line 1"},
			{"field outside a table", "namespace api;\n  x: int (id: 0);\n", "line 2"},
			{"close outside a table", "namespace api;\n}\n", "line 2"},
			{"nested table", "namespace api;\ntable A {\ntable B {\n", "line 3"},
			{"bad id", "namespace api;\ntable A {\n  x: int (id: z);\n}\n", "line 3"},
			{"duplicate field", "namespace api;\ntable A {\n  x: int (id: 0);\n  x: int (id: 1);\n}\n", "line 4"},
			{"table not closed", "namespace api;\ntable A {\n  x: int (id: 0);\n", "line 2"},
			{"namespace inside a table", "namespace api;\ntable A {\nnamespace b;\n", "line 3"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := Parse(tc.text)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v, want an error with %q", err, tc.want)
				}
			})
		}
	})
}

func TestCompare(t *testing.T) {
	old := map[string]Field{
		"api.User.id":        {0, "int"},
		"api.User.name":      {1, "string"},
		"api.User.age":       {2, "int"},
		"api.User.code":      {3, "[ubyte] length 4"},
		"api.User.owner":     {4, "Kid"},
		"api.UserInput.id":   {0, "int"},
		"flatql.Query.user":  {0, "api.User"},
		"flatql.Query.users": {1, "[api.User]"},
	}
	current := map[string]Field{
		"api.User.id":        {0, "int"},
		"api.User.fullName":  {1, "string"},           // name renamed
		"api.User.age":       {2, "int = null"},       // made optional
		"api.User.code":      {3, "[ubyte] length 8"}, // longer array
		"api.User.owner":     {4, "Person"},           // table renamed
		"api.UserInput.id":   {5, "int"},              // input field moved
		"flatql.Query.user":  {1, "api.User"},         // registration reordered
		"flatql.Query.users": {0, "[api.User]"},
		"api.User.email":     {6, "string"},
	}
	broken, added := Compare(old, current)
	wantBroken := []string{
		"api.User.age: type int -> int = null",
		"api.User.code: type [ubyte] length 4 -> [ubyte] length 8",
		"api.User.name: removed",
		"api.User.owner: type Kid -> Person",
		"api.UserInput.id: id 0 -> 5",
		"flatql.Query.user: id 0 -> 1",
		"flatql.Query.users: id 1 -> 0",
	}
	if !reflect.DeepEqual(broken, wantBroken) {
		t.Fatalf("broken\n%s\nwant\n%s", strings.Join(broken, "\n"), strings.Join(wantBroken, "\n"))
	}
	if want := []string{"api.User.email", "api.User.fullName"}; !reflect.DeepEqual(added, want) {
		t.Fatalf("added %v, want %v", added, want)
	}

	t.Run("id and type both change", func(t *testing.T) {
		broken, _ := Compare(map[string]Field{"api.A.x": {0, "int"}}, map[string]Field{"api.A.x": {1, "long"}})
		if want := []string{"api.A.x: id 0 -> 1", "api.A.x: type int -> long"}; !reflect.DeepEqual(broken, want) {
			t.Fatalf("got %v", broken)
		}
	})

	t.Run("same schema", func(t *testing.T) {
		f, err := Parse(Write(fixture(t)))
		if err != nil {
			t.Fatal(err)
		}
		if broken, added := Compare(f, f); broken != nil || added != nil {
			t.Fatalf("broken %v added %v", broken, added)
		}
	})

	t.Run("new table", func(t *testing.T) {
		old, err := Parse(Write(reflection.New()))
		if err != nil {
			t.Fatal(err)
		}
		cur, err := Parse(Write(fixture(t)))
		if err != nil {
			t.Fatal(err)
		}
		broken, added := Compare(old, cur)
		if broken != nil || len(added) == 0 || added[0] != "api.Badge.label" {
			t.Fatalf("broken %v added %v", broken, added)
		}
	})
}
