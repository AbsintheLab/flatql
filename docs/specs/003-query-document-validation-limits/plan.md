# 003 — Plan

## Files
- `internal/request/config.go`: `Refs`, `Config`, `Parser`, `New`; the request wire
  types and their plans, the root operation index.
- `internal/request/parse.go`: `Parse`, `Operation`, `Field`, `Result`, `Error`; the
  per-operation flow (signature, cache, validate, bind).
- `internal/request/validate.go`: document to validated tree: references, shape,
  fragments, limits, root argument conflicts.
- `internal/request/bind.go`: per request: variables, input decoding, directives,
  merging into `[]wire.Selection`.
- `internal/request/cache.go`: bounded LRU keyed by `sha256(document)`.
- Tests: `helpers_test.go` (buffer builders), `config_test.go`, `parse_test.go`,
  `validate_test.go`, `bind_test.go`, `cache_test.go`, `fuzz_test.go`.

No new dependency: `crypto/hmac`, `crypto/sha256`, `container/list` and `sync` are
standard library (NFR-02).

## Design

### Public surface (internal to the module)

```go
type Refs uint8

const (
    RefsBoth Refs = iota // the zero value accepts both
    RefsIDs
    RefsNames
)

// Config holds resolved values; 005 turns zero values into defaults.
type Config struct {
    MaxDepth      int // 1..30
    MaxSelections int
    MaxBatch      int
    CacheSize     int
    Refs          Refs
    HMACKey       []byte // nil disables signing
}

func New(s *reflection.Schema, c Config) (*Parser, error)
func (p *Parser) Parse(body []byte) ([]Result, error) // error: request-level only

type Result struct {
    Operation *Operation // nil when Err is set
    Err       *Error
}

type Operation struct {
    Mutation bool
    Fields   []Field // root fields, document order, merged
}

type Field struct {
    Op        *reflection.Operation
    Input     reflect.Value // decoded variable, or reflect.Zero(Op.Input)
    Selection []wire.Selection
}

// Error is an operation error. Detail never suggests names.
type Error struct {
    Path   []string
    Detail string
}
```

`Field` maps one to one onto `wire.RootValue` once 004 has run `Op.Perform(ctx, Input)`.

### Request wire types
Plain Go structs, analyzed once in `New` with a private `reflection.New()` schema, so
their names never collide with user types. Slot IDs follow declaration order and
match the spec's wire schema.

```go
type wireRequest   struct{ Operations []wireOperation }
type wireOperation struct{ Document []byte; Variables []wireVariable; Signature []byte }
type wireVariable  struct{ Name string; Input []byte; Bool bool }
type wireDocument  struct{ Mutation bool; Selections []wireSelection; Fragments []wireFragment }
type wireSelection struct {
    ID                                    *uint16 // optional scalar: id 0 stays present
    Name, Fragment, Arguments, Include, Skip string
    Selections                            []wireSelection
}
type wireFragment  struct{ Name string; Selections []wireSelection }
```

`wire.Decode` reads both the body and each document. It supplies bounds checks,
depth 64, the 100,000-object budget, UTF-8 checks and unknown-slot errors (AC-2,
AC-5, AC-33). The decoded value is addressable, so
`v.Addr().Interface().(*wireRequest)` avoids a copy.

### New
- Checks `Config` (AC-25).
- Analyzes `wireRequest` and `wireDocument` (AC-34).
- Indexes `s.Queries` and `s.Mutations` into slices by `Operation.ID` for ID lookup.
  The name maps are used as they are. The schema is frozen from here on.

### Parse flow
1. Decode the body as `wireRequest`; on error return it as a request-level error.
   No operations, or more than `MaxBatch` → request-level error (AC-2, AC-3).
2. For each operation, independently (AC-4):
   1. Signature: when `HMACKey` is set, `hmac.Equal(sig, HMAC-SHA256(key, doc))` must
      hold, before the cache lookup (AC-30, AC-31).
   2. Cache: `key := sha256.Sum256(doc)`. A hit returns the validated `*document`
      (AC-26). A miss decodes `wireDocument`, validates it and stores it only on
      success (AC-28).
   3. Bind the variables into an `*Operation` (below).

### Validated document (cached, immutable, shared between goroutines)

```go
type document struct {
    mutation bool
    roots    []node
}

type node struct {
    op       *reflection.Operation // root nodes
    field    *reflection.Field     // other nodes: &plan.Fields[i]
    name     string                // for error paths
    args     string                // variable name; root nodes only
    conds    []cond                // from the node and every enclosing spread
    children []node
}

type cond struct {
    variable string
    want     bool // include: true, skip: false
}
```

### Validation (`validate.go`)
- Root selections resolve against `Queries` or `Mutations` by `mutation` (AC-6).
  Lower levels resolve against the parent field's table plan. A vector of tables uses
  its element's plan.
- Each selection must set exactly one of `id`, `name`, `fragment` (AC-8). The `Refs`
  mode decides which reference kind is accepted (AC-9).
- References are looked up by linear scan of `plan.Fields`. shortcut: O(fields) per
  selection, paid once per cached document; index by ID if benchmarks ask.
- Unknown reference → `Error{Path, Detail: "no field <ref> on <Type>"}`, with `#N` for
  IDs (AC-10).
- Shape: a composite type is `KindTable`, or `KindVector` with a table element.
  Composite fields need children and leaves must have none (AC-11).
- `arguments` is allowed on root field nodes only, and only when `Op.InputPlan != nil`
  (AC-14). It is never allowed on a spread.
- Fragments:
  - All names are collected first; a duplicate name is an error (AC-19).
  - A spread expands inline, against the current parent type (AC-18).
  - The spread's own `include`/`skip` are appended to `conds` of every node it yields.
  - A stack of the fragment names being expanded detects cycles (AC-19).
  - Fragments that are never spread are never visited (AC-20).
- Limits:
  - Depth is the parent's depth + 1, with the root at 1; spreads add no depth (AC-23).
  - One counter per operation counts every visited selection, fields and spreads.
    Counting spreads stops a chain of nested empty fragments, whose fields alone
    never grow the count.
  - The expansion aborts as soon as the counter passes `MaxSelections` (AC-24).
- After expansion, duplicate root nodes for the same `op` with different `args` are
  an error (AC-12a).

### Bind (`bind.go`), per request
- Variables go into a `map[string]*wireVariable`; a duplicate name is an error
  (AC-15). Unreferenced variables are never read (AC-17).
- A node is kept when each `cond` holds: the variable exists (else AC-15) and its
  `Bool == want` (AC-21).
- Merge (AC-12): siblings are keyed by `*reflection.Field` (by `*Operation` at the
  root), in first-occurrence order, and their kept children are merged recursively.
- A field whose children were all dropped stays with an empty selection (AC-22).
- Root input: `wire.Decode(v.Input, op.InputPlan)` when `args != ""`, else
  `reflect.Zero(op.Input)` (AC-13). A decode error becomes an `Error` with the root
  field's path (AC-16).
- shortcut: selections are rebuilt per request even without directives; cache the
  merged tree per document if benchmarks ask.

### Cache (`cache.go`)
- `map[[32]byte]*list.Element` plus a `container/list` under one `sync.Mutex`.
- `get` moves the entry to the front.
- `put` keeps an existing entry, which happens when two goroutines validate the same
  document, and evicts from the back when over size (AC-27, AC-29).

## Tests
- Buffers are built in `helpers_test.go` with `flatbuffers.Builder` directly, as an
  oracle independent of `wire`. A test fixture schema registers queries, a mutation, a
  nested table, a vector of tables, a resolver field and leaf kinds.
- AC-1 to AC-5, AC-32: `TestParseRequest` (table-driven).
- AC-6: `TestOperationType`.
- AC-7 to AC-10: `TestReferences`.
- AC-11: `TestSelectionShape`.
- AC-12, AC-12a: `TestMerge`.
- AC-13 to AC-17: `TestArguments`, `TestVariables`.
- AC-18 to AC-20: `TestFragments`.
- AC-21, AC-22: `TestDirectives`.
- AC-23, AC-24: `TestLimits`. Its fragment-bomb case has 30 fragments, each spreading
  the next twice; it must fail fast.
- AC-25, AC-34: `TestNew`. It checks the limits and that the request plans built in
  `New` are the ones `Parse` uses.
- AC-26 to AC-28: `TestCache`. An internal test checks the same `*document` pointer on
  a hit, eviction order, and that an invalid document is not stored.
- AC-29: `TestParseConcurrent` under `-race`.
- AC-30, AC-31: `TestSignature`. It also covers a cached document sent again without a
  signature, which must be rejected.
- AC-33: `FuzzParse`, seeded with valid bodies, run 30 s in validation.

## Risks
- Parse errors from `wire.Decode` name Go types (`wireSelection: slot 9 ...`). That is
  acceptable: they describe the request schema, not the user's.
- `&plan.Fields[i]` pointers go stale if `AddField` appends after `New`. The frozen
  schema assumption covers it; 005 must enforce it.
- Wire depth 64 is spent by tables and vectors: `MaxDepth` 30 needs wire depth 61.
  `TestLimits` covers a 30-level document.
- HMAC and sha256 run on every request: linear in document size, small next to
  decoding.
