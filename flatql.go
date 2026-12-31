// Package flatql serves GraphQL-style APIs over FlatBuffers. Clients select the fields
// they need, and requests and responses travel as binary FlatBuffers. Operations are
// the application's existing use cases: any value with
// Perform(ctx context.Context, input I) O.
//
// The binary format adds friction against scraping and automated probing. It is not a
// security boundary: authorization belongs in the use cases.
package flatql

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/AbsintheLab/flatql/internal/execute"
	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/request"
)

// Refs chooses how a selection may reference a field: by slot ID, by name, or both.
type Refs = request.Refs

const (
	RefsBoth  = request.RefsBoth // the default
	RefsIDs   = request.RefsIDs
	RefsNames = request.RefsNames
)

// File is an uploaded file carried inside the request buffer. Use it as an input field.
type File = reflection.File

// Config tunes an engine. Zero values mean the defaults, so New(Config{}) equals
// Default().
type Config struct {
	// DevMode answers in JSON when Accept asks for it, and shows internal error
	// messages. Keep it off in production.
	DevMode bool

	MaxDepth      int // selection depth, 1..30; default 10
	MaxSelections int // selections per operation; default 500
	MaxBatch      int // operations per request; default 10
	FieldRefs     Refs
	PlanCacheSize int // validated documents kept; default 1024

	// HMACKey, when set, requires every operation to carry HMAC-SHA256(key, document).
	// A key shipped to a browser can be extracted: signing there only adds friction.
	HMACKey []byte
}

const maxDepth = 30 // the wire decoder's depth limit allows 30 selection levels

// Engine registers use cases and serves them. It is an http.Handler, and FastHTTP
// serves fasthttp and Fiber. Register every operation before the first request.
type Engine struct {
	cfg    Config
	mu     sync.Mutex // guards schema and exec
	schema *reflection.Schema
	once   sync.Once
	exec   *execute.Executor // set by the first request; registration is closed after
	err    error             // the parser could not be built: every request is a 500
}

// New returns an engine. An invalid value panics: it is a static mistake, found when
// the application starts.
func New(c Config) *Engine {
	for name, v := range map[string]int{
		"MaxDepth": c.MaxDepth, "MaxSelections": c.MaxSelections,
		"MaxBatch": c.MaxBatch, "PlanCacheSize": c.PlanCacheSize,
	} {
		if v < 0 {
			panic(fmt.Sprintf("flatql: Config.%s must not be negative, got %d", name, v))
		}
	}
	if c.MaxDepth > maxDepth {
		panic(fmt.Sprintf("flatql: Config.MaxDepth must be at most %d, got %d", maxDepth, c.MaxDepth))
	}
	if c.FieldRefs > RefsNames {
		panic(fmt.Sprintf("flatql: Config.FieldRefs %d is not RefsBoth, RefsIDs or RefsNames", c.FieldRefs))
	}

	c.MaxDepth = orDefault(c.MaxDepth, 10)
	c.MaxSelections = orDefault(c.MaxSelections, 500)
	c.MaxBatch = orDefault(c.MaxBatch, 10)
	c.PlanCacheSize = orDefault(c.PlanCacheSize, 1024)
	return &Engine{cfg: c, schema: reflection.New()}
}

// Default returns an engine with safe defaults.
func Default() *Engine {
	return New(Config{})
}

func orDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// Query registers a use case as a query root field.
func (e *Engine) Query(name string, useCase any) error {
	return e.register(func() error { return e.schema.AddQuery(name, useCase) })
}

// Mutation registers a use case as a mutation root field. Mutations of one operation
// run one after another, in request order.
func (e *Engine) Mutation(name string, useCase any) error {
	return e.register(func() error { return e.schema.AddMutation(name, useCase) })
}

// Field registers a batched resolver for "Type.field": its Perform receives every
// parent of a request at once and returns one result per parent, in order.
func (e *Engine) Field(path string, useCase any) error {
	return e.register(func() error { return e.schema.AddField(path, useCase) })
}

// Func wraps a function for Query, Mutation or Field. Registering Func(fn) is the same as
// registering fn, except that requests call it directly instead of through reflection.
func Func[I, T any](fn func(ctx context.Context, input I) (T, error)) any {
	return reflection.NewTypedFunc(fn)
}

// errServing: validated documents are cached with pointers into the schema, so the
// schema cannot change once requests are served.
var errServing = errors.New("flatql: engine is already serving; register before the first request")

func (e *Engine) register(add func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.exec != nil || e.err != nil {
		return errServing
	}
	return add()
}

// executor freezes the schema on the first request and builds the request path.
func (e *Engine) executor() (*execute.Executor, error) {
	e.once.Do(func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		p, err := request.New(e.schema, request.Config{
			MaxDepth:      e.cfg.MaxDepth,
			MaxSelections: e.cfg.MaxSelections,
			MaxBatch:      e.cfg.MaxBatch,
			CacheSize:     e.cfg.PlanCacheSize,
			Refs:          e.cfg.FieldRefs,
			HMACKey:       e.cfg.HMACKey,
		})
		if err != nil {
			e.err = err
			return
		}
		e.exec = execute.New(p, e.cfg.DevMode)
	})
	return e.exec, e.err
}
