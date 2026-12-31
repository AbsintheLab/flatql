// Package execute runs parsed operations: root use cases once per operation, nested
// resolvers in batches with request memoization, and every failure turned into an RFC
// 9457 problem inside the response envelope.
package execute

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"sync"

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
	Lookup    wire.Lookup // nil when the request selected no resolver field
	dev       bool
	statuses  []int // success status of every successful root field

	// Kept here so the common request, one operation with one root field, costs one
	// allocation.
	run      run
	response [1]wire.Response
	scratch  request.Scratch
}

var resultPool = sync.Pool{New: func() any { return new(Result) }}

// Release returns r to a pool once its responses are written. It is optional: a result
// that is not released is garbage collected.
func (r *Result) Release() {
	*r = Result{} // the pool must not hold the request's values
	resultPool.Put(r)
}

// run is the state of one request.
type run struct {
	ctx      context.Context
	dev      bool
	memo     map[*reflection.Field]*memo
	statuses []int

	status   [1]int            // first backing array of statuses
	data     [1]wire.RootValue // first backing array of one response's Data
	dataUsed bool
}

// Run parses and executes body. It returns an error only when ctx is done; every
// other failure is a problem inside the responses.
func (x *Executor) Run(ctx context.Context, body []byte) (*Result, error) {
	res := resultPool.Get().(*Result)
	results, err := x.parser.ParseInto(&res.scratch, body)
	return x.executeInto(res, ctx, results, err)
}

func (x *Executor) executeInto(res *Result, ctx context.Context, results []request.Result, parseErr error) (*Result, error) {
	res.dev = x.dev
	res.run.ctx, res.run.dev = ctx, x.dev
	r := &res.run
	r.statuses = r.status[:0]
	if parseErr != nil {
		res.Responses = []wire.Response{{Errors: []wire.Error{badRequest(parseErr.Error(), nil)}}}
		return res, nil
	}

	res.Responses = res.response[:]
	if len(results) != 1 {
		res.Responses = make([]wire.Response, len(results))
	}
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
	res.statuses = r.statuses
	if r.memo != nil {
		res.Lookup = r.lookup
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
		data, status, prob := r.call(f.Op, f.Input)
		if prob != nil {
			resp.Errors = append(resp.Errors, withPath(*prob, []string{f.Op.Name}))
			continue
		}
		r.statuses = append(r.statuses, status)
		if v, ok := deref(data, f.Op.DataOptional); ok && resolves(f.Selection) {
			if !v.CanAddr() {
				// Copied, so every parent below has a stable address for the memo.
				data = reflect.New(v.Type()).Elem()
				data.Set(v)
				v = data
			}
			errs, err := r.resolve(v, &f.Op.Data, f.Selection, path{name: f.Op.Name})
			if err != nil {
				return wire.Response{}, err
			}
			resp.Errors = append(resp.Errors, errs...)
		}
		if resp.Data == nil && !r.dataUsed {
			resp.Data, r.dataUsed = r.data[:0], true
		}
		resp.Data = append(resp.Data, wire.RootValue{Op: f.Op, Value: data, Selection: f.Selection})
	}
	return resp, nil
}

type (
	failer     interface{ Failed() error }
	httpStatus interface{ HTTPStatus() int }
)

// call runs one Perform. A panic is recovered into a 500 problem: fasthttp does not
// recover handler panics, so one bad use case would stop the server. status is the
// output's 2xx HTTPStatus(), or 200; the value's method set excludes pointer-receiver
// methods, so those are ignored.
func (r *run) call(op *reflection.Operation, in reflect.Value) (data reflect.Value, status int, prob *wire.Error) {
	defer func() {
		if v := recover(); v != nil {
			p := r.internal(fmt.Sprintf("panic: %v", v))
			data, status, prob = reflect.Value{}, 0, &p
		}
	}()
	if op.Direct != nil {
		d, err := op.Direct(r.ctx, in)
		if !isNil(err) {
			p := r.problem(err)
			return reflect.Value{}, 0, &p
		}
		return d, http.StatusOK, nil
	}
	res := op.Call(reflect.ValueOf(&r.ctx).Elem(), in)
	var d reflect.Value
	status = http.StatusOK
	if op.Func {
		// The function form returns (T, error) and has no HTTPStatus (D-17).
		if err, _ := res[1].Interface().(error); !isNil(err) {
			p := r.problem(err)
			return reflect.Value{}, 0, &p
		}
		d = res[0]
	} else {
		if op.HasFailed {
			if err := res[0].Interface().(failer).Failed(); !isNil(err) {
				p := r.problem(err)
				return reflect.Value{}, 0, &p
			}
		}
		if op.HasStatus {
			if v := res[0].Interface().(httpStatus).HTTPStatus(); v >= 200 && v <= 299 {
				status = v
			}
		}
		d = res[0].FieldByIndex(op.DataIndex)
	}
	return d, status, nil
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
