package request

import (
	"slices"
	"strconv"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// document is a validated document: references resolved, fragments expanded, limits
// checked. It is cached and shared between goroutines, so it is never modified.
type document struct {
	mutation bool
	roots    []node
	vars     []string // every variable the document names, checked on each bind
	fields   []Field  // roots merged once, without inputs; nil when directives need each request's variables
}

// node is one field of the expanded selection tree, before directives and merging,
// which depend on the variables of each request.
type node struct {
	op       *reflection.Operation // root fields
	field    *reflection.Field     // other fields
	args     string                // variable holding the input; root fields only
	conds    []cond                // the node's directives and those of enclosing spreads
	children []node                // non-nil for tables and vectors of tables
}

// cond keeps a node when the variable's Bool equals want: true for @include, false
// for @skip.
type cond struct {
	variable string
	want     bool
}

type validator struct {
	p         *Parser
	mutation  bool
	fragments map[string]*wireFragment
	expanding []string // fragments being expanded, to detect cycles
	count     int      // selections visited, fields and spreads
	vars      map[string]bool
	directive bool // some selection has @include or @skip
}

func (p *Parser) validate(w *wireDocument) (*document, *Error) {
	if len(w.Selections) == 0 {
		return nil, errorf(nil, "document has no selections")
	}
	v := &validator{
		p:         p,
		mutation:  w.Mutation,
		fragments: make(map[string]*wireFragment, len(w.Fragments)),
		vars:      map[string]bool{},
	}
	for i := range w.Fragments {
		fr := &w.Fragments[i]
		if _, dup := v.fragments[fr.Name]; dup {
			return nil, errorf(nil, "fragment %q is defined twice", fr.Name)
		}
		v.fragments[fr.Name] = fr
	}

	roots, e := v.selections(w.Selections, nil, nil, 1, nil, nil)
	if e != nil {
		return nil, e
	}
	// Without aliases, two results of one root field cannot be told apart.
	args := map[*reflection.Operation]string{}
	for _, n := range roots {
		if prev, ok := args[n.op]; ok && prev != n.args {
			return nil, errorf([]string{n.op.Name}, "selected twice with different arguments")
		}
		args[n.op] = n.args
	}

	d := &document{mutation: w.Mutation, roots: roots}
	for name := range v.vars {
		d.vars = append(d.vars, name)
	}
	if !v.directive {
		d.fields = (&binder{}).fields(roots)
	}
	slices.Sort(d.vars) // the first missing variable reported is then stable
	return d, nil
}

// selections validates sels under parent (nil at the root) and appends their nodes to
// out. Every selection counts against MaxSelections before it is expanded, so nested
// fragments stop at the limit instead of growing exponentially.
func (v *validator) selections(sels []wireSelection, parent *reflection.Plan, path []string, depth int, conds []cond, out []node) ([]node, *Error) {
	for i := range sels {
		s := &sels[i]
		v.count++
		if v.count > v.p.cfg.MaxSelections {
			return nil, errorf(path, "more than %d selections", v.p.cfg.MaxSelections)
		}
		refs := 0
		for _, set := range [...]bool{s.ID != nil, s.Name != "", s.Fragment != ""} {
			if set {
				refs++
			}
		}
		if refs != 1 {
			return nil, errorf(path, "a selection needs exactly one of id, name and fragment")
		}

		c := v.conds(conds, s)
		var e *Error
		if s.Fragment != "" {
			if s.Arguments != "" {
				return nil, errorf(path, "fragment spread %q takes no arguments", s.Fragment)
			}
			if out, e = v.spread(s.Fragment, parent, path, depth, c, out); e != nil {
				return nil, e
			}
			continue
		}
		n, e := v.field(s, parent, path, depth, c)
		if e != nil {
			return nil, e
		}
		out = append(out, n)
	}
	return out, nil
}

// spread expands a fragment in place, against the type where it is spread.
func (v *validator) spread(name string, parent *reflection.Plan, path []string, depth int, conds []cond, out []node) ([]node, *Error) {
	fr, ok := v.fragments[name]
	if !ok {
		return nil, errorf(path, "unknown fragment %q", name)
	}
	if slices.Contains(v.expanding, name) {
		return nil, errorf(path, "fragment %q spreads itself", name)
	}
	v.expanding = append(v.expanding, name)
	out, e := v.selections(fr.Selections, parent, path, depth, conds, out)
	v.expanding = v.expanding[:len(v.expanding)-1]
	return out, e
}

func (v *validator) field(s *wireSelection, parent *reflection.Plan, path []string, depth int, conds []cond) (node, *Error) {
	if depth > v.p.cfg.MaxDepth {
		return node{}, errorf(path, "selections nest deeper than %d", v.p.cfg.MaxDepth)
	}
	n, typ, name, e := v.resolve(s, parent, path)
	if e != nil {
		return node{}, e
	}
	n.conds = conds
	fpath := append(path[:len(path):len(path)], name)

	if s.Arguments != "" {
		switch {
		case parent != nil:
			return node{}, errorf(fpath, "arguments are allowed on root fields only")
		case n.op.InputPlan == nil:
			return node{}, errorf(fpath, "takes no arguments")
		}
		n.args = s.Arguments
		v.vars[s.Arguments] = true
	}

	plan := tableOf(typ)
	switch {
	case plan == nil && len(s.Selections) > 0:
		return node{}, errorf(fpath, "is a leaf and takes no selections")
	case plan != nil && len(s.Selections) == 0:
		return node{}, errorf(fpath, "needs selections")
	case plan != nil:
		n.children, e = v.selections(s.Selections, plan, fpath, depth+1, nil, []node{})
	}
	return n, e
}

// resolve finds the field a selection references. Errors name the reference only:
// no suggestions, so a probing client learns nothing about the schema.
func (v *validator) resolve(s *wireSelection, parent *reflection.Plan, path []string) (node, *reflection.Type, string, *Error) {
	ref := strconv.Quote(s.Name)
	if s.ID != nil {
		ref = "#" + strconv.Itoa(int(*s.ID))
		if v.p.cfg.Refs == RefsNames {
			return node{}, nil, "", errorf(path, "field ids are not accepted: %s", ref)
		}
	} else if v.p.cfg.Refs == RefsIDs {
		return node{}, nil, "", errorf(path, "field names are not accepted: %s", ref)
	}

	if parent == nil {
		kind, byName, byID := "query", v.p.queries, v.p.queryIDs
		if v.mutation {
			kind, byName, byID = "mutation", v.p.mutations, v.p.mutationIDs
		}
		var op *reflection.Operation
		if s.ID == nil {
			op = byName[s.Name]
		} else if int(*s.ID) < len(byID) {
			op = byID[*s.ID]
		}
		if op == nil {
			return node{}, nil, "", errorf(path, "no %s %s", kind, ref)
		}
		return node{op: op}, &op.Data, op.Name, nil
	}

	// shortcut: linear scan per selection, paid once per cached document; index by ID if benchmarks ask.
	for i := range parent.Fields {
		fl := &parent.Fields[i]
		if s.ID != nil && fl.ID == *s.ID || s.ID == nil && fl.Name == s.Name {
			return node{field: fl}, &fl.Type, fl.Name, nil
		}
	}
	return node{}, nil, "", errorf(path, "no field %s on %s", ref, parent.Name)
}

// conds adds the selection's directives to those inherited from enclosing spreads.
// The three-index slices force a copy, so siblings never share a backing array.
func (v *validator) conds(conds []cond, s *wireSelection) []cond {
	v.directive = v.directive || s.Include != "" || s.Skip != ""
	if s.Include != "" {
		conds = append(conds[:len(conds):len(conds)], cond{s.Include, true})
		v.vars[s.Include] = true
	}
	if s.Skip != "" {
		conds = append(conds[:len(conds):len(conds)], cond{s.Skip, false})
		v.vars[s.Skip] = true
	}
	return conds
}

// tableOf returns the plan a composite type selects from, or nil for a leaf.
func tableOf(t *reflection.Type) *reflection.Plan {
	if t.Kind == reflection.KindVector {
		t = t.Elem
	}
	if t.Kind == reflection.KindTable {
		return t.Table
	}
	return nil
}
