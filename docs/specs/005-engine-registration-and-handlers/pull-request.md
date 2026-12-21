## Summary
Adds the public `flatql` package: `Config`, `New`, `Default`, `Query`, `Mutation`,
`Field`, `File`, `Problem` and `NotFound`, with the engine itself as the handler
(`ServeHTTP` for net/http and Gin, `FastHTTP` for fasthttp and Fiber v3). Requests run
through the parser (003) and the executor (004), and the HTTP status follows the
envelope: 201 from an output's `HTTPStatus()`, 404 from `NotFound`, and the D-13 table
for mixed results. In dev mode, `Accept: application/json` returns the same envelope
as JSON. With this spec flatQL works end to end for the first time.

## Spec
- Spec: `docs/specs/005-engine-registration-and-handlers/spec.md`
- Covers: FR-04 (`File` alias), FR-17, FR-18, FR-18a, FR-19, FR-22, FR-25, NFR-02, NFR-03
- Validation: `docs/specs/005-engine-registration-and-handlers/validation.md`

## Changes
- `flatql.go`: `Refs`, `Config` with defaults and checks (`New` panics on invalid values), `Default`, registration, and the freeze of the schema on the first request.
- `http.go`: `ServeHTTP` and `FastHTTP` on one shared `handle`: 405 + `Allow: POST`, 413/400 when reading the body fails, 503 when the context is done, the content type and dev JSON.
- `problem.go`: `Problem` (RFC 9457 members, `Error()`) and `NotFound`.
- `internal/execute/status.go`: `Result.Status()`, the D-13 status table.
- `internal/execute/execute.go`: `call` captures an output's 2xx `HTTPStatus()` for every successful root field.
- `internal/execute/encode.go`: `Encode` keeps the isolated responses, so the status sees the errors that encoding adds.
- `internal/execute/resolve.go`: follows the new `call` signature.
- `internal/wire/json.go`: `JSON`, the dev-mode envelope as JSON, following the selection like `Encode`.
- `internal/wire/encode.go`: `fieldValue` becomes a package function shared by both writers.
- `internal/testbody/`: request body builder for tests, used by the root package and `execute`.
- `go.mod`, `go.sum`: `github.com/valyala/fasthttp` v1.84.0.
- `README.md`: status, quick start, mounting, status table, dev mode, body limit and HMAC warnings.
- `docs/requirements.md`: D-12 (Introspection leaves `Config` until FR-09), D-13 (HTTP status table), D-14 (benchmarks in spec 007).
- `docs/syntax.md`: `Config` without `Introspection`, `HTTPStatus()`, content type, status table, `http.MaxBytesHandler` mounting.

## Design decisions
- The engine is the handler. HTTP only, POST only: no `Execute` method and no other transport.
- A success status comes from an optional output method `HTTPStatus() int`, duck-typed like `Failed()`. Values outside 2xx, and methods declared only on the pointer receiver, are ignored.
- 404 and other failure statuses come from `Problem`/`NotFound` (or any error with the RFC 9457 json tags).
- The status is computed after encoding, because encoding may isolate a root field into a 500 error.
- The first request freezes the schema (`sync.Once`), because cached plans hold pointers into it. Later registration returns an error.
- An invalid `Config` panics in `New`: it is a static mistake found at startup, and `New` has no error result.
- `FastHTTP` passes the `*fasthttp.RequestCtx` as the context, so user values (Fiber's Locals) reach use cases.
- Body limits stay the framework's job; the README shows `http.MaxBytesHandler`.

## Deviations and fixes
- No spec deviations.
- First validation: FAIL on `http.go:46`, the unchecked result of `w.Write(out)`. Fixed: the error is checked and the handler returns, since the status is already sent. Second validation: PASS.

## Acceptance criteria
21/21 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS (v0.8.2) |
| go test -race | PASS |
| coverage | 97.1% |
| fuzz | N/A: the request body goes through `request.Parse`, covered by `FuzzParse` (003); the new code reads no bytes itself |
| Gin/Fiber dependencies | none |

## How to review
- Start with `http.go` (`handle`), then `internal/execute/status.go`, `flatql.go` and `internal/wire/json.go`.
- Tests: `http_test.go`, `flatql_test.go`, `internal/execute/status_test.go`, `internal/wire/json_test.go`.
- `go test -race ./...`

## Risks and follow-ups
- fasthttp brings indirect dependencies: `klauspost/compress`, `go-brrr`, `bytebufferpool`.
- On fasthttp, the context's `Done()` follows server shutdown, not the client disconnecting.
- Fiber v3 with `app.Post("/wire", e.FastHTTP)` is untested here; it will be checked in a real project.
- `ServeHTTP` reads the whole body with `io.ReadAll`: without `http.MaxBytesHandler` there is no limit (documented in the README).
- `go doc` shows `Refs` as an alias of `request.Refs`.
- Warnings left open: bare 2xx bounds in `call`, bare defaults in `New`, `slices.Backward` hint in `testbody`.
- Next: 006 (`FBS()`, `AssertCompatible`, introspection) and 007 (benchmarks).
