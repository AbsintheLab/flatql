package wire

import (
	"errors"
	"fmt"
	"strconv"
	"sync"

	flatbuffers "github.com/google/flatbuffers/go"
)

// Operation is one operation of a request. Slot ids follow declaration order, here and
// in Variable.
type Operation struct {
	Document  []byte // nested buffer: the plan cache key and the HMAC input
	Variables []Variable
	Signature []byte
}

// Variable is a named value of an operation.
type Variable struct {
	Name  string
	Input []byte // nested buffer: the root field's input table
	Bool  bool   // value for @include and @skip
}

// DecodeRequest reads Request { operations: [Operation] } from untrusted bytes. Every
// request pays for this fixed schema, so it is read without reflection, under the same
// checks as Decode (TestDecodeRequest compares them). use gets the operations; it must
// not keep them or their []byte fields, which point into buf. It is not called on an
// error.
func DecodeRequest(buf []byte, use func([]Operation)) error {
	r := requests.Get().(*requestReader)
	defer func() {
		*r = requestReader{} // the pool must not hold the body
		requests.Put(r)
	}()
	r.buf = buf
	ops, err := r.operations()
	if err != nil {
		return err
	}
	use(ops)
	return nil
}

var requests = sync.Pool{New: func() any { return new(requestReader) }}

func (r *requestReader) operations() ([]Operation, error) {
	pos, err := r.deref(0)
	if err != nil {
		return nil, fmt.Errorf("root: %w", err)
	}
	t, err := r.open(pos, 1)
	if err != nil {
		return nil, err
	}
	return tables(&r.reader, t, 0, "operations", r.op[:], r.operation)
}

// requestReader has room for the common request, one operation with up to two
// variables, so reading it allocates only the names.
type requestReader struct {
	reader
	op   [1]Operation
	vars [2]Variable
	used bool // vars belong to an operation
}

func (r *requestReader) operation(t table, op *Operation) (err error) {
	var room []Variable
	if !r.used {
		room, r.used = r.vars[:], true
	}
	if op.Document, err = r.bytes(t, 0); err != nil {
		return at("document", err)
	}
	if op.Variables, err = tables(&r.reader, t, 1, "variables", room, r.variable); err != nil {
		return err
	}
	if op.Signature, err = r.bytes(t, 2); err != nil {
		return at("signature", err)
	}
	return nil
}

func (r *reader) variable(t table, v *Variable) error {
	pos, ok, err := r.field(t, 0, flatbuffers.SizeUOffsetT)
	if ok {
		var s []byte
		if pos, err = r.deref(pos); err == nil {
			s, err = r.str(pos)
		}
		v.Name = string(s)
	}
	if err != nil {
		return at("name", err)
	}
	if v.Input, err = r.bytes(t, 1); err != nil {
		return at("input", err)
	}
	pos, ok, err = r.field(t, 2, 1)
	if err != nil {
		return at("bool", err)
	}
	v.Bool = ok && r.buf[pos] != 0 // inside: the table was checked
	return nil
}

// open reads the table at pos and rejects slots from known on.
func (r *reader) open(pos, known int) (table, error) {
	if err := r.reserve(1); err != nil {
		return table{}, err
	}
	t, err := r.table(pos)
	if err != nil {
		return table{}, err
	}
	for id := known; 4+2*id+2 <= t.vtSize; id++ {
		if _, ok := r.slot(t, id); ok {
			return table{}, fmt.Errorf("unknown slot %d", id)
		}
	}
	return t, nil
}

// field returns the position of a slot's value of size bytes; false when absent.
func (r *reader) field(t table, id, size int) (int, bool, error) {
	off, ok := r.slot(t, id)
	if ok && off+size > t.size {
		return 0, false, errors.New("field outside its table")
	}
	return t.pos + off, ok, nil
}

// list returns the start and length of a slot's vector; n is 0 when it is absent.
func (r *reader) list(t table, id, size int) (start, n int, ok bool, err error) {
	pos, ok, err := r.field(t, id, flatbuffers.SizeUOffsetT)
	if err != nil || !ok {
		return 0, 0, false, err
	}
	if pos, err = r.deref(pos); err != nil {
		return 0, 0, false, err
	}
	count, err := r.u32(pos)
	if err != nil {
		return 0, 0, false, err
	}
	// Checked before allocating: the declared length must fit in the remaining bytes.
	if err := r.check(uint64(pos+4), uint64(count)*uint64(size)); err != nil {
		return 0, 0, false, fmt.Errorf("vector of %d elements: %w", count, err)
	}
	return pos + 4, int(count), true, nil
}

func (r *reader) bytes(t table, id int) ([]byte, error) {
	start, n, ok, err := r.list(t, id, 1)
	if err != nil || !ok {
		return nil, err
	}
	return r.buf[start : start+n : start+n], nil
}

// tables reads a slot holding a vector of tables with three known slots each, into
// room when they fit.
func tables[T any](r *reader, t table, id int, name string, room []T, decode func(table, *T) error) ([]T, error) {
	start, n, ok, err := r.list(t, id, flatbuffers.SizeUOffsetT)
	if err == nil {
		err = r.fits(n)
	}
	if err != nil {
		return nil, at(name, err)
	}
	if !ok {
		return nil, nil
	}
	out := room
	if n <= len(room) {
		out = room[:n]
	} else {
		out = make([]T, n)
	}
	for i := range out {
		pos, err := r.deref(start + i*flatbuffers.SizeUOffsetT)
		if err == nil {
			var et table
			if et, err = r.open(pos, 3); err == nil {
				err = decode(et, &out[i])
			}
		}
		if err != nil {
			return nil, at(name, at(strconv.Itoa(i), err))
		}
	}
	return out, nil
}
