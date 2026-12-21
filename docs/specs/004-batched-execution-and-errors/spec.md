# 004 — Batched execution and errors

Status: Validated
Covers: FR-06 (execution order), FR-08 (responses), FR-11, FR-12, FR-14, FR-15, FR-16,
FR-25 (result and error), NFR-03, NFR-08

## Goal
`internal/execute` takes a request body to response envelopes. It parses with 003,
runs each root use case, resolves nested fields in batches with request memoization,
and turns `Failed()` errors and panics into RFC 9457 problems. It returns the
responses and the lookup of resolved values, so the engine can encode them as
FlatBuffers, through `Result.Encode`, or as dev-mode JSON.

## Out of scope
- `Engine`, `Config` defaults, HTTP status codes, the JSON fallback encoder (005).
- `flatql.Problem` and `flatql.NotFound`: root package types (005). They carry json
  tags, so AC-14 covers them with no special case.
- Memoizing root queries: they run once per operation (syntax.md §5).
- Parallel execution (D-10).

## API

```go
func New(p *request.Parser, devMode bool) *Executor
func (x *Executor) Run(ctx context.Context, body []byte) (*Result, error) // error: ctx only

type Result struct {
    Responses []wire.Response
    Lookup    wire.Lookup // memoized resolver values, for any encoder
}

func (r *Result) Encode() ([]byte, error) // FlatBuffers Batch
```

## Acceptance criteria

### Operations
- **AC-1** WHEN a body with N operations is run, THE SYSTEM SHALL return N responses in
  request order (FR-08).
- **AC-2** IF the body fails to parse at request level, THEN THE SYSTEM SHALL return one
  response with no data and one error: status 400, title `Bad Request`, the parse
  message as detail (FR-16).
- **AC-3** IF an operation fails validation, THEN its response SHALL have no data and
  one error with status 400, title `Bad Request`, and 003's detail and path; the other
  operations SHALL still run.

### Root fields
- **AC-4** WHEN a root field runs, THE SYSTEM SHALL call its `Perform` once with the
  request context and the decoded input, and SHALL put `O.Data` in the response at
  that root field with its selection (FR-14, FR-25).
- **AC-5** WHEN an operation has several root fields, THE SYSTEM SHALL run them one at a
  time in document order, each with its nested resolvers finished before the next root
  field starts; operations run in request order (FR-06, D-10).
- **AC-6** IF a root field fails, THEN THE SYSTEM SHALL leave it out of `data`, add one
  error with path `[root field]`, and still run the other root fields, mutations
  included (FR-15).
- **AC-7** WHEN `Failed()` returns nil, or an error holding a nil pointer, THE SYSTEM
  SHALL treat the call as a success.

### Batched resolvers
- **AC-8** WHEN a resolver field is selected, THE SYSTEM SHALL call its `Perform` once
  per batch with every parent reached so far, in tree order, and SHALL give `Data[i]`
  to parent `i` (FR-11).
- **AC-9** WHEN resolver results select further resolver fields, THE SYSTEM SHALL
  resolve them in a later batch.
- **AC-10** WHEN the same parent value (same memory) is reached more than once in a
  request, THE SYSTEM SHALL pass it to the resolver once and reuse the result (FR-12).
- **AC-11** WHEN a parent is a nil optional or a nil `[]*T` element, THE SYSTEM SHALL
  leave it out of the batch.
- **AC-12** IF `len(Data)` differs from the number of parents, or the resolver's
  `Failed()` returns an error, or it panics, THEN THE SYSTEM SHALL add one error per
  parent, with path `parent path + field` (for example `users.1.posts`), and leave the
  field absent for those parents (FR-11).

### Problems
- **AC-13** WHEN an error, or one in its `errors.Unwrap` chain, is a struct or pointer to
  struct with an integer field tagged `json:"status"`, THE SYSTEM SHALL read `type`,
  `title`, `status`, `detail` and `instance` from its json-tagged fields and show them
  as they are (FR-16).
- **AC-14** IF that status is outside `100..599`, THEN THE SYSTEM SHALL use 500.
- **AC-15** IF no error in the chain is a problem, THEN THE SYSTEM SHALL report status
  500, title `Internal Server Error`, and the error message as detail only in dev
  mode (FR-16).
- **AC-16** WHEN a `Perform` panics, THE SYSTEM SHALL recover and report status 500,
  title `Internal Server Error`, and `panic: <value>` as detail only in dev mode.
- **AC-17** WHEN an error type was analyzed before, THE SYSTEM SHALL reuse that analysis
  (NFR-03).

### Cancellation
- **AC-18** IF the context is cancelled, THEN THE SYSTEM SHALL call no further `Perform`
  and `Run` SHALL return the context's error (FR-14).

### Encoding
- **AC-19** WHEN `Result.Encode` runs, THE SYSTEM SHALL return the `Batch` of the
  responses, with resolver field values taken from the memoized results.
- **AC-20** IF encoding a root field fails (a nil `[]*T` element, `MarshalText`), THEN
  `Encode` SHALL leave that root field out of `data` and add a 500 error with path
  `[root field]`, detail only in dev mode; the other root fields and operations SHALL
  still be encoded.
- **AC-21** WHEN a `wire.Lookup` returns an invalid `reflect.Value`, `wire.Encode` SHALL
  leave that field absent (change to 002).

### Robustness
- **AC-22** WHEN requests run concurrently on one executor, THE SYSTEM SHALL return
  correct results with no data race.

## Assumptions
All confirmed by the user on 2026-12-21:
- `Run` returns the responses plus the lookup; the engine encodes them, as FlatBuffers
  or as dev-mode JSON (FR-17). Errors travel inside the envelope, never as separate
  JSON outside dev mode.
- A request-level parse error becomes one response with one 400 error.
- Memoization covers field resolvers, keyed by parent identity within the request;
  root queries are not memoized.
- Root fields finish with their nested batches before the next starts; a failed
  mutation does not stop the following ones.
- A failed resolver batch reports one error per parent, with the parent's path.
- Problems are found by duck typing on json tags through the `errors.Unwrap` chain;
  an error holding a nil pointer is a success; status outside `100..599` is 500.
- Other errors become 500 with their message only in dev mode; user problems show as
  built.
- Panics in `Perform` are recovered, because fasthttp does not recover them.
- On cancellation, `Run` returns the context error and no responses.
- Validation errors from 003 are 400 and always show their detail: they describe the
  client's own input.
- Error types are analyzed once, on first use: they are not known at registration.
- An encoding failure re-encodes root field by root field to isolate it; it is rare,
  so the normal path encodes once.

## Deviations
