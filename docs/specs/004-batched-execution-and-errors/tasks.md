# 004 — Tasks

Test first, then code, for every task.

- [x] T1 — `internal/wire`: an invalid lookup value leaves the slot absent (AC-21) —
  test: `TestEncodeLookupAbsent`
- [x] T2 — Test helpers: fixture schema, recorder, selection builders, minimal body
  builder — test: `TestHelpers` (the fixture registers and a built body parses)
- [x] T3 — `problem.go`: problem detection through the unwrap chain, status bounds,
  500 and 400 helpers, dev-mode detail, per-type cache (AC-13, AC-14, AC-15, AC-17) —
  test: `TestProblem`
- [x] T4 — `execute.go`: `New`, `Run`, `execute`, `call` with recover, root loop,
  addressable data (AC-1, AC-2, AC-3, AC-4, AC-5, AC-16) — tests: `TestExecuteOrder`,
  `TestRunBadRequest`, `TestExecuteInvalidOperation`
- [x] T5 — Root failures and typed nil errors (AC-6, AC-7) — test: `TestRootFailure`
- [x] T6 — `resolve.go`: collect, rounds, batch call, result per parent (AC-8, AC-9) —
  tests: `TestBatch`, `TestBatchLevels`
- [x] T7 — Memo by parent identity and nil parents skipped (AC-10, AC-11) — tests:
  `TestBatchMemo`, `TestBatchSkipsNil`
- [x] T8 — Batch failures: `Failed`, length mismatch, panic; one error per parent path
  (AC-12) — test: `TestBatchFailure`
- [x] T9 — Cancellation before each `Perform` (AC-18) — test: `TestCancel`
- [x] T10 — `encode.go`: `Result.Encode` and `isolate` (AC-19, AC-20) — test:
  `TestResultEncode`
- [x] T11 — Concurrency and end to end (AC-22) — tests: `TestRunConcurrent`,
  `TestRunEndToEnd`
- [x] T12 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%
