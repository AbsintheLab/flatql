package testbody

import (
	"encoding/binary"
	"errors"
	"fmt"

	flatbuffers "github.com/google/flatbuffers/go"
)

// Readers over flatbuffers.Table, the official reader, so tests check the library's
// output with code it does not own. Slot IDs are field IDs, as in the schema.

// Slot converts a field ID to the vtable offset the official reader expects.
func Slot(id uint16) flatbuffers.VOffsetT { return flatbuffers.VOffsetT(4 + 2*id) }

// Root returns the buffer's root table.
func Root(buf []byte) *flatbuffers.Table {
	return &flatbuffers.Table{Bytes: buf, Pos: flatbuffers.UOffsetT(binary.LittleEndian.Uint32(buf))}
}

// Child returns the table in slot id, or nil when the slot is absent.
func Child(t *flatbuffers.Table, id uint16) *flatbuffers.Table {
	off := t.Offset(Slot(id))
	if off == 0 {
		return nil
	}
	return &flatbuffers.Table{Bytes: t.Bytes, Pos: t.Indirect(t.Pos + flatbuffers.UOffsetT(off))}
}

// Has reports whether slot id is present, which String alone cannot tell from "".
func Has(t *flatbuffers.Table, id uint16) bool { return t.Offset(Slot(id)) != 0 }

// Vector returns the start of the vector data in slot id and its length, or length -1
// when the slot is absent. Scalar and string elements are read from the start.
func Vector(t *flatbuffers.Table, id uint16) (flatbuffers.UOffsetT, int) {
	off := flatbuffers.UOffsetT(t.Offset(Slot(id)))
	if off == 0 {
		return 0, -1
	}
	// Vector and VectorLen take the offset relative to the table.
	return t.Vector(off), t.VectorLen(off)
}

// Len returns the length of the vector in slot id, or -1 when the slot is absent.
func Len(t *flatbuffers.Table, id uint16) int {
	_, n := Vector(t, id)
	return n
}

// Table returns element i of the table vector in slot id.
func Table(t *flatbuffers.Table, id uint16, i int) *flatbuffers.Table {
	start, _ := Vector(t, id)
	return &flatbuffers.Table{Bytes: t.Bytes, Pos: t.Indirect(start + flatbuffers.UOffsetT(i*flatbuffers.SizeUOffsetT))}
}

// String returns the string in slot id, or "" when the slot is absent.
func String(t *flatbuffers.Table, id uint16) string {
	off := t.Offset(Slot(id))
	if off == 0 {
		return ""
	}
	return string(t.ByteVector(t.Pos + flatbuffers.UOffsetT(off)))
}

// Data returns the data table of the only response of a Batch buffer, or an error when
// the buffer is too short, holds another number of responses, or has no data.
func Data(buf []byte) (*flatbuffers.Table, error) {
	if len(buf) < flatbuffers.SizeUOffsetT {
		return nil, fmt.Errorf("body of %d bytes", len(buf))
	}
	batch := Root(buf)
	if n := Len(batch, 0); n != 1 {
		return nil, fmt.Errorf("batch with %d responses", n)
	}
	data := Child(Table(batch, 0, 0), 0)
	if data == nil {
		return nil, errors.New("response without data")
	}
	return data, nil
}
