package request

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// Result is one operation of a request: exactly one of Operation and Err is set.
type Result struct {
	Operation *Operation
	Err       *Error
}

// Operation is a validated operation with its variables bound.
type Operation struct {
	Mutation bool
	Fields   []Field // root fields, in document order, duplicates merged
}

// Field is one root field: run Op.Perform with Input, encode Data with Selection.
type Field struct {
	Op        *reflection.Operation
	Input     reflect.Value
	Selection []wire.Selection // shared by requests of a cached document: read-only
	args      string           // variable holding the input
}

// Error is an operation error. Details never suggest names, so they do not reveal
// the schema to a client probing it.
type Error struct {
	Path   []string
	Detail string
}

func (e *Error) Error() string {
	if len(e.Path) == 0 {
		return e.Detail
	}
	return strings.Join(e.Path, ".") + ": " + e.Detail
}

func errorf(path []string, format string, a ...any) *Error {
	return &Error{Path: slices.Clone(path), Detail: fmt.Sprintf(format, a...)}
}

// Parse reads a request body. A malformed body or a batch over the limit fails the
// whole request; any other problem fails only its own operation.
func (p *Parser) Parse(body []byte) ([]Result, error) {
	return p.ParseInto(new(Scratch), body)
}

// Scratch is room for the usual request of one operation. The results may point into
// it, so it must be zeroed before its next use, once they are no longer needed.
type Scratch struct {
	results [1]Result
	bound   [1]bound
}

// ParseInto is Parse with its memory given by the caller.
func (p *Parser) ParseInto(s *Scratch, body []byte) (results []Result, err error) {
	// Nothing keeps the operations after Parse: documents and inputs are decoded with
	// copies.
	decodeErr := wire.DecodeRequest(body, func(ops []wireOperation) { results, err = p.operations(s, ops) })
	if decodeErr != nil {
		return nil, fmt.Errorf("request: %w", decodeErr)
	}
	return results, err
}

func (p *Parser) operations(s *Scratch, ops []wireOperation) ([]Result, error) {
	switch {
	case len(ops) == 0:
		return nil, errors.New("request has no operations")
	case len(ops) > p.cfg.MaxBatch:
		return nil, fmt.Errorf("request has %d operations, the limit is %d", len(ops), p.cfg.MaxBatch)
	}

	results, bounds := s.results[:], s.bound[:]
	if len(ops) != 1 {
		results, bounds = make([]Result, len(ops)), make([]bound, len(ops))
	}
	for i := range ops {
		if e := p.operation(&ops[i], &bounds[i]); e != nil {
			results[i].Err = e
		} else {
			results[i].Operation = &bounds[i].op
		}
	}
	return results, nil
}

// bound is an operation with room for its usual single root field.
type bound struct {
	op    Operation
	field [1]Field
}

func (p *Parser) operation(w *wireOperation, out *bound) *Error {
	// Checked before the cache lookup: a cached document does not vouch for a copy.
	if len(p.cfg.HMACKey) > 0 {
		m := hmac.New(sha256.New, p.cfg.HMACKey)
		m.Write(w.Document)
		if !hmac.Equal(w.Signature, m.Sum(nil)) {
			return errorf(nil, "invalid signature")
		}
	}
	d, e := p.document(w.Document)
	if e != nil {
		return e
	}
	return d.bind(w.Variables, out)
}

// document returns the validated document for b, from the cache when possible.
func (p *Parser) document(b []byte) (*document, *Error) {
	if d := p.cache.get(b); d != nil {
		return d, nil
	}
	v, err := wire.Decode(b, p.documentPlan)
	if err != nil {
		return nil, errorf(nil, "document: %v", err)
	}
	d, e := p.validate(v.Addr().Interface().(*wireDocument))
	if e != nil {
		return nil, e
	}
	p.cache.put(b, d)
	return d, nil
}
