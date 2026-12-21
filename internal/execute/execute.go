// Package execute runs parsed operations: root use cases once per operation, nested
// resolvers in batches with request memoization, and every failure turned into an RFC
// 9457 problem inside the response envelope.
package execute

import (
	"context"
	"fmt"
	"reflect"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// Executor runs requests against one parser. It holds no request state, so one
// executor serves concurrent requests.
type Executor struct {
	parser *request.Parser
	dev    bool
}

func New(p *request.Parser, devMode bool) *Executor {
	return &Executor{parser: p, dev: devMode}
}

// Result is a request's responses plus the lookup of its resolved fields, so any
// encoder, FlatBuffers or dev-mode JSON, can write them.
type Result struct {
	Responses []wire.Response
	Lookup    wire.Lookup
	dev       bool
}

// run is the state of one request.
type run struct {
	ctx  context.Context
	dev  bool
	memo map[memoKey]memoEntry
}

// Run parses and executes body. It returns an error only when ctx is done; every
// other failure is a problem inside the responses.
func (x *Executor) Run(ctx context.Context, body []byte) (*Result, error) {
	results, err := x.parser.Parse(body)
	return x.execute(ctx, results, err)
}

func (x *Executor) execute(ctx context.Context, results []request.Result, parseErr error) (*Result, error) {
	r := &run{ctx: ctx, dev: x.dev, memo: map[memoKey]memoEntry{}}
	res := &Result{Lookup: r.lookup, dev: x.dev}
	if parseErr != nil {
		res.Responses = []wire.Response{{Errors: []wire.Error{badRequest(parseErr.Error(), nil)}}}
		return res, nil
	}

	res.Responses = make([]wire.Response, len(results))
	for i, pr := range results {
		if pr.Err != nil {
			res.Responses[i] = wire.Response{Errors: []wire.Error{badRequest(pr.Err.Detail, pr.Err.Path)}}
			continue
		}
		resp, err := r.operation(pr.Operation)
		if err != nil {
			return nil, err
		}
		res.Responses[i] = resp
	}
	return res, nil
}

// operation runs root fields one at a time, each with its nested batches, so a
// mutation completes before the next starts. A failed root field is left out of data;
// the others still run.
func (r *run) operation(op *request.Operation) (wire.Response, error) {
	var resp wire.Response
	for _, f := range op.Fields {
		if err := r.ctx.Err(); err != nil {
			return wire.Response{}, err
		}
		path := []string{f.Op.Name}
		data, prob := r.call(f.Op, f.Input)
		if prob != nil {
			resp.Errors = append(resp.Errors, withPath(*prob, path))
			continue
		}
		if v, ok := deref(data, f.Op.DataOptional); ok {
			errs, err := r.resolve(v, &f.Op.Data, f.Selection, path)
			if err != nil {
				return wire.Response{}, err
			}
			resp.Errors = append(resp.Errors, errs...)
		}
		resp.Data = append(resp.Data, wire.RootValue{Op: f.Op, Value: data, Selection: f.Selection})
	}
	return resp, nil
}

type failer interface{ Failed() error }

// call runs one Perform. A panic is recovered into a 500 problem: fasthttp does not
// recover handler panics, so one bad use case would stop the server. Data is copied
// into an addressable value, so every parent below it has a stable address for the
// memo.
func (r *run) call(op *reflection.Operation, in reflect.Value) (data reflect.Value, prob *wire.Error) {
	defer func() {
		if v := recover(); v != nil {
			p := r.internal(fmt.Sprintf("panic: %v", v))
			data, prob = reflect.Value{}, &p
		}
	}()
	out := op.Perform.Call([]reflect.Value{reflect.ValueOf(r.ctx), in})[0]
	if op.HasFailed {
		if err := out.Interface().(failer).Failed(); !isNil(err) {
			p := r.problem(err)
			return reflect.Value{}, &p
		}
	}
	d := out.FieldByIndex(op.DataIndex)
	data = reflect.New(d.Type()).Elem()
	data.Set(d)
	return data, nil
}

// isNil treats an error holding a nil pointer as no error: a Failure field of a
// pointer error type that was never set is not a failure.
func isNil(err error) bool {
	if err == nil {
		return true
	}
	v := reflect.ValueOf(err)
	return v.Kind() == reflect.Pointer && v.IsNil()
}
