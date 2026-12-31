package wire

import "strings"

// pathError is an error at a dotted path. The path is built while the error returns
// through its callers, so values that encode or decode without error pay nothing.
type pathError struct {
	path []string // innermost segment first
	err  error
}

// at puts segment in front of err's path.
func at(segment string, err error) error {
	if pe, ok := err.(*pathError); ok {
		pe.path = append(pe.path, segment)
		return pe
	}
	return &pathError{path: []string{segment}, err: err}
}

func (e *pathError) Error() string {
	var b strings.Builder
	for i := len(e.path) - 1; i >= 0; i-- {
		b.WriteString(e.path[i])
		if i > 0 {
			b.WriteByte('.')
		}
	}
	return b.String() + ": " + e.err.Error()
}

func (e *pathError) Unwrap() error { return e.err }
