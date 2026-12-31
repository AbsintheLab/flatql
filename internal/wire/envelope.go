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
	var out []byte
	err := EncodeTo(responses, lookup, func(b []byte) { out = bytes.Clone(b) })
	return out, err
}

// EncodeTo is Encode without the copy: send must not keep the bytes, whose memory goes
// back to the pool when it returns. On an error send is not called.
func EncodeTo(responses []Response, lookup Lookup, send func([]byte)) error {
	e := newEncoder(lookup)
	defer e.release()

	offsets := make([]flatbuffers.UOffsetT, len(responses))
	for i, r := range responses {
		off, err := e.response(r)
		if err != nil {
			return err
		}
		offsets[i] = off
	}
	send(e.b.finish(e.refs(e.b.offsets(offsets))))
	return nil
}

func (e *encoder) response(r Response) (flatbuffers.UOffsetT, error) {
	var data, errs flatbuffers.UOffsetT
	if r.Data != nil {
		base := len(e.entries)
		for _, root := range r.Data {
			op := root.Op
			if err := e.push(op.ID, &op.Data, op.DataOptional, root.Value, root.Selection); err != nil {
				return 0, at(op.Name, err)
			}
		}
		data = e.object(base)
	}
	if r.Errors != nil {
		offsets := make([]flatbuffers.UOffsetT, len(r.Errors))
		for i, pe := range r.Errors {
			offsets[i] = e.problem(pe)
		}
		errs = e.b.offsets(offsets)
	}

	return e.refs(data, errs), nil
}

// refs writes a table whose slots are offs, in order; 0 leaves a slot absent.
func (e *encoder) refs(offs ...flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	base := len(e.entries)
	for i, off := range offs {
		e.entries = append(e.entries, entry{id: uint16(i), kind: reflection.KindTable, off: off})
	}
	return e.object(base)
}

func (e *encoder) problem(pe Error) flatbuffers.UOffsetT {
	str := func(s string) flatbuffers.UOffsetT {
		if s == "" {
			return 0
		}
		return e.b.string(s)
	}
	typ, title, detail, instance := str(pe.Type), str(pe.Title), str(pe.Detail), str(pe.Instance)
	var path flatbuffers.UOffsetT
	if pe.Path != nil {
		parts := make([]flatbuffers.UOffsetT, len(pe.Path))
		for i, p := range pe.Path {
			parts[i] = e.b.string(p)
		}
		path = e.b.offsets(parts)
	}

	base := len(e.entries)
	e.entries = append(e.entries,
		entry{id: 0, kind: reflection.KindString, off: typ},
		entry{id: 1, kind: reflection.KindString, off: title},
		entry{id: 2, kind: reflection.KindInt, bits: uint64(pe.Status)},
		entry{id: 3, kind: reflection.KindString, off: detail},
		entry{id: 4, kind: reflection.KindString, off: instance},
		entry{id: 5, kind: reflection.KindVector, off: path},
	)
	return e.object(base)
}
