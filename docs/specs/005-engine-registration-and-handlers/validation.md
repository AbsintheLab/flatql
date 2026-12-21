# 005 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestNewDefaults` | PASS |
| AC-2 | `TestNewInvalid` | PASS |
| AC-3 | `TestRegister` | PASS |
| AC-4 | `TestRegisterAfterServe` | PASS |
| AC-5 | `TestServeHTTP/POST` | PASS |
| AC-6 | `TestServeHTTP/other_methods` | PASS |
| AC-7 | `TestStatus`, `TestHTTPStatus` | PASS |
| AC-8 | `TestStatus/HTTPStatus_captured_from_outputs` | PASS |
| AC-9 | `TestStatus/table`, `TestHTTPStatus/partial` | PASS |
| AC-10 | `TestStatus/table`, `TestHTTPStatus` | PASS |
| AC-11 | `TestServeHTTPCancelled` | PASS |
| AC-12 | `TestStatus/Encode_keeps_isolated_responses`, `TestStatusIsolated` | PASS |
| AC-13 | `TestServeHTTPContext` | PASS |
| AC-14 | `TestFastHTTP` | PASS |
| AC-15 | `TestDevJSON`, `TestNotFound` | PASS |
| AC-16 | `TestJSON` | PASS |
| AC-17 | `TestDevJSON` | PASS |
| AC-18 | `TestFile` | PASS |
| AC-19 | `TestNotFound` | PASS |
| AC-20 | `TestConcurrentFirstRequest` (with `-race`) | PASS |
| AC-21 | `TestServeHTTP/body_over_the_limit`, `TestServeHTTP/body_read_fails` | PASS |

## Code smells
- Blocking: none
- Warnings:
  - `internal/execute/execute.go` (`call`) — the 2xx bounds `200` and `299` are bare
    numbers.
  - `flatql.go` (`New`) — the defaults `10`, `500`, `1024` are bare numbers; the
    `Config` comments document them.
  - `internal/testbody/testbody.go` (`vector`) — the backward loop could use
    `slices.Backward` (gopls hint).

## Gates
- gofmt -l .: PASS (no output)
- go vet ./...: PASS
- staticcheck ./... (v0.8.2): PASS
- go test -race ./...: PASS (6 packages)
- coverage: 97.1% (PASS)
- fuzz: N/A. The only untrusted input is the request body, which goes through
  `request.Parse`, covered by `FuzzParse` (003). The new code reads no bytes itself.
- Tasks: 14/14 ticked
- Dependencies: `go list -deps ./...` shows no Gin or Fiber; direct imports are the
  standard library, `github.com/google/flatbuffers/go` and
  `github.com/valyala/fasthttp` (NFR-02)
- Drift: exported identifiers match the spec API and `docs/syntax.md`; nothing extra is
  exported. No open deviations.

## Findings
- none

## History
- 2026-12-21, first run: FAIL. `http.go:46` dropped the error from `w.Write(out)`
  (unchecked `Write`). Fixed in `sdd-build`: the error is checked and the handler
  returns, since the status is already sent. Second run: PASS.
