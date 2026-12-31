package request

import (
	"reflect"
	"slices"

	"github.com/AbsintheLab/flatql/internal/wire"
)

type binder struct {
	vars  []wireVariable
	index map[string]*wireVariable // set above maxScan variables
}

// maxScan bounds the variables searched linearly; a larger count is indexed, so a
// request cannot make the search quadratic.
const maxScan = 8

// find returns the named variable, or nil.
func (b *binder) find(name string) *wireVariable {
	if b.index != nil {
		return b.index[name]
	}
	for i := range b.vars {
		if b.vars[i].Name == name {
			return &b.vars[i]
		}
	}
	return nil
}

// bind applies one request's variables to a cached document: it decodes root inputs,
// drops selections by @include and @skip, and merges duplicate fields.
func (d *document) bind(vars []wireVariable, out *bound) *Error {
	var b binder
	if len(vars) > maxScan {
		b.index = make(map[string]*wireVariable, len(vars))
	}
	for i := range vars {
		if b.find(vars[i].Name) != nil {
			return errorf(nil, "variable %q is defined twice", vars[i].Name)
		}
		b.vars = vars[:i+1]
		if b.index != nil {
			b.index[vars[i].Name] = &vars[i]
		}
	}
	// Checked up front, so a missing variable is reported even under a dropped selection.
	for _, name := range d.vars {
		if b.find(name) == nil {
			return errorf(nil, "variable %q is not defined", name)
		}
	}

	fields := append(out.field[:0], d.fields...)
	if d.fields == nil {
		fields = b.fields(d.roots)
	}
	for i := range fields {
		in, e := b.input(&fields[i])
		if e != nil {
			return e
		}
		fields[i].Input = in
	}
	out.op = Operation{Mutation: d.mutation, Fields: fields}
	return nil
}

// fields merges the kept roots by operation, without decoding their inputs.
func (b *binder) fields(roots []node) []Field {
	var out []Field
	for i := range roots {
		n := &roots[i]
		if !b.keep(n.conds) {
			continue
		}
		j := slices.IndexFunc(out, func(fl Field) bool { return fl.Op == n.op })
		if j < 0 {
			out = append(out, Field{Op: n.op, args: n.args})
			j = len(out) - 1
		}
		if n.children != nil {
			out[j].Selection = b.merge(out[j].Selection, n.children)
		}
	}
	return out
}

// input decodes the root field's variable, or returns the zero input without one.
// Duplicate root fields share their arguments (validate checks it), so one decode serves.
func (b *binder) input(f *Field) (reflect.Value, *Error) {
	if f.args == "" {
		return reflect.Zero(f.Op.Input), nil
	}
	v, err := wire.Decode(b.find(f.args).Input, f.Op.InputPlan)
	if err != nil {
		return reflect.Value{}, errorf([]string{f.Op.Name}, "arguments: %v", err)
	}
	return v, nil
}

// merge appends the kept nodes to dst, merging a field selected twice into its first
// occurrence. A composite field keeps a non-nil selection even when every child is
// dropped.
// shortcut: linear search among siblings, bounded by MaxSelections; key by field if benchmarks ask.
func (b *binder) merge(dst []wire.Selection, nodes []node) []wire.Selection {
	if dst == nil {
		dst = make([]wire.Selection, 0, len(nodes))
	}
	for i := range nodes {
		n := &nodes[i]
		if !b.keep(n.conds) {
			continue
		}
		j := slices.IndexFunc(dst, func(s wire.Selection) bool { return s.Field == n.field })
		if j < 0 {
			dst = append(dst, wire.Selection{Field: n.field})
			j = len(dst) - 1
		}
		if n.children != nil {
			dst[j].Children = b.merge(dst[j].Children, n.children)
		}
	}
	return dst
}

func (b *binder) keep(conds []cond) bool {
	for _, c := range conds {
		if b.find(c.variable).Bool != c.want {
			return false
		}
	}
	return true
}
