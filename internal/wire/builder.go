package wire

import (
	"bytes"
	"encoding/binary"
	"math"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// builder writes a FlatBuffer from the end of buf towards its start, byte for byte like
// flatbuffers.Builder (TestBuilder checks it). It knows every field of a table when the
// table is written, so it grows the buffer and looks for an equal vtable once per
// table. Offsets count from the end of the buffer.
type builder struct {
	buf      []byte
	head     int // first written byte
	minalign int
	vtables  []flatbuffers.UOffsetT
	vt       []byte // vtable being built
}

func (b *builder) reset() {
	b.head, b.minalign = len(b.buf), 1
	b.vtables = b.vtables[:0]
}

func (b *builder) offset() flatbuffers.UOffsetT {
	return flatbuffers.UOffsetT(len(b.buf) - b.head)
}

// reserve makes room for n more bytes.
func (b *builder) reserve(n int) {
	if n <= b.head {
		return
	}
	used := len(b.buf) - b.head
	if used+n > math.MaxInt32 {
		panic("flatbuffers cannot exceed 2 gigabytes")
	}
	grown := make([]byte, min(max(2*len(b.buf), used+n), math.MaxInt32))
	copy(grown[len(grown)-used:], b.buf[b.head:])
	b.buf, b.head = grown, len(grown)-used
}

// align pads so that size-aligned data starts after extra more bytes. The padding is
// cleared, since the buffer is reused.
func (b *builder) align(size, extra int) {
	b.minalign = max(b.minalign, size)
	for range -(len(b.buf) - b.head + extra) & (size - 1) {
		b.head--
		b.buf[b.head] = 0
	}
}

// scalar writes an aligned value of size bytes; the room is already reserved.
func (b *builder) scalar(size int, bits uint64) {
	b.align(size, 0)
	b.head -= size
	switch p := b.buf[b.head:]; size {
	case 1:
		p[0] = byte(bits)
	case 2:
		binary.LittleEndian.PutUint16(p, uint16(bits))
	case 4:
		binary.LittleEndian.PutUint32(p, uint32(bits))
	default:
		binary.LittleEndian.PutUint64(p, bits)
	}
}

// ref writes an offset relative to its own position.
func (b *builder) ref(off flatbuffers.UOffsetT) {
	b.align(flatbuffers.SizeUOffsetT, 0)
	b.scalar(flatbuffers.SizeUOffsetT, uint64(b.offset()-off+flatbuffers.SizeUOffsetT))
}

// maxPad bounds the alignment padding of one value.
const maxPad = 8

// startVector reserves and aligns a vector of n elements. The caller writes them last
// to first and then calls endVector.
func (b *builder) startVector(size, n int) {
	b.reserve(size*n + 2*maxPad + flatbuffers.SizeUOffsetT)
	b.align(flatbuffers.SizeUOffsetT, size*n)
	b.align(size, size*n)
}

func (b *builder) endVector(n int) flatbuffers.UOffsetT {
	b.scalar(flatbuffers.SizeUOffsetT, uint64(n))
	return b.offset()
}

func (b *builder) byteVector(v []byte) flatbuffers.UOffsetT {
	b.startVector(1, len(v))
	b.head -= len(v)
	copy(b.buf[b.head:], v)
	return b.endVector(len(v))
}

func (b *builder) string(s string) flatbuffers.UOffsetT {
	b.startVector(1, len(s)+1)
	b.head--
	b.buf[b.head] = 0
	b.head -= len(s)
	copy(b.buf[b.head:], s)
	return b.endVector(len(s))
}

func (b *builder) offsets(offs []flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	b.startVector(flatbuffers.SizeUOffsetT, len(offs))
	for i := len(offs) - 1; i >= 0; i-- {
		b.ref(offs[i])
	}
	return b.endVector(len(offs))
}

// table writes the entries and their vtable, sharing an equal earlier vtable. A scalar
// at its default is left out unless it is optional: readers must see a non-nil one.
func (b *builder) table(entries []entry) flatbuffers.UOffsetT {
	slots := 0
	for i := range entries {
		if entries[i].written() {
			slots = max(slots, int(entries[i].id)+1)
		}
	}
	vtSize := 4 + 2*slots
	b.reserve(len(entries)*(8+maxPad) + flatbuffers.SizeSOffsetT + maxPad + vtSize)
	if cap(b.vt) < vtSize {
		b.vt = make([]byte, vtSize)
	}
	vt := b.vt[:vtSize]
	clear(vt)

	start := b.offset()
	for i := range entries {
		en := &entries[i]
		if !en.written() {
			continue
		}
		if isScalar(en.kind) {
			b.scalar(scalarSize(en.kind), en.bits)
		} else {
			b.ref(en.off)
		}
		// The field's offset from the end, until the table's start is known.
		binary.LittleEndian.PutUint16(vt[4+2*int(en.id):], uint16(b.offset()-start))
	}
	b.scalar(flatbuffers.SizeSOffsetT, 0) // the vtable's position, set below
	pos := b.offset()
	size := uint16(pos - start)
	for i := 4; i < vtSize; i += 2 {
		if off := binary.LittleEndian.Uint16(vt[i:]); off != 0 {
			binary.LittleEndian.PutUint16(vt[i:], size-off)
		}
	}
	binary.LittleEndian.PutUint16(vt, uint16(vtSize))
	binary.LittleEndian.PutUint16(vt[2:], size)

	at := b.vtable(vt)
	binary.LittleEndian.PutUint32(b.buf[len(b.buf)-int(pos):], uint32(at)-uint32(pos))
	return pos
}

// vtable returns the offset of an equal vtable already written, or writes vt. The
// newest come first: neighbours in a list usually share theirs.
func (b *builder) vtable(vt []byte) flatbuffers.UOffsetT {
	for i := len(b.vtables) - 1; i >= 0; i-- {
		old := b.buf[len(b.buf)-int(b.vtables[i]):]
		// Like flatbuffers.Builder, this ignores the table size at bytes 2 and 3, which
		// varies with padding.
		if len(old) >= len(vt) && bytes.Equal(old[:2], vt[:2]) && bytes.Equal(old[4:len(vt)], vt[4:]) {
			return b.vtables[i]
		}
	}
	b.head -= len(vt)
	copy(b.buf[b.head:], vt)
	b.vtables = append(b.vtables, b.offset())
	return b.offset()
}

// finish writes the root offset and returns the buffer, valid until reset.
func (b *builder) finish(root flatbuffers.UOffsetT) []byte {
	b.reserve(b.minalign + flatbuffers.SizeUOffsetT + maxPad)
	b.align(b.minalign, flatbuffers.SizeUOffsetT)
	b.ref(root)
	return b.buf[b.head:]
}

// entry is one present slot of the table being built.
type entry struct {
	id       uint16
	kind     reflection.Kind
	optional bool
	bits     uint64               // scalars
	off      flatbuffers.UOffsetT // everything else; 0 is absent
}

func (en *entry) written() bool {
	if isScalar(en.kind) {
		return en.optional || en.bits != 0
	}
	return en.off != 0
}
