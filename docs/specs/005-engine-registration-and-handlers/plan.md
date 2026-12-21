# 005 — Plan

## Files
- `go.mod`, `go.sum`: require `github.com/valyala/fasthttp` (latest), allowed by
  NFR-02.
- `flatql.go`: package doc, `Refs` and its constants, `Config`, `New`, `Default`,
  `Engine`, `Query`, `Mutation`, `Field`, the freeze on the first request, and
  `File`.
- `http.go`: `ServeHTTP`, `FastHTTP` and the shared `handle`.
- `problem.go`: `Problem`, `NotFound`.
- `internal/execute/status.go`: `Result.Status()`, the D-13 table.
- `internal/execute/execute.go`: `call` also returns the root's `HTTPStatus()`.
- `internal/execute/encode.go`: `Encode` keeps the isolated responses in `Responses`,
  so `Status()` sees them (AC-12).
- `internal/wire/json.go`: `JSON(responses, lookup)` for FR-17.
- `internal/wire/encode.go`: `fieldValue` becomes a package function shared by the
  FlatBuffers and JSON walkers.
- `internal/testbody/testbody.go`: a request body builder for tests, which replaces
  `execute`'s `body()` helper so no third copy exists. It is imported only by tests.
- Tests: `flatql_test.go`, `http_test.go`, `internal/execute/status_test.go`,
  `internal/wire/json_test.go`.
- `README.md`: status, quick start, mounting, the status table, dev JSON, and the body
  limit and HMAC warnings (FR-22).

## Design

### Engine

```go
type Refs = request.Refs

const (
    RefsBoth  = request.RefsBoth
    RefsIDs   = request.RefsIDs
    RefsNames = request.RefsNames
)

type Engine struct {
    cfg    Config
    mu     sync.Mutex // guards schema and exec
    schema *reflection.Schema
    once   sync.Once
    exec   *execute.Executor // set on the first request; registration is closed after
    err    error             // request.New failure: impossible after New's checks, still a 500
}
```

- `New`:
  - Panics with `flatql: Config.<Field> ...` on a negative value, `MaxDepth > 30` or an
    unknown `FieldRefs` (AC-2).
  - Replaces zero values with the defaults (AC-1).
  - `Default()` is `New(Config{})`.
- `Query`, `Mutation` and `Field` lock `mu`.
  - When `exec` is set they return `flatql: engine is already serving; register before
    the first request` (AC-4).
  - Otherwise they return the `reflection` error unchanged (AC-3).
- `executor()`: `once.Do` locks `mu`, builds `request.New(schema, cfg)` and
  `execute.New`, and sets `exec`. From then on registration is closed (AC-4, AC-20).

### HTTP (`http.go`)

```go
const (
    contentFlatQL = "application/vnd.flatql+flatbuffers"
    contentJSON   = "application/json"
)

// handle runs one request for both servers: status, content type and body.
func (e *Engine) handle(ctx context.Context, body []byte, accept string) (int, string, []byte)
```

- `handle`:
  - An `executor()` error gives 500.
  - `Run` returning an error (context done) gives 503 with no body (AC-11).
  - In dev mode, when `Accept` contains `application/json`, it calls
    `wire.JSON(res.Responses, res.Lookup)` (AC-15, AC-17).
  - Otherwise it calls `res.Encode()` (AC-5).
  - Either encoding failing gives 500 with no body.
  - The status is `res.Status()`, computed after encoding, because encoding may isolate
    root fields (AC-12).
- `ServeHTTP`:
  - A method other than POST gets 405 with `Allow: POST` (AC-6).
  - `io.ReadAll(r.Body)` fails with 413 for an `*http.MaxBytesError` and 400 otherwise
    (AC-21).
  - Otherwise it calls `handle(r.Context(), …)` (AC-13).
- `FastHTTP`: the same checks with `ctx.IsPost()`, `ctx.PostBody()` and
  `Accept` from the request header. It passes `ctx` itself as the `context.Context`
  (AC-14).

### Status (`internal/execute/status.go`)

- `call` returns the output's `HTTPStatus()` when the output value implements
  `interface{ HTTPStatus() int }` and the result is in `200..299`; otherwise 200
  (AC-7, AC-8). The method set of a value excludes pointer-receiver methods, so those
  are ignored with no extra code.
- `Result` keeps `statuses []int`, one per successful root field.

```go
func (r *Result) Status() int {
    // no errors: the shared success status, else 200
    // errors with data: 200
    // errors without data: shared status, else 500 with a 5xx, else 400
}
```

A malformed request is one response with one 400 error and no data, so it falls into
the "shared status" row with no special case.

### Dev JSON (`internal/wire/json.go`)

```go
func JSON(responses []Response, lookup Lookup) ([]byte, error)
```

- It builds a tree of `map[string]any` and `[]any`, then calls `json.Marshal`. Map
  keys come out sorted, which is enough for a dev format.
- Tables follow the selection, with values from the shared `fieldValue`. An invalid
  lookup value and a nil optional are omitted (AC-16).
- Vectors become arrays, and a nil `[]*T` element becomes `null`.
- Leaves go through `v.Interface()`. `encoding/json` already writes `MarshalText` types
  as strings and `[]byte` as base64.
- Errors use a struct with tags `type`, `title`, `status`, `detail`, `instance` and
  `path`; the string members and `path` are `omitempty`.
- Responses use `data` and `errors`, both `omitempty`.

### Problem

```go
func (p *Problem) Error() string // Detail, or Title when Detail is empty
func NotFound(detail string) *Problem { return &Problem{Title: "Not Found", Status: http.StatusNotFound, Detail: detail} }
```

004's duck typing reads it through its json tags; it needs no special case (AC-19).

### Test bodies (`internal/testbody`)

```go
type Selection struct {
    Name, Arguments, Include, Skip string
    Selections []Selection
}
type Variable struct {
    Name  string
    Input []byte
    Bool  bool
}
type Operation struct {
    Mutation   bool
    Selections []Selection
    Variables  []Variable
}
func Request(ops ...Operation) []byte
```

It builds buffers with `flatbuffers.Builder`, independent of the library's encoders.

## Tests
- AC-1: `TestNewDefaults` (internal test).
- AC-2: `TestNewInvalid`, which recovers the panic and checks the field name.
- AC-3, AC-4: `TestRegister`, `TestRegisterAfterServe`.
- AC-5, AC-6, AC-21: `TestServeHTTP` (`httptest`; method, headers, body, read errors via
  `http.MaxBytesReader` and a failing reader).
- AC-7 to AC-10: `TestStatus` (execute: table-driven over `Result`) and `TestHTTPStatus`
  (end to end: 200, 201 from `HTTPStatus()`, 404 from `NotFound`, partial 200, mixed
  500 and 400, ignored out-of-range and pointer-receiver statuses).
- AC-11: `TestServeHTTPCancelled`.
- AC-12: `TestStatusIsolated`, where a nil `[]*T` element is the only root, so the
  answer is 500.
- AC-13: `TestServeHTTPContext`, with a middleware value read in the use case.
- AC-14: `TestFastHTTP`, with a `fasthttp.RequestCtx` built in memory and a user value
  read in the use case.
- AC-15 to AC-17: `TestDevJSON` (root) and `TestJSON` (wire: selection, resolver values,
  absent fields, errors, nulls).
- AC-18: `TestFile`. AC-19: `TestNotFound`.
- AC-20: `TestConcurrentFirstRequest` under `-race`, with registration racing the first
  requests.
- No new fuzz test: untrusted bytes still enter only through `request.Parse`
  (`FuzzParse`).

## Risks
- `Refs` is an alias of an internal type: `go doc` shows `request.Refs`. Users only use
  the constants.
- `*fasthttp.RequestCtx` as a context: `Done()` follows server shutdown, not the client
  disconnecting.
- Fiber v3 accepting `e.FastHTTP` as a handler is not tested here; the user checks it
  with a real project (step 7).
- `io.ReadAll` without a framework limit can use as much memory as the client sends.
  The README warns about it and shows `http.MaxBytesHandler`; this is FR-19's choice.
