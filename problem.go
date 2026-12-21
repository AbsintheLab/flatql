package flatql

import "net/http"

// Problem is an RFC 9457 problem. Return it from a use case's Failed() and clients get
// its members in the response errors, with Status as the HTTP status when it is the
// only failure. Any error type with these json tags works the same way.
type Problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance"`
}

func (p *Problem) Error() string {
	if p.Detail != "" {
		return p.Detail
	}
	return p.Title
}

// NotFound is a 404 problem.
func NotFound(detail string) *Problem {
	return &Problem{Title: "Not Found", Status: http.StatusNotFound, Detail: detail}
}
