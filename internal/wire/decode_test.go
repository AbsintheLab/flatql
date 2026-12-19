package wire

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

type Input struct {
	Flag  bool            // 0
	Num   int32           // 1
	Big   uint64          // 2
	Ratio float64         // 3
	Name  string          // 4
	Code  Code            // 5
	Data  []byte          // 6
	Tags  []string        // 7
	Fixed [2]int16        // 8
	Owner Item            // 9
	Items []*Item         // 10
	Age   *int32          // 11
	File  reflection.File // 12
}

func offsetsVector(b *flatbuffers.Builder, offs ...flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	b.StartVector(4, len(offs), 4)
	for i := len(offs) - 1; i >= 0; i-- {
		b.PrependUOffsetT(offs[i])
	}
	return b.EndVector(len(offs))
}

func itemTable(b *flatbuffers.Builder, id int64, name flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	b.StartObject(2)
	b.PrependInt64Slot(0, id, 0)
	b.PrependUOffsetTSlot(1, name, 0)
	return b.EndObject()
}

func finish(b *flatbuffers.Builder, root flatbuffers.UOffsetT) []byte {
	b.Finish(root)
	return bytes.Clone(b.FinishedBytes())
}

// inputBuffer builds an Input with the official Builder, not with our encoder.
func inputBuffer() []byte {
	b := flatbuffers.NewBuilder(0)
	name, code := b.CreateString("ana"), b.CreateString("br")
	data := b.CreateByteVector([]byte{1, 2})
	tags := offsetsVector(b, b.CreateString("x"), b.CreateString("y"))
	b.StartVector(2, 2, 2)
	b.PrependInt16(4)
	b.PrependInt16(3)
	fixed := b.EndVector(2)
	owner := itemTable(b, 7, b.CreateString("bo"))
	items := offsetsVector(b, itemTable(b, 1, 0))
	fname, ftype, fdata := b.CreateString("a.png"), b.CreateString("image/png"), b.CreateByteVector([]byte{9})
	b.StartObject(3)
	b.PrependUOffsetTSlot(0, fname, 0)
	b.PrependUOffsetTSlot(1, ftype, 0)
	b.PrependUOffsetTSlot(2, fdata, 0)
	file := b.EndObject()

	b.StartObject(13)
	b.PrependBoolSlot(0, true, false)
	b.PrependInt32Slot(1, -5, 0)
	b.PrependUint64Slot(2, 9, 0)
	b.PrependFloat64Slot(3, 0.5, 0)
	b.PrependUOffsetTSlot(4, name, 0)
	b.PrependUOffsetTSlot(5, code, 0)
	b.PrependUOffsetTSlot(6, data, 0)
	b.PrependUOffsetTSlot(7, tags, 0)
	b.PrependUOffsetTSlot(8, fixed, 0)
	b.PrependUOffsetTSlot(9, owner, 0)
	b.PrependUOffsetTSlot(10, items, 0)
	b.PrependInt32(0) // a present optional at its default
	b.Slot(11)
	b.PrependUOffsetTSlot(12, file, 0)
	return finish(b, b.EndObject())
}

func wantInput() Input {
	zero := int32(0)
	return Input{
		Flag: true, Num: -5, Big: 9, Ratio: 0.5, Name: "ana", Code: Code{'b', 'r'},
		Data: []byte{1, 2}, Tags: []string{"x", "y"}, Fixed: [2]int16{3, 4},
		Owner: Item{ID: 7, Name: "bo"}, Items: []*Item{{ID: 1}}, Age: &zero,
		File: reflection.File{Name: "a.png", ContentType: "image/png", Data: []byte{9}},
	}
}

func decode(t *testing.T, buf []byte, v any) (any, error) {
	t.Helper()
	got, err := Decode(buf, plan(t, v))
	if err != nil {
		return nil, err
	}
	return got.Interface(), nil
}

func TestDecode(t *testing.T) {
	got, err := decode(t, inputBuffer(), Input{})
	if err != nil {
		t.Fatal(err)
	}
	if want := wantInput(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestDecodeAbsent(t *testing.T) {
	b := flatbuffers.NewBuilder(0)
	b.StartObject(0)
	got, err := decode(t, finish(b, b.EndObject()), Input{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, Input{}) {
		t.Errorf("got %+v, want the zero Input (nil Age)", got)
	}
}

func TestRoundTrip(t *testing.T) {
	p := plan(t, Input{})
	want := wantInput()
	buf, err := encodeBytes(t, p, want, all(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(buf, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Interface(), want) {
		t.Errorf("round trip changed the value:\ngot  %+v\nwant %+v", got.Interface(), want)
	}
}

// patch returns a copy of buf with a little-endian value written at pos.
func patch(buf []byte, pos int, v uint32, size int) []byte {
	c := bytes.Clone(buf)
	switch size {
	case 2:
		binary.LittleEndian.PutUint16(c[pos:], uint16(v))
	default:
		binary.LittleEndian.PutUint32(c[pos:], v)
	}
	return c
}

// layout returns the root table position and its vtable position.
func layout(buf []byte) (int, int) {
	pos := int(binary.LittleEndian.Uint32(buf))
	return pos, pos - int(int32(binary.LittleEndian.Uint32(buf[pos:])))
}

func TestDecodeBounds(t *testing.T) {
	buf := inputBuffer()
	pos, vt := layout(buf)
	nameField := pos + int(binary.LittleEndian.Uint16(buf[vt+4+2*4:]))

	cases := map[string][]byte{
		"empty":            nil,
		"short root":       {1, 0},
		"root outside":     {0xff, 0, 0, 0},
		"truncated":        buf[:len(buf)-3],
		"vtable outside":   patch(buf, pos, 0x80000001, 4),
		"vtable size odd":  patch(buf, vt, 5, 2),
		"table too small":  patch(buf, vt+2, 2, 2),
		"field outside":    patch(buf, vt+4+2*1, 0xfff0, 2),
		"field past table": patch(buf, vt+4+2*1, uint32(binary.LittleEndian.Uint16(buf[vt+2:])), 2),
		"string outside":   patch(buf, nameField, 0x7fffffff, 4),
	}
	for name, b := range cases {
		if _, err := decode(t, b, Input{}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

type Node struct {
	V    int32
	Next *Node
}

func chain(n int) []byte {
	b := flatbuffers.NewBuilder(0)
	var next flatbuffers.UOffsetT
	for i := range n {
		b.StartObject(2)
		b.PrependInt32Slot(0, int32(i), 0)
		b.PrependUOffsetTSlot(1, next, 0)
		next = b.EndObject()
	}
	return finish(b, next)
}

func TestDecodeDepth(t *testing.T) {
	if _, err := decode(t, chain(64), Node{}); err != nil {
		t.Errorf("64 levels must decode: %v", err)
	}
	_, err := decode(t, chain(65), Node{})
	if err == nil || !strings.Contains(err.Error(), "64") {
		t.Errorf("65 levels: error = %v, want the depth limit", err)
	}
}

type Holder struct{ Items []Item }

// shared builds a Holder whose vector repeats one table n times: tiny input, many objects.
func shared(n int) []byte {
	b := flatbuffers.NewBuilder(0)
	item := itemTable(b, 1, 0)
	b.StartVector(4, n, 4)
	for range n {
		b.PrependUOffsetT(item)
	}
	items := b.EndVector(n)
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, items, 0)
	return finish(b, b.EndObject())
}

type Blob struct{ Data []byte }

type Tree struct{ Left, Right *Tree }

// sharedTree nests depth levels where both children point to the same table: about
// 2^depth tables to decode from a buffer of a few hundred bytes, with no vector.
func sharedTree(depth int) []byte {
	b := flatbuffers.NewBuilder(0)
	var node flatbuffers.UOffsetT
	for range depth {
		b.StartObject(2)
		b.PrependUOffsetTSlot(0, node, 0)
		b.PrependUOffsetTSlot(1, node, 0)
		node = b.EndObject()
	}
	return finish(b, node)
}

func TestDecodeObjectLimit(t *testing.T) {
	if _, err := decode(t, shared(99_999), Holder{}); err != nil {
		t.Errorf("1 + 99,999 objects must decode: %v", err)
	}
	_, err := decode(t, shared(100_000), Holder{})
	if err == nil || !strings.Contains(err.Error(), "100000") {
		t.Errorf("1 + 100,000 objects: error = %v, want the object limit", err)
	}

	_, err = decode(t, sharedTree(20), Tree{})
	if err == nil || !strings.Contains(err.Error(), "100000") {
		t.Errorf("shared tree of 2^20 tables: error = %v, want the object limit", err)
	}

	b := flatbuffers.NewBuilder(0)
	data := b.CreateByteVector(make([]byte, 1<<20))
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, data, 0)
	if _, err := decode(t, finish(b, b.EndObject()), Blob{}); err != nil {
		t.Errorf("a 1 MB []byte is not counted as objects (DEV-1): %v", err)
	}
}

type Ints struct{ Values []int32 }

func TestDecodeVectorLength(t *testing.T) {
	b := flatbuffers.NewBuilder(0)
	b.StartVector(4, 1, 4)
	b.PrependInt32(1)
	vec := b.EndVector(1)
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, vec, 0)
	buf := finish(b, b.EndObject())

	pos, vt := layout(buf)
	field := pos + int(binary.LittleEndian.Uint16(buf[vt+4:]))
	length := field + int(binary.LittleEndian.Uint32(buf[field:]))
	if _, err := decode(t, patch(buf, length, 0xffffffff, 4), Ints{}); err == nil {
		t.Error("a 4-billion-element length must fail before allocating")
	}
}

type Named struct{ Name string }

func stringBuffer(raw []byte) []byte {
	b := flatbuffers.NewBuilder(0)
	s := b.CreateByteString(raw)
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, s, 0)
	return finish(b, b.EndObject())
}

func TestDecodeStrings(t *testing.T) {
	if _, err := decode(t, stringBuffer([]byte{0xff, 0xfe}), Named{}); err == nil {
		t.Error("invalid UTF-8: want error")
	}
	buf := stringBuffer([]byte("ok"))
	i := bytes.Index(buf, []byte("ok\x00"))
	buf[i+2] = 'x'
	if _, err := decode(t, buf, Named{}); err == nil {
		t.Error("missing null terminator: want error")
	}
}

type Pair struct{ Fixed [2]int16 }

func TestDecodeFixedArray(t *testing.T) {
	b := flatbuffers.NewBuilder(0)
	b.StartVector(2, 3, 2)
	for range 3 {
		b.PrependInt16(1)
	}
	vec := b.EndVector(3)
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, vec, 0)
	_, err := decode(t, finish(b, b.EndObject()), Pair{})
	if err == nil || !strings.Contains(err.Error(), "fixed") {
		t.Errorf("error = %v, want a fixed array length error naming the field", err)
	}
}

func TestDecodeUnknownSlot(t *testing.T) {
	b := flatbuffers.NewBuilder(0)
	b.StartObject(6)
	b.PrependInt64Slot(0, 1, 0)
	b.PrependInt32Slot(5, 9, 0)
	_, err := decode(t, finish(b, b.EndObject()), Item{})
	if err == nil || !strings.Contains(err.Error(), "slot 5") {
		t.Errorf("error = %v, want unknown slot 5", err)
	}
}

type Coded struct{ Code Code }

func TestDecodeTextError(t *testing.T) {
	b := flatbuffers.NewBuilder(0)
	s := b.CreateString("abc")
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, s, 0)
	_, err := decode(t, finish(b, b.EndObject()), Coded{})
	if err == nil || !strings.Contains(err.Error(), "code") {
		t.Errorf("error = %v, want an UnmarshalText error naming the field", err)
	}
}

// Tag has MarshalText only on the pointer, so encoding must copy the value first.
type Tag struct{ V string }

func (t *Tag) MarshalText() ([]byte, error) { return []byte("#" + t.V), nil }
func (t *Tag) UnmarshalText(b []byte) error { t.V = strings.TrimPrefix(string(b), "#"); return nil }

type Tagged struct{ Tag Tag }

func TestRoundTripScalars(t *testing.T) {
	for _, want := range []any{
		Scalars{true, -8, -16, -32, -64, 8, 16, 32, 64, 1.5, 2.25, -7, 7},
		Tagged{Tag: Tag{V: "go"}},
	} {
		p := plan(t, want)
		buf, err := encodeBytes(t, p, want, all(p), nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(buf, p)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Interface(), want) {
			t.Errorf("got %+v, want %+v", got.Interface(), want)
		}
	}
}
