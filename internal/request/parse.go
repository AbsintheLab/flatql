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
	// Nothing keeps the operations' bytes after Parse: documents and inputs are decoded
	// with copies.
	ops, err := wire.DecodeRequest(body)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	switch {
	case len(ops) == 0:
		return nil, errors.New("request has no operations")
	case len(ops) > p.cfg.MaxBatch:
		return nil, fmt.Errorf("request has %d operations, the limit is %d", len(ops), p.cfg.MaxBatch)
	}

	results := make([]Result, len(ops))
	for i := range ops {
		op, e := p.operation(&ops[i])
		results[i] = Result{Operation: op, Err: e}
	}
	return results, nil
}

func (p *Parser) operation(w *wireOperation) (*Operation, *Error) {
	// Checked before the cache lookup: a cached document does not vouch for a copy.
	if len(p.cfg.HMACKey) > 0 {
		m := hmac.New(sha256.New, p.cfg.HMACKey)
		m.Write(w.Document)
		if !hmac.Equal(w.Signature, m.Sum(nil)) {
			return nil, errorf(nil, "invalid signature")
		}
	}
	d, e := p.document(w.Document)
	if e != nil {
		return nil, e
	}
	return d.bind(w.Variables)
}

// document returns the validated document for b, from the cache when possible. The
// key is sha256, so a crafted collision cannot swap another client's cached plan.
func (p *Parser) document(b []byte) (*document, *Error) {
	key := sha256.Sum256(b)
	if d := p.cache.get(key); d != nil {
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
	p.cache.put(key, d)
	return d, nil
}
