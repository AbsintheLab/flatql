package wire

import (
	"bytes"
	"reflect"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// RootValue is one root field of an operation's result: the use case's Data value.
type RootValue struct {
	Op        *reflection.Operation
	Value     reflect.Value
	Selection []Selection
}

// Error is one RFC 9457 problem plus the GraphQL path; list indices are decimal strings.
type Error struct {
	Type, Title, Detail, Instance string
	Status                        int32
	Path                          []string
}

// Response is one operation's result. A nil Data or Errors leaves that slot absent.
type Response struct {
	Data   []RootValue
	Errors []Error
}

// Encode writes Batch { responses: [Response] } as the buffer root, also for a single
// operation, so clients read one shape.
func Encode(responses []Response, lookup Lookup) ([]byte, error) {
	e := newEncoder(lookup)
	defer e.release()

	offsets := make([]flatbuffers.UOffsetT, len(responses))
	for i, r := range responses {
		off, err := e.response(r)
		if err != nil {
			return nil, err
		}
		offsets[i] = off
	}
	list := e.offsets(offsets)
	e.b.StartObject(1)
	e.b.PrependUOffsetTSlot(0, list, 0)
	e.b.Finish(e.b.EndObject())

	// Copied out: the builder's memory goes back to the pool.
	return bytes.Clone(e.b.FinishedBytes()), nil
}

func (e *encoder) response(r Response) (flatbuffers.UOffsetT, error) {
	var data, errs flatbuffers.UOffsetT
	if r.Data != nil {
		entries := make([]entry, len(r.Data))
		for i, root := range r.Data {
			op := root.Op
			entries[i] = entry{id: op.ID, typ: &op.Data, optional: op.DataOptional, value: root.Value, children: root.Selection, path: op.Name}
		}
		off, err := e.object(entries)
		if err != nil {
			return 0, err
		}
		data = off
	}
	if r.Errors != nil {
		offsets := make([]flatbuffers.UOffsetT, len(r.Errors))
		for i, pe := range r.Errors {
			offsets[i] = e.problem(pe)
		}
		errs = e.offsets(offsets)
	}

	e.b.StartObject(2)
	e.b.PrependUOffsetTSlot(0, data, 0)
	e.b.PrependUOffsetTSlot(1, errs, 0)
	return e.b.EndObject(), nil
}

func (e *encoder) problem(pe Error) flatbuffers.UOffsetT {
	str := func(s string) flatbuffers.UOffsetT {
		if s == "" {
			return 0
		}
		return e.b.CreateString(s)
	}
	typ, title, detail, instance := str(pe.Type), str(pe.Title), str(pe.Detail), str(pe.Instance)
	var path flatbuffers.UOffsetT
	if pe.Path != nil {
		parts := make([]flatbuffers.UOffsetT, len(pe.Path))
		for i, p := range pe.Path {
			parts[i] = e.b.CreateString(p)
		}
		path = e.offsets(parts)
	}

	e.b.StartObject(6)
	e.b.PrependUOffsetTSlot(0, typ, 0)
	e.b.PrependUOffsetTSlot(1, title, 0)
	e.b.PrependInt32Slot(2, pe.Status, 0)
	e.b.PrependUOffsetTSlot(3, detail, 0)
	e.b.PrependUOffsetTSlot(4, instance, 0)
	e.b.PrependUOffsetTSlot(5, path, 0)
	return e.b.EndObject()
}
