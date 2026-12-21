package testbody_test

import (
	"context"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

type Item struct {
	ID   int32
	Tags []string
}

type ItemInput struct{ ID int32 }
type itemOut struct{ Data Item }
type getItem struct{}
type saveItem struct{}

func (getItem) Perform(context.Context, ItemInput) itemOut  { return itemOut{} }
func (saveItem) Perform(context.Context, ItemInput) itemOut { return itemOut{} }

func TestRequest(t *testing.T) {
	s := reflection.New()
	if err := s.AddQuery("item", getItem{}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMutation("save", saveItem{}); err != nil {
		t.Fatal(err)
	}
	p, err := request.New(s, request.Config{MaxDepth: 5, MaxSelections: 50, MaxBatch: 5, CacheSize: 4})
	if err != nil {
		t.Fatal(err)
	}

	b := flatbuffers.NewBuilder(0)
	b.StartObject(1)
	b.PrependInt32Slot(0, 9, 0)
	b.Finish(b.EndObject())
	input := b.FinishedBytes()

	body := testbody.Request(
		testbody.Operation{
			Selections: []testbody.Selection{{Name: "item", Arguments: "in", Selections: []testbody.Selection{
				{Name: "id"}, {Name: "tags", Include: "yes"}, {Name: "tags", Skip: "yes"},
			}}},
			Variables: []testbody.Variable{{Name: "in", Input: input}, {Name: "yes", Bool: true}},
		},
		testbody.Operation{Mutation: true, Selections: []testbody.Selection{{Name: "save", Selections: []testbody.Selection{{Name: "id"}}}}},
	)
	results, err := p.Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Err != nil || results[1].Err != nil {
		t.Fatalf("results %+v", results)
	}
	q := results[0].Operation
	if q.Mutation || q.Fields[0].Input.Interface() != (ItemInput{ID: 9}) {
		t.Fatalf("query %+v", q)
	}
	if sel := q.Fields[0].Selection; len(sel) != 2 || sel[1].Field.Name != "tags" {
		t.Fatalf("selection %+v: include kept tags, skip dropped its copy", sel)
	}
	if m := results[1].Operation; !m.Mutation || m.Fields[0].Op.Name != "save" {
		t.Fatalf("mutation %+v", m)
	}

	t.Run("fragments and ID references", func(t *testing.T) {
		// item { ...F }, fragment F { <slot 0> tags }: id referenced by its slot ID 0.
		body := testbody.Request(testbody.Operation{
			Selections: []testbody.Selection{{Name: "item", Arguments: "in", Selections: []testbody.Selection{{Fragment: "F"}}}},
			Variables:  []testbody.Variable{{Name: "in", Input: input}},
			Fragments:  []testbody.Fragment{{Name: "F", Selections: []testbody.Selection{{ByID: true, ID: 0}, {Name: "tags"}}}},
		})
		results, err := p.Parse(body)
		if err != nil || len(results) != 1 || results[0].Err != nil {
			t.Fatalf("results %+v: %v", results, err)
		}
		sel := results[0].Operation.Fields[0].Selection
		if len(sel) != 2 || sel[0].Field.Name != "id" || sel[1].Field.Name != "tags" {
			t.Fatalf("selection %+v: the spread must expand to id (by ID) and tags", sel)
		}
	})
}
