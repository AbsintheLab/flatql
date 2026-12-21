# 005 — Tasks

Test first, then code, for every task.

- [x] T1 — `go.mod`: add `github.com/valyala/fasthttp` — check: `go mod tidy`, build
- [x] T2 — `internal/testbody`: request body builder; switch `execute`'s `body()` to
  it — test: `TestRequest` (a built body parses with `request.Parser`), execute tests
  still pass
- [x] T3 — `internal/execute`: `HTTPStatus()` captured per successful root,
  `Result.Status()`, `Encode` keeps isolated responses (AC-7, AC-8, AC-9, AC-10, AC-12)
  — test: `TestStatus`
- [x] T4 — `internal/wire`: shared `fieldValue`, `JSON` (AC-16) — test: `TestJSON`
- [x] T5 — `flatql.go`: `Refs`, `Config`, `New` with checks and defaults, `Default`
  (AC-1, AC-2) — tests: `TestNewDefaults`, `TestNewInvalid`
- [x] T6 — Registration and the freeze on the first request (AC-3, AC-4) — tests:
  `TestRegister`, `TestRegisterAfterServe`
- [x] T7 — `problem.go` and the `File` alias (AC-18, AC-19) — tests: `TestFile`,
  `TestNotFound`
- [x] T8 — `http.go`: `handle`, `ServeHTTP` (AC-5, AC-6, AC-11, AC-13, AC-21) — tests:
  `TestServeHTTP`, `TestServeHTTPCancelled`, `TestServeHTTPContext`
- [x] T9 — Status end to end (AC-7, AC-8, AC-9, AC-10, AC-12) — tests:
  `TestHTTPStatus`, `TestStatusIsolated`
- [x] T10 — Dev JSON in the handler (AC-15, AC-17) — test: `TestDevJSON`
- [x] T11 — `FastHTTP` (AC-14) — test: `TestFastHTTP`
- [x] T12 — Concurrency with the first request (AC-20) — test:
  `TestConcurrentFirstRequest`
- [x] T13 — README: status, quick start, mounting, status table, dev JSON, body limit
  and HMAC warnings (FR-22)
- [x] T14 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%, `go list -deps ./...` without Gin or
  Fiber
