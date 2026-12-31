package wire

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// TestBuilder writes random trees with builder and flatbuffers.Builder and wants the
// same bytes. One builder serves every round, so stale bytes would show.
func TestBuilder(t *testing.T) {
	var b builder
	for seed := range uint64(2000) {
		r := rand.New(rand.NewPCG(seed, 1))
		b.reset()
		o := flatbuffers.NewBuilder(0)
		x, y := randomTable(r, &b, o, 0)
		o.Finish(y)
		if got, want := b.finish(x), o.FinishedBytes(); !bytes.Equal(got, want) {
			t.Fatalf("seed %d:\ngot  %x\nwant %x", seed, got, want)
		}
	}
}

func randomTable(r *rand.Rand, b *builder, o *flatbuffers.Builder, depth int) (x, y flatbuffers.UOffsetT) {
	var entries []entry
	var refs []flatbuffers.UOffsetT // the official builder's offsets, by entry
	for id := range uint16(r.IntN(7)) {
		en := entry{id: id, kind: reflection.Kind(1 + r.IntN(int(reflection.KindTable))), optional: r.IntN(3) == 0}
		var ref flatbuffers.UOffsetT
		switch {
		case r.IntN(5) == 0:
			continue // absent
		case isScalar(en.kind):
			if r.IntN(3) > 0 {
				en.bits = r.Uint64() >> (64 - 8*scalarSize(en.kind))
			}
			if en.kind == reflection.KindBool {
				en.bits &= 1
			}
		case en.kind == reflection.KindString:
			s := strings.Repeat("x", r.IntN(20))
			en.off, ref = b.string(s), o.CreateString(s)
		case en.kind == reflection.KindVector && r.IntN(2) == 0:
			v := bytes.Repeat([]byte{7}, r.IntN(20))
			en.off, ref = b.byteVector(v), o.CreateByteVector(v)
		case en.kind == reflection.KindVector && r.IntN(2) == 0:
			n := r.IntN(5)
			b.startVector(8, n)
			o.StartVector(8, n, 8)
			for i := range n {
				b.scalar(8, uint64(i))
				o.PrependUint64(uint64(i))
			}
			en.off, ref = b.endVector(n), o.EndVector(n)
		case depth == 4:
			continue
		case en.kind == reflection.KindVector:
			var xs, ys []flatbuffers.UOffsetT
			for range r.IntN(4) {
				cx, cy := randomTable(r, b, o, depth+1)
				xs, ys = append(xs, cx), append(ys, cy)
			}
			en.off = b.offsets(xs)
			o.StartVector(4, len(ys), 4)
			for i := len(ys) - 1; i >= 0; i-- {
				o.PrependUOffsetT(ys[i])
			}
			ref = o.EndVector(len(ys))
		default:
			en.off, ref = randomTable(r, b, o, depth+1)
		}
		entries, refs = append(entries, en), append(refs, ref)
	}

	o.StartObject(8)
	for i, en := range entries {
		if !en.written() {
			continue
		}
		if !isScalar(en.kind) {
			o.PrependUOffsetTSlot(int(en.id), refs[i], 0)
			continue
		}
		switch scalarSize(en.kind) {
		case 1:
			o.PrependUint8(uint8(en.bits))
		case 2:
			o.PrependUint16(uint16(en.bits))
		case 4:
			o.PrependUint32(uint32(en.bits))
		default:
			o.PrependUint64(en.bits)
		}
		o.Slot(int(en.id))
	}
	return b.table(entries), o.EndObject()
}
