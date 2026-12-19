package wire

import (
	"context"
	"reflect"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

type CountOut struct{ Data int32 }
type Count struct{}

func (Count) Perform(context.Context, struct{}) CountOut { return CountOut{} }

func TestEncodeEnvelope(t *testing.T) {
	s := reflection.New()
	for _, err := range []error{s.AddQuery("item", GetItem{}), s.AddQuery("count", Count{})} {
		if err != nil {
			t.Fatal(err)
		}
	}
	item, count := s.Queries["item"], s.Queries["count"]

	buf, err := Encode([]Response{
		{Data: []RootValue{
			{Op: count, Value: reflect.ValueOf(int32(3))},
			{Op: item, Value: reflect.ValueOf(Item{ID: 1, Name: "a"}), Selection: pick(t, item.Data.Table, "name")},
		}},
		{Errors: []Error{{Type: "about:blank#not-found", Title: "Not found", Status: 404, Detail: "no item", Instance: "/i/1", Path: []string{"users", "3", "name"}}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	batch := &flatbuffers.Table{Bytes: buf, Pos: flatbuffers.GetUOffsetT(buf)}
	start, n := vector(batch, 0)
	if n != 2 {
		t.Fatalf("responses = %d, want 2", n)
	}
	resp := func(i int) *flatbuffers.Table {
		return &flatbuffers.Table{Bytes: buf, Pos: batch.Indirect(start + flatbuffers.UOffsetT(4*i))}
	}

	first := resp(0)
	if first.Offset(slot(1)) != 0 {
		t.Error("response 0 has no errors; errors must be absent")
	}
	data := child(first, 0)
	if data == nil {
		t.Fatal("response 0: data missing")
	}
	if got := data.GetInt32Slot(slot(count.ID), 0); got != 3 {
		t.Errorf("data.count = %d, want 3", got)
	}
	it := child(data, item.ID)
	if it == nil {
		t.Fatal("data.item missing")
	}
	if s, _ := str(it, 1); s != "a" || it.Offset(slot(0)) != 0 {
		t.Errorf("data.item: name %q, id present %v", s, it.Offset(slot(0)) != 0)
	}

	second := resp(1)
	if second.Offset(slot(0)) != 0 {
		t.Error("response 1 has no data; data must be absent")
	}
	estart, en := vector(second, 1)
	if en != 1 {
		t.Fatalf("errors = %d, want 1", en)
	}
	e := &flatbuffers.Table{Bytes: buf, Pos: second.Indirect(estart)}
	for id, want := range map[uint16]string{0: "about:blank#not-found", 1: "Not found", 3: "no item", 4: "/i/1"} {
		if s, _ := str(e, id); s != want {
			t.Errorf("error slot %d = %q, want %q", id, s, want)
		}
	}
	if got := e.GetInt32Slot(slot(2), 0); got != 404 {
		t.Errorf("status = %d, want 404", got)
	}
	pstart, pn := vector(e, 5)
	if pn != 3 || e.String(pstart+4) != "3" || e.String(pstart+8) != "name" {
		t.Errorf("path: len %d", pn)
	}

	single, err := Encode([]Response{{Errors: []Error{{Title: "x"}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := &flatbuffers.Table{Bytes: single, Pos: flatbuffers.GetUOffsetT(single)}
	if _, n := vector(b, 0); n != 1 {
		t.Errorf("a single operation is still wrapped in Batch: responses = %d", n)
	}
}
