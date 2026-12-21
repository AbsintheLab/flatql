// Package request turns a binary request body into validated operations ready to run.
// Validated documents are cached by their bytes, so a repeated document costs only its
// signature check and the binding of its variables.
package request

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// Refs chooses how a selection may reference a field (FR-05).
type Refs uint8

const (
	RefsBoth Refs = iota // the zero value accepts both
	RefsIDs
	RefsNames
)

// maxDepth caps Config.MaxDepth: the wire decoder stops at depth 64, and each selection
// level costs a table and a vector, so 30 levels need depth 61.
const maxDepth = 30

// Config holds resolved values; the engine turns zero values into defaults.
type Config struct {
	MaxDepth      int
	MaxSelections int
	MaxBatch      int
	CacheSize     int
	Refs          Refs
	HMACKey       []byte // empty disables signing
}

// The request wire schema. Slot IDs follow declaration order; the types are read with
// wire.Decode, which bounds-checks every offset of the untrusted body.
type wireRequest struct {
	Operations []wireOperation
}

type wireOperation struct {
	Document  []byte // nested buffer: the plan cache key and the HMAC input
	Variables []wireVariable
	Signature []byte
}

type wireVariable struct {
	Name  string
	Input []byte // nested buffer: the root field's input table
	Bool  bool   // value for @include and @skip
}

type wireDocument struct {
	Mutation   bool
	Selections []wireSelection
	Fragments  []wireFragment
}

type wireSelection struct {
	ID         *uint16 // optional scalar, so id 0 is still present
	Name       string
	Fragment   string
	Arguments  string
	Include    string
	Skip       string
	Selections []wireSelection
}

type wireFragment struct {
	Name       string
	Selections []wireSelection
}

// Parser parses requests against one schema. The schema must not change after New:
// cached documents point into its plans.
type Parser struct {
	cfg          Config
	queries      map[string]*reflection.Operation
	mutations    map[string]*reflection.Operation
	queryIDs     []*reflection.Operation
	mutationIDs  []*reflection.Operation
	requestPlan  *reflection.Plan
	documentPlan *reflection.Plan
	cache        *cache
}

func New(s *reflection.Schema, c Config) (*Parser, error) {
	switch {
	case s == nil:
		return nil, errors.New("schema is nil")
	case c.MaxDepth < 1 || c.MaxDepth > maxDepth:
		return nil, fmt.Errorf("MaxDepth must be in 1..%d, got %d", maxDepth, c.MaxDepth)
	case c.MaxSelections < 1:
		return nil, fmt.Errorf("MaxSelections must be at least 1, got %d", c.MaxSelections)
	case c.MaxBatch < 1:
		return nil, fmt.Errorf("MaxBatch must be at least 1, got %d", c.MaxBatch)
	case c.CacheSize < 1:
		return nil, fmt.Errorf("CacheSize must be at least 1, got %d", c.CacheSize)
	case c.Refs > RefsNames:
		return nil, fmt.Errorf("Refs %d is not a valid mode", c.Refs)
	}

	// A private schema, so the request types never collide with user type names.
	rs := reflection.New()
	req, err := rs.Analyze(reflect.TypeFor[wireRequest]())
	if err != nil {
		return nil, err
	}
	doc, err := rs.Analyze(reflect.TypeFor[wireDocument]())
	if err != nil {
		return nil, err
	}
	return &Parser{
		cfg:          c,
		queries:      s.Queries,
		mutations:    s.Mutations,
		queryIDs:     byID(s.Queries),
		mutationIDs:  byID(s.Mutations),
		requestPlan:  req,
		documentPlan: doc,
		cache:        newCache(c.CacheSize),
	}, nil
}

// byID indexes root operations by Operation.ID, which runs 0..len-1 in registration
// order.
func byID(ops map[string]*reflection.Operation) []*reflection.Operation {
	ids := make([]*reflection.Operation, len(ops))
	for _, op := range ops {
		ids[op.ID] = op
	}
	return ids
}
