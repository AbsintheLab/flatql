// Package reflection analyzes Go types and use cases once, at registration, and keeps
// the resulting plans so the request path never inspects a type again.
package reflection

import "reflect"

// Kind is the FlatBuffers type a Go type maps to.
type Kind uint8

const (
	KindBool Kind = iota + 1
	KindByte
	KindShort
	KindInt
	KindLong
	KindUByte
	KindUShort
	KindUInt
	KindULong
	KindFloat
	KindDouble
	KindString
	KindVector
	KindTable
)

// maxSlotID is the highest slot a table can hold: a vtable is at most 65535 bytes,
// 4 bytes of header plus 2 bytes per slot.
const maxSlotID = 32764

// Type describes how one Go type is encoded.
type Type struct {
	Kind     Kind
	Elem     *Type // KindVector: element type
	Table    *Plan // KindTable
	FixedLen int   // [N]T: N; 0 otherwise
	Nullable bool  // KindVector of []*T: elements may be nil
	Text     bool  // encoded through MarshalText and UnmarshalText
	Go       reflect.Type
}

// Field is one slot of a table.
type Field struct {
	Name     string
	ID       uint16
	Type     Type
	Optional bool       // *T: absent means nil
	Index    []int      // struct field index; nil for resolver fields
	Resolver *Operation // set for resolver fields only
}

// Plan is the cached layout of one struct type.
type Plan struct {
	Name   string
	Go     reflect.Type
	Fields []Field // declaration order, then resolver fields in registration order
}
