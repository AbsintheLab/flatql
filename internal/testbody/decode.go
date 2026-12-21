package testbody

import flatbuffers "github.com/google/flatbuffers/go"

// Decoder inputs shared by the decode unit tests and the fuzz seeds, so both drive the
// decoder with the same shapes.

// Chain builds n nested tables {v: int32 (id 0), next: table (id 1)}: the root holds
// v = n-1 and the innermost v = 0. It reaches the decoder's depth limit.
func Chain(n int) []byte {
	b := flatbuffers.NewBuilder(0)
	var next flatbuffers.UOffsetT
	for i := range n {
		b.StartObject(2)
		b.PrependInt32Slot(0, int32(i), 0)
		slot(b, 1, next)
		next = b.EndObject()
	}
	b.Finish(next)
	return b.FinishedBytes()
}

// Repeat builds a table whose slot 0 is a vector repeating one table {id: int64 = 1}
// n times: a tiny input that decodes to n objects.
func Repeat(n int) []byte {
	b := flatbuffers.NewBuilder(0)
	b.StartObject(2) // the element table has two slots, the second absent
	b.PrependInt64Slot(0, 1, 0)
	item := b.EndObject()
	offs := make([]flatbuffers.UOffsetT, n)
	for i := range offs {
		offs[i] = item
	}
	items := vector(b, offs)
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, items, 0)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}
