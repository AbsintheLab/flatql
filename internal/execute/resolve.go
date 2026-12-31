package execute

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// memo holds one resolver field's results by parent address. Every parent lives in
// memory the request keeps (operation copies a Data it cannot address), the Go heap does
// not move objects, and the root data keeps parents alive, so the address is a stable
// identity.
//
// The encoder visits parents in the order the batches queued them, so next almost
// always answers a find; index covers every other order.
type memo struct {
	addrs   []uintptr
	results []batchResult
	next    int
	index   map[uintptr]int // built once addresses stop ascending or a find misses next
}

// find returns the position of addr, or -1.
func (m *memo) find(addr uintptr) int {
	if m.next < len(m.addrs) && m.addrs[m.next] == addr {
		m.next++
		return m.next - 1
	}
	if m.index == nil {
		m.index = make(map[uintptr]int, len(m.addrs))
		for i, a := range m.addrs {
			m.index[a] = i
		}
	}
	i, ok := m.index[addr]
	if !ok {
		return -1
	}
	m.next = i + 1
	return i
}

// add queues addr and reports whether it is new. An address above every earlier one
// is new without a search.
func (m *memo) add(addr uintptr) bool {
	if n := len(m.addrs); m.index != nil || n > 0 && addr <= m.addrs[n-1] {
		if m.find(addr) >= 0 {
			return false
		}
		m.index[addr] = n
	}
	m.addrs = append(m.addrs, addr)
	return true
}

// batchResult is the Data of one batch, or the problem it failed with. Data[0] belongs
// to the parent at position from.
type batchResult struct {
	from int
	data reflect.Value
	prob *wire.Error
}

// result returns the value of the parent at position i, or its batch's problem.
func (m *memo) result(i int) (reflect.Value, *wire.Error) {
	b := len(m.results) - 1
	for m.results[b].from > i {
		b--
	}
	r := &m.results[b]
	if r.prob != nil {
		return reflect.Value{}, r.prob
	}
	return r.data.Index(i - r.from), nil
}

// pending is one parent waiting for a resolver field, with the field's selection and
// the parent's path for errors.
type pending struct {
	parent reflect.Value
	sel    *wire.Selection
	at     path
}

// path is a position in the response. Nodes point to their parents, so siblings share
// a prefix; the strings are built only for an error.
type path struct {
	parent *path
	name   string // empty for a list index
	index  int
}

func (p *path) strings() []string {
	if p == nil {
		return nil
	}
	name := p.name
	if name == "" {
		name = strconv.Itoa(p.index)
	}
	return append(p.parent.strings(), name)
}

// batches groups pending parents by resolver field, fields in order of first
// appearance and parents in tree order.
type batches struct {
	order []*reflection.Field
	items map[*reflection.Field][]pending
	hint  int // length of the list being walked, the likely parent count
}

func (b *batches) add(f *reflection.Field, p pending) {
	if b.items == nil {
		b.items = map[*reflection.Field][]pending{}
	}
	if _, ok := b.items[f]; !ok {
		b.order = append(b.order, f)
		b.items[f] = make([]pending, 0, max(b.hint, 1))
	}
	b.items[f] = append(b.items[f], p)
}

// resolve resolves every resolver field selected under v, in rounds: a round runs one
// batch per field, and their results feed the next round.
func (r *run) resolve(v reflect.Value, typ *reflection.Type, sel []wire.Selection, at path) ([]wire.Error, error) {
	var next batches
	collect(v, typ, sel, at, &next)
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
// The caller checks that sel resolves something. Nil optionals and nil []*T elements have no fields to resolve, so they are skipped.
func collect(v reflect.Value, typ *reflection.Type, sel []wire.Selection, at path, next *batches) {
	switch typ.Kind {
	case reflection.KindVector:
		if typ.Elem.Kind != reflection.KindTable {
			return
		}
		next.hint = v.Len()
		list := at // a copy, so at itself stays off the heap
		for i := range v.Len() {
			if ev, ok := deref(v.Index(i), typ.Nullable); ok {
				collect(ev, typ.Elem, sel, path{parent: &list, index: i}, next)
			}
		}
	case reflection.KindTable:
		for i := range sel {
			s := &sel[i]
			f := s.Field
			if f.Index == nil {
				next.add(f, pending{parent: v, sel: s, at: at})
				continue
			}
			if !composite(&f.Type) || !resolves(s.Children) {
				continue
			}
			if fv, ok := deref(v.FieldByIndex(f.Index), f.Optional); ok {
				parent := at
				collect(fv, &f.Type, s.Children, path{parent: &parent, name: f.Name}, next)
			}
		}
	}
}

// resolves reports whether a resolver field is selected anywhere under sel.
func resolves(sel []wire.Selection) bool {
	return slices.ContainsFunc(sel, func(s wire.Selection) bool {
		return s.Field.Index == nil || resolves(s.Children)
	})
}

// batch calls the resolver once with every parent not resolved yet, stores Data[i] per
// parent, reports an error at every parent's path when the batch fails, and queues
// the resolver fields selected under the results.
func (r *run) batch(f *reflection.Field, items []pending, next *batches) []wire.Error {
	op := f.Resolver
	m := r.memo[f]
	if m == nil {
		m = &memo{addrs: make([]uintptr, 0, len(items))}
		if r.memo == nil {
			r.memo = map[*reflection.Field]*memo{}
		}
		r.memo[f] = m
	}
	done := len(m.addrs)
	parents := reflect.MakeSlice(op.Input, len(items), len(items))
	for i := range items {
		if m.add(items[i].parent.UnsafeAddr()) {
			parents.Index(len(m.addrs) - done - 1).Set(items[i].parent)
		}
	}

	if n := len(m.addrs) - done; n > 0 {
		data, _, prob := r.call(op, parents.Slice3(0, n, n))
		if prob == nil && data.Len() != n {
			p := r.internal(fmt.Sprintf("%s returned %d results for %d parents", op.Name, data.Len(), n))
			prob = &p
		}
		m.results = append(m.results, batchResult{from: done, data: data, prob: prob})
	}

	m.next = 0
	var errs []wire.Error
	for i := range items {
		it := &items[i]
		value, prob := m.result(m.find(it.parent.UnsafeAddr()))
		if prob != nil {
			errs = append(errs, withPath(*prob, append(it.at.strings(), f.Name)))
			continue
		}
		if !resolves(it.sel.Children) {
			continue
		}
		if v, ok := deref(value, f.Optional); ok {
			collect(v, &f.Type, it.sel.Children, path{parent: &it.at, name: f.Name}, next)
		}
	}
	m.next = 0
	return errs
}

// lookup gives the encoder a resolver field's value for one parent. A failed batch
// returns an invalid value, so the field is left absent; its error is already in the
// response. The errors guard against a parent that was never resolved, a bug.
func (r *run) lookup(f *reflection.Field, parent reflect.Value) (reflect.Value, error) {
	if !parent.CanAddr() {
		return reflect.Value{}, fmt.Errorf("%s: parent is not addressable", f.Name)
	}
	m, i := r.memo[f], -1
	if m != nil {
		i = m.find(parent.UnsafeAddr())
	}
	if i < 0 {
		return reflect.Value{}, fmt.Errorf("%s was not resolved for this parent", f.Name)
	}
	value, _ := m.result(i) // invalid when the batch failed
	return value, nil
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
