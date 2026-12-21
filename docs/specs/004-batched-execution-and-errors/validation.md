# 004 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestExecuteOrder` (3 operations, roots per response in order) | PASS |
| AC-2 | `TestRunBadRequest` | PASS |
| AC-3 | `TestExecuteInvalidOperation` | PASS |
| AC-4 | `TestExecuteOrder` (context value and input reach `Perform`; `Data` and selection in the root value) | PASS |
| AC-5 | `TestExecuteOrder` (call log: each root's batch before the next root; mutations in order) | PASS |
| AC-6 | `TestRootFailure`, `TestRootFailure/failed_mutation_does_not_stop_the_next` | PASS |
| AC-7 | `TestRootFailure` (typed nil pointer is a success), `TestExecuteOrder` (nil `Failed()`) | PASS |
| AC-8 | `TestBatch` | PASS |
| AC-9 | `TestBatchLevels` | PASS |
| AC-10 | `TestBatchMemo`, `TestBatchLevels` (shared friend once) | PASS |
| AC-11 | `TestBatchSkipsNil` | PASS |
| AC-12 | `TestBatchFailure` (`Failed`, length mismatch, panic; one error per parent path; field absent) | PASS |
| AC-13 | `TestProblem` (pointer, value, wrapped, user problem outside dev mode) | PASS |
| AC-14 | `TestProblem` (status below, above, zero) | PASS |
| AC-15 | `TestProblem` (plain error in prod and dev, wrong kinds, non-struct, nil pointer in chain), `TestBatchFailure/prod_mode_hides_internal_details` | PASS |
| AC-16 | `TestRootFailure` (root panic, dev and prod), `TestBatchFailure/panics` | PASS |
| AC-17 | `TestProblem/analysis_cached_per_type` | PASS |
| AC-18 | `TestCancel` (cancelled before the run; cancelled by a root field: no nested batch, no next root) | PASS |
| AC-19 | `TestResultEncode/resolver_values_come_from_the_memo`, `TestRunEndToEnd` | PASS |
| AC-20 | `TestResultEncode/encoding_failure_isolated` (dev and prod) | PASS |
| AC-21 | `TestEncodeLookupAbsent` (wire), `TestResultEncode/failed_resolver_field_is_absent` | PASS |
| AC-22 | `TestRunConcurrent` (under `-race`) | PASS |

## Code smells
- Blocking: none.
- Warnings:
  - `internal/execute/resolve.go:72` `collect` takes 5 parameters (value, type,
    selection, path, queue): the walk state.
  - `internal/execute/problem.go:99`, `:112`, `:122` use the HTTP statuses 500 and 400
    as literals; the status range has named constants (`minStatus`, `maxStatus`).

## Gates
- tasks.md: 12/12 ticked (PASS)
- gofmt -l .: empty (PASS)
- go vet ./...: PASS
- staticcheck ./... (v0.8.2 built from the local module cache, `GOTOOLCHAIN=go1.27.5`):
  PASS
- go test -race ./...: PASS
- coverage: 97.2% total (PASS, minimum 90%)
- fuzz: no `FuzzXxx` in this spec. `internal/execute` reads untrusted bytes only
  through `request.Parse`, covered by `FuzzParse` (003); `internal/wire` decoding is
  unchanged.
- dependencies: `go list -deps ./...` shows no Gin or Fiber (PASS)
- drift: the exported identifiers of `internal/execute` (`Executor`, `New`, `Run`,
  `Result`, `Result.Encode`) are exactly the spec's API; the package is internal, so
  `docs/syntax.md` is unchanged; no open deviations (PASS)
- requirements: FR-06 (execution order), FR-08 (responses), FR-11, FR-12, FR-14, FR-15,
  FR-16, FR-25 (result and error), NFR-03, NFR-08 hold (PASS)

## Findings
- none.

## Notes
- `failer` (`execute.go:99`) is an interface with one use. It is the duck-typed
  `Failed() error` contract of FR-25, asserted without a method lookup by name; this is
  not an extra abstraction.
- NFR-03: the request path calls `reflect.Value` methods (`Call`, `MakeSlice`, `Append`)
  but never analyzes a use case or schema type. Error types are analyzed once on first
  use and cached, as the approved assumption states.
- AC-18 is tested through `execute`; `Run` returns its result unchanged.
- `collect` has one uncovered branch: a root whose `Data` is a vector of scalars returns
  early. It has no fields to resolve.
- The `internal/wire` change (AC-21) is 3 lines in `table`; the 002 tests still pass.
