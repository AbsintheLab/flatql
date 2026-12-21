# 004 — Plan

## Files
- `internal/wire/encode.go`: `table` leaves a slot absent when a lookup returns an
  invalid value (AC-21); `encode_test.go` gains `TestEncodeLookupAbsent`.
- `internal/execute/execute.go`: `Executor`, `New`, `Run`, `Result`; the operation and
  root field loop; `call`, which runs one `Perform` with recover.
- `internal/execute/resolve.go`: the batch walk, the memo, `lookup`.
- `internal/execute/problem.go`: error to `wire.Error`, the per-type field cache, the
  400 and 500 helpers.
- `internal/execute/encode.go`: `Result.Encode` and `isolate`, the per-root fallback.
- Tests: `helpers_test.go` (fixture schema, recorder, selection builders, a minimal
  body builder), `execute_test.go`, `resolve_test.go`, `problem_test.go`,
  `encode_test.go`.

No new dependency (NFR-02).

## Design

### API

```go
type Executor struct {
    parser *request.Parser
    dev    bool
}

func New(p *request.Parser, devMode bool) *Executor

// Run returns an error only when ctx is done; every other failure is in Responses.
func (x *Executor) Run(ctx context.Context, body []byte) (*Result, error)

type Result struct {
    Responses []wire.Response
    Lookup    wire.Lookup
    dev       bool
}

func (r *Result) Encode() ([]byte, error)
```

`Run` is `Parse` followed by `x.execute(ctx, results, parseErr)`. Tests drive
`execute` with hand-built `[]request.Result`, so most tests need no request bytes.

### Per-request state

```go
type run struct {
    ctx  context.Context
    dev  bool
    memo map[memoKey]memoEntry
}

type memoKey struct {
    field *reflection.Field
    addr  uintptr // parent address; the Go heap does not move objects
}

type memoEntry struct {
    value reflect.Value // the parent's Data[i]
    prob  *wire.Error   // set when the batch failed
}
```

### Root fields (`execute.go`)
1. A parse error becomes one `Response` with `badRequest(err.Error(), nil)` (AC-2). An
   operation error becomes `badRequest(e.Detail, e.Path)` (AC-3).
2. For each operation in order, and for each `Field` in order (AC-5):
   1. If `ctx.Err() != nil`, return it (AC-18).
   2. `call(op, input)`, then `resolve` on its data.
   3. Success appends a `RootValue`; failure appends an error with path `[name]` and
      continues (AC-6).
3. `call(op, in)`:
   - Recovers a panic into `internal("panic: …")` (AC-16).
   - `out := op.Perform.Call([ctx, in])[0]`.
   - When `op.HasFailed`, it calls `out.Interface().(interface{ Failed() error })`. That
     is a type assertion, not a method lookup by name. `isNil` treats a nil interface,
     or one holding a nil pointer, as success (AC-7).
   - `Data` is copied into `reflect.New(T).Elem()`, so every parent below it is
     addressable and has a stable address (AC-10).

### Batches (`resolve.go`)
- `collect(v, typ, sel, path, next)` walks the value along the selection:
  - Vectors are walked element by element. A nil `[]*T` element is skipped (AC-11).
  - Optional pointers are dereferenced; nil is skipped (AC-11).
  - Struct fields with a table type are walked into.
  - A resolver field (`Index == nil`) adds `pending{parent, children, path}` to
    `next[field]`. Fields keep the order of first appearance (AC-8).
- `resolve` runs rounds: each round runs every field batch collected by the previous
  one, until none is left (AC-9). It checks `ctx` before each batch (AC-18).
- `batch(f, items)`:
  - Builds `[]P` from parents not yet in the memo. A parent's key is its field plus
    `UnsafeAddr`, so a parent reached twice is passed once (AC-10).
  - Calls `f.Resolver` through `call`, then checks `Data.Len()` against the number of
    parents (AC-12).
  - Stores `memoEntry{Data.Index(i)}`, or the problem for every parent of a failed
    batch.
  - Then each item either adds an error at its own path when its entry failed (AC-12),
    or is collected into the next round with its children.
- `lookup(f, parent)` returns the memo value, `reflect.Value{}` for a failed entry
  (absent, AC-21), or an error for a missing or unaddressable parent. That error is a
  bug guard; `Encode`'s fallback reports it.

### Problems (`problem.go`)
- `problem(err)` walks `errors.Unwrap`. For each error it dereferences a non-nil
  pointer, and for a struct it takes `fieldsOf(t)`; the first non-nil result wins
  (AC-13).
- `fieldsOf` caches per `reflect.Type` in a package `sync.Map` (AC-17). It reads
  top-level exported fields whose json tag name, before the comma, is `type`, `title`,
  `detail` or `instance` with string kind, or `status` with an int or uint kind. It
  returns nil without `status`.
- A status outside `100..599` becomes 500 (AC-14).
- `internal(detail)` is `{Status: 500, Title: "Internal Server Error"}`, with `Detail`
  only when `dev` is set (AC-15, AC-16).
- `badRequest(detail, path)` is `{Status: 400, Title: "Bad Request", Detail, Path}`.

### Encode (`encode.go`)
- `Encode` is `wire.Encode(r.Responses, r.Lookup)` (AC-19).
- On error, `isolate` encodes each `RootValue` alone and drops the ones that fail, each
  with `internal(err.Error())` at path `[name]` (AC-20). Then it encodes again. This
  path is rare, so the normal path encodes once.

## Tests
- Fixture:
  - Types `User{ID, Name, Friend *User}` and `Post{Title}`.
  - Root queries `user`, `users`, `nullableUsers` (`[]*User`), `fail`, `boom`,
    `problem`.
  - A mutation `log` that records call order.
  - Resolvers `User.posts`, `User.bad` (`Failed`), `User.short` (length mismatch),
    `User.panics`, `Post.author` (a second level).
  - A recorder counts calls and keeps each batch's inputs.
- AC-21: `TestEncodeLookupAbsent` in `internal/wire`.
- AC-1, AC-4, AC-5: `TestExecuteOrder` (results in order, ctx and input passed, mutation
  log order, nested batches finish before the next root).
- AC-2, AC-3: `TestRunBadRequest` (garbage body through `Run`), `TestExecuteInvalidOperation`.
- AC-6, AC-7: `TestRootFailure` (failed root absent, others run; typed nil pointer is
  success).
- AC-8 to AC-12: `TestBatch`, `TestBatchLevels`, `TestBatchMemo` (shared `Friend`
  pointer passed once), `TestBatchSkipsNil`, `TestBatchFailure` (`Failed`, length and
  panic; one error per parent path; lookup absent).
- AC-13 to AC-17: `TestProblem` (direct, pointer, wrapped, bad status, plain error in
  dev and prod, panic detail, cache entry stored).
- AC-18: `TestCancel` (cancelled before `Run`: no call; cancelled by the first root:
  the second is not called).
- AC-19, AC-20: `TestResultEncode` (bytes read back with `flatbuffers.Table`; a nil
  `[]*User` element isolated into an error while the other root stays).
- AC-22: `TestRunConcurrent` under `-race`.
- End to end: `TestRunEndToEnd` builds one minimal body and checks the `Batch`.
- No new fuzz test: `Run` reads untrusted bytes only through `request.Parse`, which
  `FuzzParse` covers.

## Risks
- `uintptr` memo keys rely on the non-moving Go heap. Every parent is heap-allocated
  (`reflect.New`, slice backing arrays) and is kept alive by the root data during the
  request.
- Zero-size parent types share an address, so they memoize together. They hold no
  data, so their results cannot differ.
- One error per parent can produce large `errors[]` for large failed batches. FR-11
  requires it.
- Root fields with the same resolver under them run as separate batches (AC-5's
  ordering). Merging them across root fields is a later optimization.
