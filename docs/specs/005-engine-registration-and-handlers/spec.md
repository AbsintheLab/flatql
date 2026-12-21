# 005 — Engine, registration and handlers

Status: Validated
Covers: FR-04 (`File` alias), FR-17, FR-18, FR-18a, FR-19, FR-22 (documentation),
FR-25 (registration), NFR-02, NFR-03

## Goal
The root package `flatql` exposes the engine users write against: `Config`, `New`,
`Default`, `Query`, `Mutation`, `Field`, `File`, `Problem` and `NotFound`. The engine
is itself the handler (`ServeHTTP`, `FastHTTP`): it runs requests through 003 and 004,
maps the envelope to an HTTP status, and in dev mode can answer in JSON.

## Out of scope
- Introspection (FR-09), `FBS()` and `AssertCompatible` (006).
- Benchmarks (NFR-04): a later spec, 007.
- Gin and Fiber examples: one module, so they would add both to `go.mod` (NFR-02).
- Transports other than HTTP.
- Body size limits, CORS, timeouts: the framework's job (FR-19).

## API

```go
type Refs = request.Refs // RefsBoth (zero value), RefsIDs, RefsNames

type Config struct {
    DevMode       bool
    MaxDepth      int // 1..30, default 10
    MaxSelections int // default 500
    MaxBatch      int // default 10
    FieldRefs     Refs
    PlanCacheSize int // default 1024
    HMACKey       []byte
}

func New(c Config) *Engine // panics on an invalid Config
func Default() *Engine
func (e *Engine) Query(name string, useCase any) error
func (e *Engine) Mutation(name string, useCase any) error
func (e *Engine) Field(path string, useCase any) error
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request)
func (e *Engine) FastHTTP(ctx *fasthttp.RequestCtx)

type File = reflection.File

type Problem struct {
    Type     string `json:"type"`
    Title    string `json:"title"`
    Status   int    `json:"status"`
    Detail   string `json:"detail"`
    Instance string `json:"instance"`
}
func (p *Problem) Error() string
func NotFound(detail string) *Problem
```

## HTTP status

| Situation | Status |
|---|---|
| No errors | 200, or the 2xx `HTTPStatus()` shared by every successful root field |
| Errors and data in some operation (partial) | 200 |
| No data; every error has the same status | that status (a malformed request is 400) |
| No data; mixed statuses with a 5xx | 500 |
| No data; mixed 4xx statuses | 400 |
| Method other than POST | 405 |
| Context done | 503, no body |
| Encoding fails as a whole | 500, no body |
| Body over the framework's limit (`http.MaxBytesError`) | 413, no body |
| Body read fails otherwise | 400, no body |

## Acceptance criteria

### Config
- **AC-1** WHEN `New` gets zero values, THE SYSTEM SHALL use depth 10, 500 selections,
  batch 10, cache 1024, `RefsBoth`, dev mode off and no signing; `Default()` SHALL
  equal `New(Config{})`.
- **AC-2** IF a `Config` value is negative, `MaxDepth` is above 30, or `FieldRefs` is not
  a known mode, THEN `New` SHALL panic with a message naming the field.

### Registration
- **AC-3** WHEN `Query`, `Mutation` or `Field` registers a use case, THE SYSTEM SHALL
  return nil on success and the registration error otherwise (FR-25).
- **AC-4** IF `Query`, `Mutation` or `Field` is called after the engine served its first
  request, THEN it SHALL return an error and leave the schema unchanged.

### HTTP
- **AC-5** WHEN a POST arrives, THE SYSTEM SHALL execute its body and answer with
  `Content-Type: application/vnd.flatql+flatbuffers` and the `Batch` envelope
  (FR-18, FR-18a).
- **AC-6** IF the method is not POST, THEN THE SYSTEM SHALL answer 405 with
  `Allow: POST` and execute nothing.
- **AC-7** WHEN no operation has errors, THE SYSTEM SHALL answer 200, or the status that
  every successful root field reports through an output method `HTTPStatus() int`
  when they all report the same 2xx status.
- **AC-8** IF `HTTPStatus()` returns a status outside `200..299`, or is declared only on
  the pointer receiver, THEN THE SYSTEM SHALL ignore it.
- **AC-9** WHEN there are errors and some operation has data, THE SYSTEM SHALL answer
  200.
- **AC-10** WHEN there are errors and no data, THE SYSTEM SHALL answer the errors'
  status when they all share it, 500 when they differ and one is 5xx, and 400 when
  they differ and all are 4xx.
- **AC-11** IF the request context is done, THEN THE SYSTEM SHALL answer 503 with no
  body.
- **AC-12** WHEN encoding isolates a failing root field (004 AC-20), THE SYSTEM SHALL
  compute the status from the isolated responses.
- **AC-21** IF reading the body fails, THEN `ServeHTTP` SHALL answer 413 when the error
  is an `*http.MaxBytesError` and 400 otherwise, with no body, and execute nothing
  (FR-19).
- **AC-13** WHEN `ServeHTTP` runs a use case, THE SYSTEM SHALL pass it `r.Context()`, so
  middleware values reach it (FR-19).

### fasthttp
- **AC-14** WHEN `FastHTTP` handles a request, THE SYSTEM SHALL behave as `ServeHTTP`
  for body, status, headers and method, and SHALL pass the `*fasthttp.RequestCtx` as
  the use case context, so its user values reach it (FR-18).

### Dev JSON
- **AC-15** WHILE dev mode is on, WHEN the `Accept` header contains `application/json`,
  THE SYSTEM SHALL answer `Content-Type: application/json` with the same status (FR-17).
- **AC-16** WHEN the envelope is written as JSON, THE SYSTEM SHALL write
  `{"responses":[{"data":{...},"errors":[...]}]}` with schema names as keys, only
  selected fields, resolver values from the lookup, failed resolver fields omitted,
  `data` and `errors` omitted when absent, and errors with `type`, `title`, `status`,
  `detail`, `instance`, `path`.
- **AC-17** WHILE dev mode is off, THE SYSTEM SHALL ignore `Accept` and answer in
  FlatBuffers.

### Public types
- **AC-18** WHEN a use case input has a `flatql.File` field, THE SYSTEM SHALL register it
  and pass the decoded file to `Perform` (FR-04).
- **AC-19** WHEN a use case fails with `NotFound(detail)`, THE SYSTEM SHALL answer 404
  with a problem of status 404, title `Not Found` and that detail; `Problem.Error()`
  SHALL return the detail, or the title when the detail is empty.

### Robustness
- **AC-20** WHEN requests run concurrently, including the first one that freezes the
  schema, THE SYSTEM SHALL serve them with no data race.

## Documentation
- README: status, quick start, mounting, the status table, dev JSON, and two warnings:
  net/http has no default body limit (`http.MaxBytesReader` example), and an HMAC key
  shipped to a browser can be extracted (FR-22).
- `docs/syntax.md` and `docs/requirements.md` record D-12 to D-14.

## Assumptions
All confirmed by the user on 2026-12-21 (AC-21 included):
- One spec: the root package plus `internal/wire/json.go` for FR-17.
- An invalid `Config` panics in `New`: `New` has no error result, and the mistake is
  static configuration found at startup.
- The first request freezes the engine; later registration returns an error.
- HTTP only, POST only. Request `Content-Type` is not checked.
- The HTTP status follows the table above (D-13). A success status comes from an
  optional output method `HTTPStatus() int`, duck-typed like `Failed()`.
- 404 comes from `Problem`/`NotFound`.
- Dev JSON is selected by `Accept: application/json` in dev mode only.
- `FastHTTP` uses the `*fasthttp.RequestCtx` as context. Fiber v3 accepting
  `e.FastHTTP` is checked by the user with a real project.
- Only `Problem` and `NotFound` are exported, as in syntax.md.
- `Introspection` leaves `Config` until a spec implements FR-09 (D-12).
- No Gin or Fiber examples; tests use `httptest` and `fasthttp` directly.
- Benchmarks get their own spec, 007 (D-14).

## Deviations
