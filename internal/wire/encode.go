// Package wire converts Go values to and from FlatBuffers using the plans of package
// reflection. Encoding writes only the selected fields; decoding reads untrusted bytes
// with bounds checks and never panics.
package wire

import (
	"encoding"
	"errors"
	"fmt"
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

var builders = sync.Pool{New: func() any { return flatbuffers.NewBuilder(1024) }}

type encoder struct {
	b      *flatbuffers.Builder
	lookup Lookup
}

func newEncoder(lookup Lookup) *encoder {
	return &encoder{b: builders.Get().(*flatbuffers.Builder), lookup: lookup}
}

// release returns the builder to the pool; callers copy the finished bytes first.
func (e *encoder) release() {
	e.b.Reset()
	builders.Put(e.b)
}

// entry is one slot to write in the table being built.
type entry struct {
	id       uint16
	typ      *reflection.Type
	optional bool
	value    reflect.Value
	children []Selection
	path     string
}

func (e *encoder) table(p *reflection.Plan, v reflect.Value, sel []Selection, path string) (flatbuffers.UOffsetT, error) {
	entries := make([]entry, 0, len(sel))
	for _, s := range sel {
		f := s.Field
		fpath := join(path, f.Name)
		fv, err := fieldValue(f, v, e.lookup, fpath)
		if err != nil {
			return 0, err
		}
		if !fv.IsValid() {
			continue // a lookup marks a failed resolver field absent; its error is reported elsewhere
		}
		entries = append(entries, entry{id: f.ID, typ: &f.Type, optional: f.Optional, value: fv, children: s.Children, path: fpath})
	}
	return e.object(entries)
}

// fieldValue reads a struct field, or asks lookup for a resolver field. Both the
// FlatBuffers and the JSON writers use it.
func fieldValue(f *reflection.Field, parent reflect.Value, lookup Lookup, path string) (reflect.Value, error) {
	if f.Index != nil {
		return parent.FieldByIndex(f.Index), nil
	}
	if lookup == nil {
		return reflect.Value{}, fmt.Errorf("%s: resolver field without a lookup", path)
	}
	v, err := lookup(f, parent)
	if err != nil {
		return reflect.Value{}, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// object builds a table. FlatBuffers needs every string, vector and child table
// finished before the parent starts, hence the two passes.
func (e *encoder) object(entries []entry) (flatbuffers.UOffsetT, error) {
	offsets := make([]flatbuffers.UOffsetT, len(entries))
	absent := make([]bool, len(entries))
	slots := 0
	for i := range entries {
		en := &entries[i]
		if en.optional {
			if en.value.IsNil() {
				absent[i] = true
				continue
			}
			en.value = en.value.Elem()
		}
		slots = max(slots, int(en.id)+1)
		if !isScalar(en.typ.Kind) {
			off, err := e.reference(en.typ, en.value, en.children, en.path)
			if err != nil {
				return 0, err
			}
			offsets[i] = off
		}
	}

	e.b.StartObject(slots)
	for i, en := range entries {
		if absent[i] {
			continue
		}
		switch {
		case isScalar(en.typ.Kind) && (en.optional || !en.value.IsZero()):
			// Non-nil optionals are written even at their default, so readers see them.
			prependScalar(e.b, en.typ.Kind, en.value)
			e.b.Slot(int(en.id))
		case !isScalar(en.typ.Kind):
			e.b.PrependUOffsetTSlot(int(en.id), offsets[i], 0)
		}
	}
	return e.b.EndObject(), nil
}

// reference builds a string, vector or table and returns its offset.
func (e *encoder) reference(typ *reflection.Type, v reflect.Value, children []Selection, path string) (flatbuffers.UOffsetT, error) {
	switch typ.Kind {
	case reflection.KindString:
		if !typ.Text {
			return e.b.CreateString(v.String()), nil
		}
		b, err := marshalText(v)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", path, err)
		}
		return e.b.CreateByteString(b), nil
	case reflection.KindVector:
		return e.vector(typ, v, children, path)
	default:
		return e.table(typ.Table, v, children, path)
	}
}

func (e *encoder) vector(typ *reflection.Type, v reflect.Value, children []Selection, path string) (flatbuffers.UOffsetT, error) {
	n := v.Len()
	elems := make([]reflect.Value, n)
	for i := range n {
		ev := v.Index(i)
		if typ.Nullable {
			if ev.IsNil() {
				return 0, fmt.Errorf("%s.%d: nil element in a vector", path, i)
			}
			ev = ev.Elem()
		}
		elems[i] = ev
	}

	if k := typ.Elem.Kind; isScalar(k) {
		size := scalarSize(k)
		e.b.StartVector(size, n, size)
		for i := n - 1; i >= 0; i-- {
			prependScalar(e.b, k, elems[i])
		}
		return e.b.EndVector(n), nil
	}

	offsets := make([]flatbuffers.UOffsetT, n)
	for i, ev := range elems {
		off, err := e.reference(typ.Elem, ev, children, path+"."+strconv.Itoa(i))
		if err != nil {
			return 0, err
		}
		offsets[i] = off
	}
	return e.offsets(offsets), nil
}

func (e *encoder) offsets(offsets []flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	e.b.StartVector(flatbuffers.SizeUOffsetT, len(offsets), flatbuffers.SizeUOffsetT)
	for i := len(offsets) - 1; i >= 0; i-- {
		e.b.PrependUOffsetT(offsets[i])
	}
	return e.b.EndVector(len(offsets))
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

func prependScalar(b *flatbuffers.Builder, k reflection.Kind, v reflect.Value) {
	switch k {
	case reflection.KindBool:
		b.PrependBool(v.Bool())
	case reflection.KindByte:
		b.PrependInt8(int8(v.Int()))
	case reflection.KindShort:
		b.PrependInt16(int16(v.Int()))
	case reflection.KindInt:
		b.PrependInt32(int32(v.Int()))
	case reflection.KindLong:
		b.PrependInt64(v.Int())
	case reflection.KindUByte:
		b.PrependUint8(uint8(v.Uint()))
	case reflection.KindUShort:
		b.PrependUint16(uint16(v.Uint()))
	case reflection.KindUInt:
		b.PrependUint32(uint32(v.Uint()))
	case reflection.KindULong:
		b.PrependUint64(v.Uint())
	case reflection.KindFloat:
		b.PrependFloat32(float32(v.Float()))
	case reflection.KindDouble:
		b.PrependFloat64(v.Float())
	}
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}
