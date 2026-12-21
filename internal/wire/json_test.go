package wire

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

type JKid struct{ ID int32 }

type JItem struct {
	Name string
	Code Code // MarshalText: written as a string
	Raw  []byte
	Nums []int32
	Opt  *int32 // nil: omitted
	Note *string
	Kids []*JKid
}

type jItemOut struct{ Data JItem }
type jItem struct{}
type jExtraOut struct{ Data []string }
type jExtra struct{}

func (jItem) Perform(context.Context, struct{}) jItemOut  { return jItemOut{} }
func (jExtra) Perform(context.Context, []JItem) jExtraOut { return jExtraOut{} }

func TestJSON(t *testing.T) {
	s := reflection.New()
	for _, err := range []error{
		s.AddQuery("item", jItem{}),
		s.AddField("JItem.extra", jExtra{}),
		s.AddField("JItem.gone", jExtra{}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	op := s.Queries["item"]
	p := op.Data.Table
	kids := fieldOf(t, p, "kids")
	sel := append(pick(t, p, "name", "code", "raw", "nums", "opt", "note", "extra", "gone"),
		Selection{Field: kids, Children: pick(t, kids.Type.Elem.Table, "id")})

	note := "hi"
	item := JItem{Name: "n", Code: Code{'a', 'b'}, Raw: []byte{1, 2}, Nums: []int32{1, 2}, Note: &note, Kids: []*JKid{{ID: 1}, nil}}
	lookup := func(f *reflection.Field, parent reflect.Value) (reflect.Value, error) {
		if parent.Interface().(JItem).Name != "n" {
			t.Errorf("lookup parent %v", parent)
		}
		if f.Name == "extra" {
			return reflect.ValueOf("x"), nil
		}
		return reflect.Value{}, nil // a failed resolver field: omitted
	}

	responses := []Response{
		{Data: []RootValue{{Op: op, Value: reflect.ValueOf(item), Selection: sel}}},
		{Errors: []Error{{Title: "Not Found", Status: 404, Detail: "d", Path: []string{"item"}}}},
		{},
	}
	got, err := JSON(responses, lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"responses":[` +
		`{"data":{"item":{"code":"ab","extra":"x","kids":[{"id":1},null],"name":"n","note":"hi","nums":[1,2],"raw":"AQI="}}},` +
		`{"errors":[{"title":"Not Found","detail":"d","status":404,"path":["item"]}]},` +
		`{}]}`
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}

	t.Run("unselected fields are absent", func(t *testing.T) {
		got, err := JSON([]Response{{Data: []RootValue{{Op: op, Value: reflect.ValueOf(item), Selection: pick(t, p, "name")}}}}, lookup)
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"responses":[{"data":{"item":{"name":"n"}}}]}`; string(got) != want {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("lookup error", func(t *testing.T) {
		failing := func(*reflection.Field, reflect.Value) (reflect.Value, error) {
			return reflect.Value{}, errors.New("down")
		}
		_, err := JSON([]Response{{Data: []RootValue{{Op: op, Value: reflect.ValueOf(item), Selection: pick(t, p, "extra")}}}}, failing)
		if err == nil || !strings.Contains(err.Error(), "item.extra") {
			t.Fatalf("got %v, want an error with the path", err)
		}
	})
}
