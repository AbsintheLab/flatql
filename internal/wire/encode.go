// Package wire converts Go values to and from FlatBuffers using the plans of package
// reflection. Encoding writes only the selected fields; decoding reads untrusted bytes
// with bounds checks and never panics.
package wire

import (
	"encoding"
	"errors"
	"math"
	"reflect"
	"strconv"
	"sync"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// Selection is one selected field and the fields selected under it.
type Selection struct {
	Field    *reflection.Field
	Children []Selection
}

// Lookup returns the value of a resolver field for one parent value.
type Lookup func(f *reflection.Field, parent reflect.Value) (reflect.Value, error)

var encoders = sync.Pool{New: func() any { return &encoder{} }}

type encoder struct {
	b      builder
	lookup Lookup

	// Stacks shared by nested tables and vectors: each pushes above its caller's part
	// and truncates back, so one request reuses the same memory.
	entries []entry
	offs    []flatbuffers.UOffsetT
}

func newEncoder(lookup Lookup) *encoder {
	e := encoders.Get().(*encoder)
	e.lookup = lookup
	e.b.reset()
	return e
}

// release returns the encoder to the pool; the finished bytes are invalid afterwards.
func (e *encoder) release() {
	e.lookup = nil
	e.entries, e.offs = e.entries[:0], e.offs[:0]
	encoders.Put(e)
}

func (e *encoder) table(v reflect.Value, sel []Selection) (flatbuffers.UOffsetT, error) {
	base := len(e.entries)
	for i := range sel {
		f := sel[i].Field
		fv, err := fieldValue(f, v, e.lookup)
		if err != nil {
			return 0, at(f.Name, err)
		}
		if !fv.IsValid() {
			continue // a lookup marks a failed resolver field absent; its error is reported elsewhere
		}
		if err := e.push(f.ID, &f.Type, f.Optional, fv, sel[i].Children); err != nil {
			return 0, at(f.Name, err)
		}
	}
	return e.object(base), nil
}

// fieldValue reads a struct field, or asks lookup for a resolver field. Both the
// FlatBuffers and the JSON writers use it.
func fieldValue(f *reflection.Field, parent reflect.Value, lookup Lookup) (reflect.Value, error) {
	if f.Index != nil {
		return parent.Field(f.Index[0]), nil // embedded fields are rejected, so an index has one step
	}
	if lookup == nil {
		return reflect.Value{}, errors.New("resolver field without a lookup")
	}
	return lookup(f, parent)
}

// push adds one slot to the current table; a nil optional stays absent. FlatBuffers
// needs every string, vector and child table finished before the parent starts, so
// they are built here and object writes the table after them.
func (e *encoder) push(id uint16, typ *reflection.Type, optional bool, v reflect.Value, children []Selection) error {
	if optional {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	en := entry{id: id, kind: typ.Kind, optional: optional}
	if isScalar(typ.Kind) {
		en.bits = scalarBits(typ.Kind, v)
	} else {
		off, err := e.reference(typ, v, children)
		if err != nil {
			return err
		}
		en.off = off
	}
	e.entries = append(e.entries, en)
	return nil
}

// object writes the entries above base as one table and pops them.
func (e *encoder) object(base int) flatbuffers.UOffsetT {
	off := e.b.table(e.entries[base:])
	e.entries = e.entries[:base]
	return off
}

// reference builds a string, vector or table and returns its offset.
func (e *encoder) reference(typ *reflection.Type, v reflect.Value, children []Selection) (flatbuffers.UOffsetT, error) {
	switch typ.Kind {
	case reflection.KindString:
		if !typ.Text {
			return e.b.string(v.String()), nil
		}
		b, err := marshalText(v)
		if err != nil {
			return 0, err
		}
		return e.b.string(string(b)), nil
	case reflection.KindVector:
		return e.vector(typ, v, children)
	default:
		return e.table(v, children)
	}
}

func (e *encoder) vector(typ *reflection.Type, v reflect.Value, children []Selection) (flatbuffers.UOffsetT, error) {
	n := v.Len()
	if typ.Nullable {
		for i := range n {
			if v.Index(i).IsNil() {
				return 0, at(strconv.Itoa(i), errors.New("nil element in a vector"))
			}
		}
	}
	elem := func(i int) reflect.Value {
		if typ.Nullable {
			return v.Index(i).Elem()
		}
		return v.Index(i)
	}

	if typ.Elem.Kind == reflection.KindUByte && v.Kind() == reflect.Slice && !typ.Nullable {
		return e.b.byteVector(v.Bytes()), nil
	}
	if k := typ.Elem.Kind; isScalar(k) {
		size := scalarSize(k)
		e.b.startVector(size, n)
		for i := n - 1; i >= 0; i-- {
			e.b.scalar(size, scalarBits(k, elem(i)))
		}
		return e.b.endVector(n), nil
	}

	base := len(e.offs)
	for i := range n {
		off, err := e.reference(typ.Elem, elem(i), children)
		if err != nil {
			return 0, at(strconv.Itoa(i), err)
		}
		e.offs = append(e.offs, off)
	}
	off := e.b.offsets(e.offs[base:])
	e.offs = e.offs[:base]
	return off, nil
}

func marshalText(v reflect.Value) ([]byte, error) {
	if m, ok := v.Interface().(encoding.TextMarshaler); ok {
		return m.MarshalText()
	}
	// MarshalText on the pointer receiver: encode a copy, since v may not be addressable.
	p := reflect.New(v.Type())
	p.Elem().Set(v)
	m, ok := p.Interface().(encoding.TextMarshaler)
	if !ok {
		return nil, errors.New("type has no MarshalText")
	}
	return m.MarshalText()
}

func isScalar(k reflection.Kind) bool {
	return k >= reflection.KindBool && k <= reflection.KindDouble
}

func scalarSize(k reflection.Kind) int {
	switch k {
	case reflection.KindBool, reflection.KindByte, reflection.KindUByte:
		return 1
	case reflection.KindShort, reflection.KindUShort:
		return 2
	case reflection.KindInt, reflection.KindUInt, reflection.KindFloat:
		return 4
	default:
		return 8
	}
}

// scalarBits returns the value's little-endian bits; only a zero value has none set.
func scalarBits(k reflection.Kind, v reflect.Value) uint64 {
	switch k {
	case reflection.KindBool:
		if v.Bool() {
			return 1
		}
		return 0
	case reflection.KindByte, reflection.KindShort, reflection.KindInt, reflection.KindLong:
		return uint64(v.Int()) // the low bytes of a sign-extended value are the value
	case reflection.KindFloat:
		return uint64(math.Float32bits(float32(v.Float())))
	case reflection.KindDouble:
		return math.Float64bits(v.Float())
	default:
		return v.Uint()
	}
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}
