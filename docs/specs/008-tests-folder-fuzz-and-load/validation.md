# 008 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestLayout` (walks the module; a stray `FuzzStray` in `internal/wire` made it fail during the build) | PASS |
| AC-2 | `FuzzParse` + `TestParseSeeds` (seeds: variables, `@include`/`@skip`, fragment spread and definition, root and field references by ID, mutation, two operations, empty body) | PASS |
| AC-3 | `FuzzDecode` + `TestDecodeSeeds` (`Input`, `Node`, `Holder`; valid seeds, empty buffer, bad vtable offset) | PASS |
| AC-4 | `FuzzServeHTTP` (content type, `Batch` with at least one response) | PASS |
| AC-5 | 30 s per target, no failure | PASS |
| AC-6 | `TestRequest/fragments_and_ID_references` | PASS |
| AC-7 | coverage 97.3% | PASS |
| AC-8 | `go test ./...` lists `tests/loadtest` as `[no test files]`; `go vet -tags load ./...` passes | PASS |
| AC-9 | `TestLoad` (2 servers × 2 scenarios, `-duration`, `-clients`, logs requests, req/s, p50/p95/p99, errors) | PASS |
| AC-10 | `TestLoad` / `post`; a mutation with an unknown field failed with `status 400` | PASS |
| AC-11 | `docs/benchmarks.md`, Load section | PASS |
| AC-12 | D-16 in `docs/requirements.md`, README Testing section, both skills | PASS |

## Code smells
- Blocking: none
- Warnings:
  - The content type `application/vnd.flatql+flatbuffers` is a literal again in
    `tests/loadtest/load_test.go:30` and `tests/fuzz/handler_test.go:32`, besides
    `bench_test.go:23`.
  - `tests/fuzz/parse_test.go` (`nested` and the schema fixture) mirrors
    `internal/request` test helpers over another type (`testbody.Selection` against
    the unexported `wireSelection`); the plan chose an own fixture, and the request
    package's helpers cannot be imported.
  - Pre-existing, outside the diff: `internal/request/helpers_test.go:194` (`userInput`)
    builds the same table as `testbody.UserInputTable`.
  - `internal/testbody/testbody_test.go:27` — `TestRequest` is 62 lines.
- Not counted: `internal/testbody/read.go:53` discards a vector start, not an error.

## Gates
- gofmt -l .: PASS (no output)
- go vet ./... and go vet -tags load ./...: PASS
- staticcheck ./... and -tags load (v0.8.2): PASS
- go test -race ./...: PASS
- coverage: 97.3% (PASS); request 97.8%, wire 95.0%, testbody 100% without fuzz seeds
- fuzz, 30 s each: FuzzParse PASS (2.35M execs), FuzzDecode PASS (1.89M),
  FuzzServeHTTP PASS (160k)
- load test, 1 s per run: PASS, no failed request
- Dependencies: no Gin or Fiber, with and without the tag `load` (NFR-02)
- Drift: no exported identifier added to the public packages; `docs/syntax.md`
  unchanged. No open deviations.
- Tasks: 11/11 ticked

## Findings
- none

## History
- 2026-12-21, first run: FAIL. Duplicated response reader (`bench_test.go`,
  `tests/loadtest/load_test.go`) and duplicated `UserInput` table builder
  (`tests/fuzz/parse_test.go`, `internal/testbody/fixture.go`). Fixed in `sdd-build`
  with `testbody.Data` and `testbody.UserInputTable`.
- 2026-12-21, second run: PASS.
