package execute

import (
	"slices"

	"github.com/AbsintheLab/flatql/internal/wire"
)

// Encode writes the responses as a FlatBuffers Batch. Encoding fails as a whole when
// one value cannot be written (a nil []*T element, a failing MarshalText), so on
// failure each root field is tried alone and the failing ones become 500 problems.
// Failures are rare, so the normal path encodes once. The isolated responses replace
// Responses, so Status reflects the errors that encoding added. send gets the bytes
// once, already with that Status, and must not keep them.
func (r *Result) Encode(send func([]byte)) error {
	if err := wire.EncodeTo(r.Responses, r.Lookup, send); err == nil {
		return nil
	}
	r.Responses = r.isolate()
	return wire.EncodeTo(r.Responses, r.Lookup, send)
}

// isolate returns a copy of the responses without the root fields that fail to encode,
// each replaced by an error at its path. Result.Responses is left unchanged.
func (r *Result) isolate() []wire.Response {
	errs := &run{dev: r.dev}
	out := slices.Clone(r.Responses)
	for i, resp := range r.Responses {
		var kept []wire.RootValue
		var failed []wire.Error
		for _, rv := range resp.Data {
			if _, err := wire.Encode([]wire.Response{{Data: []wire.RootValue{rv}}}, r.Lookup); err != nil {
				failed = append(failed, withPath(errs.internal(err.Error()), []string{rv.Op.Name}))
				continue
			}
			kept = append(kept, rv)
		}
		if failed != nil {
			out[i] = wire.Response{Data: kept, Errors: append(slices.Clone(resp.Errors), failed...)}
		}
	}
	return out
}
