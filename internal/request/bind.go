package request

import (
	"reflect"
	"slices"

	"github.com/AbsintheLab/flatql/internal/wire"
)

type binder struct {
	vars map[string]*wireVariable
}

// bind applies one request's variables to a cached document: it decodes root inputs,
// drops selections by @include and @skip, and merges duplicate fields.
// shortcut: selections are rebuilt per request even without directives; cache the merged tree per document if benchmarks ask.
func (d *document) bind(vars []wireVariable) (*Operation, *Error) {
	b := binder{vars: make(map[string]*wireVariable, len(vars))}
	for i := range vars {
		if _, dup := b.vars[vars[i].Name]; dup {
			return nil, errorf(nil, "variable %q is defined twice", vars[i].Name)
		}
		b.vars[vars[i].Name] = &vars[i]
	}
	// Checked up front, so a missing variable is reported even under a dropped selection.
	for _, name := range d.vars {
		if _, ok := b.vars[name]; !ok {
			return nil, errorf(nil, "variable %q is not defined", name)
		}
	}

	op := &Operation{Mutation: d.mutation}
	for i := range d.roots {
		n := &d.roots[i]
		if !b.keep(n.conds) {
			continue
		}
		j := slices.IndexFunc(op.Fields, func(fl Field) bool { return fl.Op == n.op })
		if j < 0 {
			in, e := b.input(n)
			if e != nil {
				return nil, e
			}
			op.Fields = append(op.Fields, Field{Op: n.op, Input: in})
			j = len(op.Fields) - 1
		}
		if n.children != nil {
			op.Fields[j].Selection = b.merge(op.Fields[j].Selection, n.children)
		}
	}
	return op, nil
}

// input decodes the root field's variable, or returns the zero input without one.
// Duplicate root fields share their arguments (validate checks it), so one decode serves.
func (b *binder) input(n *node) (reflect.Value, *Error) {
	if n.args == "" {
		return reflect.Zero(n.op.Input), nil
	}
	v, err := wire.Decode(b.vars[n.args].Input, n.op.InputPlan)
	if err != nil {
		return reflect.Value{}, errorf([]string{n.op.Name}, "arguments: %v", err)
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
		if b.vars[c.variable].Bool != c.want {
			return false
		}
	}
	return true
}
