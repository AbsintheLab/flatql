package execute

import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// memoKey identifies one resolver field of one parent value. Every parent lives in
// memory the request allocated (call copies Data into it), the Go heap does not move
// objects, and the root data keeps parents alive, so the address is a stable identity.
type memoKey struct {
	field *reflection.Field
	addr  uintptr
}

// memoEntry is a parent's Data[i], or the problem of the batch that failed for it.
type memoEntry struct {
	value reflect.Value
	prob  *wire.Error
}

// pending is one parent waiting for a resolver field, with the selection under that
// field and its path for errors.
type pending struct {
	parent   reflect.Value
	children []wire.Selection
	path     []string
}

// batches groups pending parents by resolver field, fields in order of first
// appearance and parents in tree order.
type batches struct {
	order []*reflection.Field
	items map[*reflection.Field][]pending
}

func (b *batches) add(f *reflection.Field, p pending) {
	if b.items == nil {
		b.items = map[*reflection.Field][]pending{}
	}
	if _, ok := b.items[f]; !ok {
		b.order = append(b.order, f)
	}
	b.items[f] = append(b.items[f], p)
}

// resolve resolves every resolver field selected under v, in rounds: a round runs one
// batch per field, and their results feed the next round.
func (r *run) resolve(v reflect.Value, typ *reflection.Type, sel []wire.Selection, path []string) ([]wire.Error, error) {
	var next batches
	collect(v, typ, sel, path, &next)
	var errs []wire.Error
	for len(next.order) > 0 {
		cur := next
		next = batches{}
		for _, f := range cur.order {
			if err := r.ctx.Err(); err != nil {
				return nil, err
			}
			errs = append(errs, r.batch(f, cur.items[f], &next)...)
		}
	}
	return errs, nil
}

// collect walks v along sel and queues every selected resolver field with its parent.
// Nil optionals and nil []*T elements have no fields to resolve, so they are skipped.
func collect(v reflect.Value, typ *reflection.Type, sel []wire.Selection, path []string, next *batches) {
	switch typ.Kind {
	case reflection.KindVector:
		if typ.Elem.Kind != reflection.KindTable {
			return
		}
		for i := range v.Len() {
			if ev, ok := deref(v.Index(i), typ.Nullable); ok {
				collect(ev, typ.Elem, sel, appendPath(path, strconv.Itoa(i)), next)
			}
		}
	case reflection.KindTable:
		for _, s := range sel {
			f := s.Field
			if f.Index == nil {
				next.add(f, pending{parent: v, children: s.Children, path: appendPath(path, f.Name)})
				continue
			}
			if !composite(&f.Type) {
				continue
			}
			if fv, ok := deref(v.FieldByIndex(f.Index), f.Optional); ok {
				collect(fv, &f.Type, s.Children, appendPath(path, f.Name), next)
			}
		}
	}
}

// batch calls the resolver once with every parent not resolved yet, stores Data[i] per
// parent, reports an error at every parent's path when the batch fails, and queues
// the resolver fields selected under the results.
func (r *run) batch(f *reflection.Field, items []pending, next *batches) []wire.Error {
	op := f.Resolver
	parents := reflect.MakeSlice(op.Input, 0, len(items))
	var keys []memoKey
	queued := map[memoKey]bool{}
	for _, it := range items {
		k := memoKey{f, it.parent.UnsafeAddr()}
		if _, done := r.memo[k]; done || queued[k] {
			continue
		}
		queued[k] = true
		keys = append(keys, k)
		parents = reflect.Append(parents, it.parent)
	}

	if len(keys) > 0 {
		data, _, prob := r.call(op, parents)
		if prob == nil && data.Len() != len(keys) {
			p := r.internal(fmt.Sprintf("%s returned %d results for %d parents", op.Name, data.Len(), len(keys)))
			prob = &p
		}
		for i, k := range keys {
			if prob != nil {
				r.memo[k] = memoEntry{prob: prob}
			} else {
				r.memo[k] = memoEntry{value: data.Index(i)}
			}
		}
	}

	var errs []wire.Error
	for _, it := range items {
		e := r.memo[memoKey{f, it.parent.UnsafeAddr()}]
		if e.prob != nil {
			errs = append(errs, withPath(*e.prob, it.path))
			continue
		}
		if v, ok := deref(e.value, f.Optional); ok {
			collect(v, &f.Type, it.children, it.path, next)
		}
	}
	return errs
}

// lookup gives the encoder a resolver field's value for one parent. A failed batch
// returns an invalid value, so the field is left absent; its error is already in the
// response. The errors guard against a parent that was never resolved, a bug.
func (r *run) lookup(f *reflection.Field, parent reflect.Value) (reflect.Value, error) {
	if !parent.CanAddr() {
		return reflect.Value{}, fmt.Errorf("%s: parent is not addressable", f.Name)
	}
	e, ok := r.memo[memoKey{f, parent.UnsafeAddr()}]
	if !ok {
		return reflect.Value{}, fmt.Errorf("%s was not resolved for this parent", f.Name)
	}
	if e.prob != nil {
		return reflect.Value{}, nil
	}
	return e.value, nil
}

// deref follows an optional pointer; ok is false for nil, which has nothing to walk.
func deref(v reflect.Value, optional bool) (reflect.Value, bool) {
	if !optional {
		return v, true
	}
	if v.IsNil() {
		return reflect.Value{}, false
	}
	return v.Elem(), true
}

// composite reports whether a type has fields to walk: a table or a vector of tables.
func composite(t *reflection.Type) bool {
	return t.Kind == reflection.KindTable || t.Kind == reflection.KindVector && t.Elem.Kind == reflection.KindTable
}

// appendPath copies, so sibling paths never share a backing array.
func appendPath(path []string, name string) []string {
	return append(path[:len(path):len(path)], name)
}
