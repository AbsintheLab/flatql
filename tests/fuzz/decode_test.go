package fuzz

import (
	"reflect"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/testbody"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// Input covers each kind the decoder reads: scalars, a string, bytes, a string vector,
// an optional scalar and a nested table.
type Input struct {
	Flag bool            // 0
	Num  int32           // 1
	Name string          // 2
	Data []byte          // 3
	Tags []string        // 4
	Age  *int32          // 5
	File reflection.File // 6
}

// Node and Holder match the layouts of testbody.Chain and testbody.Repeat.
type Node struct {
	V    int32
	Next *Node
}

type Item struct {
	ID   int64
	Name string
}

type Holder struct{ Items []Item }

// inputTable builds a valid Input with the official Builder.
func inputTable() []byte {
	b := flatbuffers.NewBuilder(0)
	name, data := b.CreateString("ana"), b.CreateByteVector([]byte{1, 2})
	x, y := b.CreateString("x"), b.CreateString("y")
	b.StartVector(flatbuffers.SizeUOffsetT, 2, flatbuffers.SizeUOffsetT)
	b.PrependUOffsetT(y)
	b.PrependUOffsetT(x)
	tags := b.EndVector(2)
	fname, ftype := b.CreateString("a.png"), b.CreateString("image/png")
	b.StartObject(3)
	b.PrependUOffsetTSlot(0, fname, 0)
	b.PrependUOffsetTSlot(1, ftype, 0)
	file := b.EndObject()

	b.StartObject(7)
	b.PrependBoolSlot(0, true, false)
	b.PrependInt32Slot(1, -5, 0)
	b.PrependUOffsetTSlot(2, name, 0)
	b.PrependUOffsetTSlot(3, data, 0)
	b.PrependUOffsetTSlot(4, tags, 0)
	b.PrependInt32Slot(5, 30, 0)
	b.PrependUOffsetTSlot(6, file, 0)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}

func decodePlans(tb testing.TB) []*reflection.Plan {
	s := reflection.New()
	plans := make([]*reflection.Plan, 0, 3)
	for _, v := range []any{Input{}, Node{}, Holder{}} {
		p, err := s.Analyze(reflect.TypeOf(v))
		if err != nil {
			tb.Fatal(err)
		}
		plans = append(plans, p)
	}
	return plans
}

// TestDecodeSeeds keeps the seeds honest: each valid seed decodes with its plan.
func TestDecodeSeeds(t *testing.T) {
	plans := decodePlans(t)
	for i, buf := range [][]byte{inputTable(), testbody.Chain(3), testbody.Repeat(4)} {
		if _, err := wire.Decode(buf, plans[i]); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
}

// FuzzDecode feeds arbitrary bytes to the decoder: it may return errors, never panic.
func FuzzDecode(f *testing.F) {
	f.Add(inputTable())
	f.Add(testbody.Chain(3))
	f.Add(testbody.Repeat(4))
	f.Add([]byte{})
	f.Add([]byte{4, 0, 0, 0, 0xfc, 0xff, 0xff, 0xff}) // vtable past the end of the buffer

	plans := decodePlans(f)
	f.Fuzz(func(t *testing.T, buf []byte) {
		for _, p := range plans {
			// Errors are the expected outcome for bad input; a success must hold the plan's type.
			v, err := wire.Decode(buf, p)
			if err == nil && v.Type() != p.Go {
				t.Fatalf("decoded %s, want %s", v.Type(), p.Go)
			}
		}
	})
}
