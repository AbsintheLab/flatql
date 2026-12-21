package execute

import "net/http"

// Status is the HTTP status of the whole request (D-13). Without errors it is the
// success status every root field shares, else 200. Partial results are 200: data
// arrived, and the client reads the errors. Without data it is the status every error
// shares; mixed statuses are 500 when one is a server error, else 400.
func (r *Result) Status() int {
	var errs []int
	hasData := false
	for _, resp := range r.Responses {
		hasData = hasData || len(resp.Data) > 0
		for _, e := range resp.Errors {
			errs = append(errs, int(e.Status))
		}
	}
	switch {
	case len(errs) == 0:
		return shared(r.statuses, http.StatusOK)
	case hasData:
		return http.StatusOK
	}
	if s := shared(errs, 0); s != 0 {
		return s
	}
	for _, s := range errs {
		if s >= http.StatusInternalServerError {
			return http.StatusInternalServerError
		}
	}
	return http.StatusBadRequest
}

// shared returns the status all of statuses hold, or fallback when they differ or
// there are none.
func shared(statuses []int, fallback int) int {
	if len(statuses) == 0 {
		return fallback
	}
	for _, s := range statuses[1:] {
		if s != statuses[0] {
			return fallback
		}
	}
	return statuses[0]
}
