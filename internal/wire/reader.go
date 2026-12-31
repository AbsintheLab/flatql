package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"
)

// Limits against inputs that expand: offsets may share or nest targets, so a small
// buffer could otherwise produce huge or deeply nested values.
const (
	maxDepth   = 64
	maxObjects = 100_000
)

// reader reads untrusted bytes. Every access is bounds-checked, so no input can make
// it index outside the buffer.
type reader struct {
	buf     []byte
	depth   int
	objects int
}

func (r *reader) check(pos, size uint64) error {
	if pos+size > uint64(len(r.buf)) {
		return r.outside(pos, size)
	}
	return nil
}

// outside is apart so that check is inlined.
func (r *reader) outside(pos, size uint64) error {
	return fmt.Errorf("%d bytes at offset %d are outside the %d-byte buffer", size, pos, len(r.buf))
}

func (r *reader) u8(pos int) (uint8, error) {
	if err := r.check(uint64(pos), 1); err != nil {
		return 0, err
	}
	return r.buf[pos], nil
}

func (r *reader) u16(pos int) (uint16, error) {
	if err := r.check(uint64(pos), 2); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(r.buf[pos:]), nil
}

func (r *reader) u32(pos int) (uint32, error) {
	if err := r.check(uint64(pos), 4); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(r.buf[pos:]), nil
}

func (r *reader) u64(pos int) (uint64, error) {
	if err := r.check(uint64(pos), 8); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(r.buf[pos:]), nil
}

// deref follows the unsigned offset stored at pos.
func (r *reader) deref(pos int) (int, error) {
	off, err := r.u32(pos)
	if err != nil {
		return 0, err
	}
	target := uint64(pos) + uint64(off)
	if target >= uint64(len(r.buf)) {
		return 0, fmt.Errorf("offset at %d points outside the buffer", pos)
	}
	return int(target), nil
}

type table struct {
	pos, vt, vtSize, size int
}

func (r *reader) table(pos int) (table, error) {
	so, err := r.u32(pos)
	if err != nil {
		return table{}, err
	}
	vt := int64(pos) - int64(int32(so))
	if vt < 0 || r.check(uint64(vt), 4) != nil {
		return table{}, errors.New("vtable outside the buffer")
	}
	vtSize := int(binary.LittleEndian.Uint16(r.buf[vt:]))
	size := int(binary.LittleEndian.Uint16(r.buf[vt+2:]))
	if vtSize < 4 || vtSize%2 != 0 || r.check(uint64(vt), uint64(vtSize)) != nil {
		return table{}, errors.New("invalid vtable")
	}
	if size < 4 || r.check(uint64(pos), uint64(size)) != nil {
		return table{}, errors.New("invalid table size")
	}
	return table{pos: pos, vt: int(vt), vtSize: vtSize, size: size}, nil
}

// slot returns the field offset inside the table; false when the field is absent.
func (r *reader) slot(t table, id int) (int, bool) {
	entry := 4 + 2*id
	if entry+2 > t.vtSize {
		return 0, false
	}
	off := binary.LittleEndian.Uint16(r.buf[t.vt+entry:]) // inside: the vtable was checked
	return int(off), off != 0
}

// str returns the bytes of the string at pos, still inside the buffer.
func (r *reader) str(pos int) ([]byte, error) {
	n, err := r.u32(pos)
	if err != nil {
		return nil, err
	}
	start := pos + 4
	if err := r.check(uint64(start), uint64(n)+1); err != nil {
		return nil, err
	}
	end := start + int(n)
	if r.buf[end] != 0 {
		return nil, errors.New("string without null terminator")
	}
	if !utf8.Valid(r.buf[start:end]) {
		return nil, errors.New("string is not valid UTF-8")
	}
	return r.buf[start:end], nil
}

func (r *reader) enter() error {
	r.depth++
	if r.depth > maxDepth {
		return fmt.Errorf("nesting deeper than %d levels", maxDepth)
	}
	return nil
}

func (r *reader) leave() { r.depth-- }

// fits checks the object budget for n more objects, before anything is allocated.
func (r *reader) fits(n int) error {
	if r.objects+n > maxObjects {
		return fmt.Errorf("more than %d objects", maxObjects)
	}
	return nil
}

// reserve takes n objects from the budget.
func (r *reader) reserve(n int) error {
	if err := r.fits(n); err != nil {
		return err
	}
	r.objects += n
	return nil
}
