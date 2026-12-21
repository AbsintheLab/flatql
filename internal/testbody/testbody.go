// Package testbody holds helpers shared by the tests of several packages: a request
// body builder, readers over the official FlatBuffers reader, and the benchmark
// fixture. The builder writes the request wire schema of package request with
// flatbuffers.Builder directly, independent of the library's own encoders. Only
// tests import this package.
package testbody

import flatbuffers "github.com/google/flatbuffers/go"

// Selection is one field selected by name.
type Selection struct {
	Name       string
	Arguments  string
	Include    string
	Skip       string
	Selections []Selection
}

// Variable carries a root field's input table, or a boolean for a directive.
type Variable struct {
	Name  string
	Input []byte
	Bool  bool
}

// Operation is one operation of the request.
type Operation struct {
	Mutation   bool
	Selections []Selection
	Variables  []Variable
}

// Request returns the body of a request carrying ops.
func Request(ops ...Operation) []byte {
	b := flatbuffers.NewBuilder(0)
	offs := make([]flatbuffers.UOffsetT, len(ops))
	for i, op := range ops {
		doc := b.CreateByteVector(document(op))
		vars := make([]flatbuffers.UOffsetT, len(op.Variables))
		for j, v := range op.Variables {
			name := b.CreateString(v.Name)
			var input flatbuffers.UOffsetT
			if v.Input != nil {
				input = b.CreateByteVector(v.Input)
			}
			b.StartObject(3)
			b.PrependUOffsetTSlot(0, name, 0)
			slot(b, 1, input)
			b.PrependBoolSlot(2, v.Bool, false)
			vars[j] = b.EndObject()
		}
		var varVec flatbuffers.UOffsetT
		if len(vars) > 0 {
			varVec = vector(b, vars)
		}
		b.StartObject(3)
		b.PrependUOffsetTSlot(0, doc, 0)
		slot(b, 1, varVec)
		offs[i] = b.EndObject()
	}
	list := vector(b, offs)
	b.StartObject(1)
	b.PrependUOffsetTSlot(0, list, 0)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}

// document is the nested Document buffer of one operation.
func document(op Operation) []byte {
	b := flatbuffers.NewBuilder(0)
	sels := selections(b, op.Selections)
	b.StartObject(3)
	b.PrependBoolSlot(0, op.Mutation, false)
	slot(b, 1, sels)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}

func selections(b *flatbuffers.Builder, sels []Selection) flatbuffers.UOffsetT {
	if len(sels) == 0 {
		return 0
	}
	offs := make([]flatbuffers.UOffsetT, len(sels))
	for i, s := range sels {
		var strs [4]flatbuffers.UOffsetT
		for j, str := range [...]string{s.Name, s.Arguments, s.Include, s.Skip} {
			if str != "" {
				strs[j] = b.CreateString(str)
			}
		}
		children := selections(b, s.Selections)
		b.StartObject(7)
		slot(b, 1, strs[0]) // name
		slot(b, 3, strs[1]) // arguments
		slot(b, 4, strs[2]) // include
		slot(b, 5, strs[3]) // skip
		slot(b, 6, children)
		offs[i] = b.EndObject()
	}
	return vector(b, offs)
}

func vector(b *flatbuffers.Builder, offs []flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	b.StartVector(flatbuffers.SizeUOffsetT, len(offs), flatbuffers.SizeUOffsetT)
	for i := len(offs) - 1; i >= 0; i-- {
		b.PrependUOffsetT(offs[i])
	}
	return b.EndVector(len(offs))
}

// slot writes an offset slot; 0 means absent, so it is skipped.
func slot(b *flatbuffers.Builder, id int, off flatbuffers.UOffsetT) {
	if off != 0 {
		b.PrependUOffsetTSlot(id, off, 0)
	}
}
