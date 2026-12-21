package wire

import (
	"bytes"
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// slot converts a field ID to the vtable offset the official reader expects.
func slot(id uint16) flatbuffers.VOffsetT { return flatbuffers.VOffsetT(4 + 2*id) }

func plan(t *testing.T, v any) *reflection.Plan {
	t.Helper()
	p, err := reflection.New().Analyze(reflect.TypeOf(v))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func fieldOf(t *testing.T, p *reflection.Plan, name string) *reflection.Field {
	t.Helper()
	for i := range p.Fields {
		if p.Fields[i].Name == name {
			return &p.Fields[i]
		}
	}
	t.Fatalf("%s has no field %q", p.Name, name)
	return nil
}

// pick selects the named fields of p, with no children.
func pick(t *testing.T, p *reflection.Plan, names ...string) []Selection {
	t.Helper()
	sel := make([]Selection, len(names))
	for i, n := range names {
		sel[i] = Selection{Field: fieldOf(t, p, n)}
	}
	return sel
}

// all selects every struct field of p, recursing into tables (acyclic test types only).
func all(p *reflection.Plan) []Selection {
	var sel []Selection
	for i := range p.Fields {
		f := &p.Fields[i]
		if f.Index == nil {
			continue
		}
		s := Selection{Field: f}
		typ := f.Type
		if typ.Kind == reflection.KindVector {
			typ = *typ.Elem
		}
		if typ.Kind == reflection.KindTable {
			s.Children = all(typ.Table)
		}
		sel = append(sel, s)
	}
	return sel
}

// encodeBytes encodes v as the buffer root and returns a copy of the finished bytes.
func encodeBytes(t *testing.T, p *reflection.Plan, v any, sel []Selection, lookup Lookup) ([]byte, error) {
	t.Helper()
	e := newEncoder(lookup)
	defer e.release()
	off, err := e.table(p, reflect.ValueOf(v), sel, "")
	if err != nil {
		return nil, err
	}
	e.b.Finish(off)
	return bytes.Clone(e.b.FinishedBytes()), nil
}

// encodeTable encodes v as the buffer root and returns it through the official reader.
func encodeTable(t *testing.T, p *reflection.Plan, v any, sel []Selection, lookup Lookup) (*flatbuffers.Table, error) {
	t.Helper()
	buf, err := encodeBytes(t, p, v, sel, lookup)
	if err != nil {
		return nil, err
	}
	return &flatbuffers.Table{Bytes: buf, Pos: flatbuffers.GetUOffsetT(buf)}, nil
}

func mustTable(t *testing.T, p *reflection.Plan, v any, sel []Selection) *flatbuffers.Table {
	t.Helper()
	tab, err := encodeTable(t, p, v, sel, nil)
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

func child(tab *flatbuffers.Table, id uint16) *flatbuffers.Table {
	o := tab.Offset(slot(id))
	if o == 0 {
		return nil
	}
	return &flatbuffers.Table{Bytes: tab.Bytes, Pos: tab.Indirect(tab.Pos + flatbuffers.UOffsetT(o))}
}

func str(tab *flatbuffers.Table, id uint16) (string, bool) {
	o := tab.Offset(slot(id))
	if o == 0 {
		return "", false
	}
	return string(tab.ByteVector(tab.Pos + flatbuffers.UOffsetT(o))), true
}

// vector returns the start of the vector data and its length.
func vector(tab *flatbuffers.Table, id uint16) (flatbuffers.UOffsetT, int) {
	o := tab.Offset(slot(id))
	if o == 0 {
		return 0, -1
	}
	// Vector and VectorLen take the offset relative to the table.
	return tab.Vector(flatbuffers.UOffsetT(o)), tab.VectorLen(flatbuffers.UOffsetT(o))
}

type Three struct {
	A int32
	B int32
	C string
}

func TestEncodeSelection(t *testing.T) {
	p := plan(t, Three{})
	tab := mustTable(t, p, Three{A: 1, B: 5, C: "c"}, pick(t, p, "a", "c"))
	if got := tab.GetInt32Slot(slot(0), 0); got != 1 {
		t.Errorf("a = %d, want 1", got)
	}
	if tab.Offset(slot(1)) != 0 {
		t.Error("b was not selected and must be absent")
	}
	if s, ok := str(tab, 2); !ok || s != "c" {
		t.Errorf("c = %q, %v", s, ok)
	}
}

type Scalars struct {
	Bool    bool
	Int8    int8
	Int16   int16
	Int32   int32
	Int64   int64
	Uint8   uint8
	Uint16  uint16
	Uint32  uint32
	Uint64  uint64
	Float32 float32
	Float64 float64
	Int     int
	Uint    uint
}

func TestEncodeScalars(t *testing.T) {
	p := plan(t, Scalars{})
	v := Scalars{true, -8, -16, -32, math.MinInt64, 8, 16, 32, math.MaxUint64, 1.5, 2.25, -7, 7}
	tab := mustTable(t, p, v, all(p))
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"bool", tab.GetBoolSlot(slot(0), false), true},
		{"int8", tab.GetInt8Slot(slot(1), 0), int8(-8)},
		{"int16", tab.GetInt16Slot(slot(2), 0), int16(-16)},
		{"int32", tab.GetInt32Slot(slot(3), 0), int32(-32)},
		{"int64", tab.GetInt64Slot(slot(4), 0), int64(math.MinInt64)},
		{"uint8", tab.GetUint8Slot(slot(5), 0), uint8(8)},
		{"uint16", tab.GetUint16Slot(slot(6), 0), uint16(16)},
		{"uint32", tab.GetUint32Slot(slot(7), 0), uint32(32)},
		{"uint64", tab.GetUint64Slot(slot(8), 0), uint64(math.MaxUint64)},
		{"float32", tab.GetFloat32Slot(slot(9), 0), float32(1.5)},
		{"float64", tab.GetFloat64Slot(slot(10), 0), 2.25},
		{"int", tab.GetInt64Slot(slot(11), 0), int64(-7)},
		{"uint", tab.GetUint64Slot(slot(12), 0), uint64(7)},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestEncodeDefaults(t *testing.T) {
	p := plan(t, Three{})
	tab := mustTable(t, p, Three{}, pick(t, p, "a"))
	if got := tab.GetInt32Slot(slot(0), 0); got != 0 {
		t.Errorf("a = %d, want the default 0", got)
	}
}

// Code has text methods on the value, like time.Time.
type Code [2]byte

func (c Code) MarshalText() ([]byte, error) { return []byte{c[0], c[1]}, nil }
func (c *Code) UnmarshalText(b []byte) error {
	if len(b) != 2 {
		return errors.New("code must have 2 characters")
	}
	c[0], c[1] = b[0], b[1]
	return nil
}

type Texts struct {
	Name  string
	At    time.Time
	Code  Code
	Bytes []byte
}

func TestEncodeStrings(t *testing.T) {
	p := plan(t, Texts{})
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	tab := mustTable(t, p, Texts{Name: "ana", At: at, Code: Code{'b', 'r'}, Bytes: []byte{1, 2, 3}}, all(p))
	want := map[uint16]string{0: "ana", 1: "2026-12-18T10:00:00Z", 2: "br", 3: "\x01\x02\x03"}
	for id, w := range want {
		if s, ok := str(tab, id); !ok || s != w {
			t.Errorf("slot %d = %q, want %q", id, s, w)
		}
	}
}

type Item struct {
	ID   int64
	Name string
}

type Vectors struct {
	Ints  []int32
	Fixed [3]uint16
	Names []string
	Items []Item
	Codes []Code
}

func TestEncodeVectors(t *testing.T) {
	p := plan(t, Vectors{})
	v := Vectors{
		Ints:  []int32{1, -2, 3},
		Fixed: [3]uint16{7, 8, 9},
		Names: []string{"x", "y"},
		Items: []Item{{1, "a"}, {2, "b"}},
		Codes: []Code{{'p', 't'}},
	}
	tab := mustTable(t, p, v, all(p))

	start, n := vector(tab, 0)
	if n != 3 || tab.GetInt32(start+4) != -2 {
		t.Errorf("ints: len %d", n)
	}
	start, n = vector(tab, 1)
	if n != 3 || tab.GetUint16(start+4) != 9 {
		t.Errorf("fixed: len %d", n)
	}
	start, n = vector(tab, 2)
	if n != 2 || tab.String(start+4) != "y" {
		t.Errorf("names: len %d", n)
	}
	start, n = vector(tab, 3)
	if n != 2 {
		t.Fatalf("items: len %d", n)
	}
	item := &flatbuffers.Table{Bytes: tab.Bytes, Pos: tab.Indirect(start + 4)}
	if item.GetInt64Slot(slot(0), 0) != 2 {
		t.Error("items[1].id != 2")
	}
	if s, _ := str(item, 1); s != "b" {
		t.Errorf("items[1].name = %q", s)
	}
	start, n = vector(tab, 4)
	if n != 1 || tab.String(start) != "pt" {
		t.Errorf("codes: len %d", n)
	}
}

type Order struct {
	ID    int64
	Owner Item
}

func TestEncodeNested(t *testing.T) {
	p := plan(t, Order{})
	owner := fieldOf(t, p, "owner")
	sel := []Selection{{Field: owner, Children: pick(t, owner.Type.Table, "name")}}
	tab := mustTable(t, p, Order{ID: 9, Owner: Item{ID: 4, Name: "bo"}}, sel)
	if tab.Offset(slot(0)) != 0 {
		t.Error("order.id was not selected")
	}
	o := child(tab, 1)
	if o == nil {
		t.Fatal("owner missing")
	}
	if o.Offset(slot(0)) != 0 {
		t.Error("owner.id was not selected")
	}
	if s, _ := str(o, 1); s != "bo" {
		t.Errorf("owner.name = %q", s)
	}
}

type Optionals struct {
	Age   *int32
	Owner *Item
	Name  *string
}

func TestEncodeOptional(t *testing.T) {
	p := plan(t, Optionals{})
	tab := mustTable(t, p, Optionals{}, all(p))
	for id := range uint16(3) {
		if tab.Offset(slot(id)) != 0 {
			t.Errorf("nil optional slot %d must be absent", id)
		}
	}
	zero, empty := int32(0), ""
	tab = mustTable(t, p, Optionals{Age: &zero, Owner: &Item{}, Name: &empty}, all(p))
	for id := range uint16(3) {
		if tab.Offset(slot(id)) == 0 {
			t.Errorf("non-nil optional slot %d must be written, even at its default", id)
		}
	}
}

type Parent struct{ Name string }

type ScoreOut struct{ Data []int64 }
type Score struct{}

func (Score) Perform(context.Context, []Parent) ScoreOut { return ScoreOut{} }

func resolverPlan(t *testing.T) (*reflection.Plan, *reflection.Field) {
	t.Helper()
	s := reflection.New()
	if err := s.AddField("Parent.score", Score{}); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Analyze(reflect.TypeOf(Parent{}))
	return p, fieldOf(t, p, "score")
}

func TestEncodeLookup(t *testing.T) {
	p, score := resolverPlan(t)
	lookup := func(f *reflection.Field, parent reflect.Value) (reflect.Value, error) {
		if f != score || parent.Interface().(Parent).Name != "p" {
			t.Errorf("lookup got field %v parent %v", f.Name, parent)
		}
		return reflect.ValueOf(int64(42)), nil
	}
	tab, err := encodeTable(t, p, Parent{Name: "p"}, []Selection{{Field: score}}, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if got := tab.GetInt64Slot(slot(score.ID), 0); got != 42 {
		t.Errorf("score = %d, want 42", got)
	}

	failing := func(*reflection.Field, reflect.Value) (reflect.Value, error) {
		return reflect.Value{}, errors.New("db down")
	}
	_, err = encodeTable(t, p, Parent{}, []Selection{{Field: score}}, failing)
	if err == nil || !strings.Contains(err.Error(), "score") || !strings.Contains(err.Error(), "db down") {
		t.Errorf("error = %v, want the path and the lookup error", err)
	}
	if _, err = encodeTable(t, p, Parent{}, []Selection{{Field: score}}, nil); err == nil {
		t.Error("resolver field without lookup: want error")
	}
}

type Owner struct{ Name string }
type TagsOut struct{ Data [][]string }
type Tags struct{}

func (Tags) Perform(context.Context, []Owner) TagsOut { return TagsOut{} }

func TestEncodeLookupAbsent(t *testing.T) {
	s := reflection.New()
	if err := s.AddField("Owner.tags", Tags{}); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Analyze(reflect.TypeOf(Owner{}))
	tags := fieldOf(t, p, "tags")

	absent := func(*reflection.Field, reflect.Value) (reflect.Value, error) { return reflect.Value{}, nil }
	sel := append(all(p), Selection{Field: tags})
	tab, err := encodeTable(t, p, Owner{Name: "p"}, sel, absent)
	if err != nil {
		t.Fatal(err)
	}
	if off := tab.Offset(slot(tags.ID)); off != 0 {
		t.Errorf("tags slot present at %d, want absent", off)
	}
	if name, ok := str(tab, 0); !ok || name != "p" {
		t.Errorf("name = %q, %v; other fields must still be written", name, ok)
	}
}

type BadText struct{}

func (BadText) MarshalText() ([]byte, error) { return nil, errors.New("cannot marshal") }
func (*BadText) UnmarshalText([]byte) error  { return nil }

type (
	WithPtrs  struct{ Users []*Item }
	WithBad   struct{ Value BadText }
	WithIntPs struct{ Nums []*int32 }
)

func TestEncodeErrors(t *testing.T) {
	p := plan(t, WithPtrs{})
	users := fieldOf(t, p, "users")
	sel := []Selection{{Field: users, Children: pick(t, users.Type.Elem.Table, "id")}}
	_, err := encodeTable(t, p, WithPtrs{Users: []*Item{{}, {}, nil}}, sel, nil)
	if err == nil || !strings.Contains(err.Error(), "users.2") {
		t.Errorf("nil element: error = %v, want path users.2", err)
	}

	p = plan(t, WithIntPs{})
	one := int32(1)
	_, err = encodeTable(t, p, WithIntPs{Nums: []*int32{&one, nil}}, all(p), nil)
	if err == nil || !strings.Contains(err.Error(), "nums.1") {
		t.Errorf("nil scalar element: error = %v, want path nums.1", err)
	}

	p = plan(t, WithBad{})
	_, err = encodeTable(t, p, WithBad{}, all(p), nil)
	if err == nil || !strings.Contains(err.Error(), "value") || !strings.Contains(err.Error(), "cannot marshal") {
		t.Errorf("MarshalText: error = %v, want path value", err)
	}
}

type GetItemOut struct{ Data Item }
type GetItem struct{}

func (GetItem) Perform(context.Context, struct{}) GetItemOut { return GetItemOut{} }

func TestEncodeIndependentResults(t *testing.T) {
	s := reflection.New()
	if err := s.AddQuery("item", GetItem{}); err != nil {
		t.Fatal(err)
	}
	op := s.Queries["item"]
	encode := func(name string) []byte {
		b, err := Encode([]Response{{Data: []RootValue{{Op: op, Value: reflect.ValueOf(Item{Name: name}), Selection: all(op.Data.Table)}}}}, nil)
		if err != nil {
			t.Error(err)
		}
		return b
	}
	first := encode("first")
	snapshot := bytes.Clone(first)
	for range 50 {
		encode(strings.Repeat("x", 100))
	}
	if !bytes.Equal(first, snapshot) {
		t.Fatal("a later encode changed an earlier result")
	}

	var wg sync.WaitGroup
	results := make([][]byte, 16)
	for i := range results {
		wg.Go(func() { results[i] = encode(strings.Repeat("y", i)) })
	}
	wg.Wait()
	for i, b := range results {
		if !bytes.Equal(b, encode(strings.Repeat("y", i))) {
			t.Errorf("concurrent result %d differs from a sequential encode", i)
		}
	}
}
