package flatql

import "github.com/AbsintheLab/flatql/internal/fbs"

// FBS returns the schema as FlatBuffers schema text, for client authors: read it, or
// generate readers with flatc. Serving requests never needs it. It does not freeze the
// engine, so it may be called before, during and after registration.
func (e *Engine) FBS() string {
	// The mutex already guards registration; after the freeze the schema is read-only.
	e.mu.Lock()
	defer e.mu.Unlock()
	return fbs.Write(e.schema)
}
