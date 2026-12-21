# 008 — Tasks

Test first, then code, for every task.

- [x] T1 — `internal/testbody`: ID references, fragment spreads and definitions (AC-6)
  — test: `TestRequest`
- [x] T2 — `tests/fuzz`: `FuzzParse` with its fixture; remove
  `internal/request/fuzz_test.go` (AC-2) — check: seeds pass in `go test`
- [x] T3 — `tests/fuzz`: `FuzzDecode` with its types and seeds; remove
  `internal/wire/fuzz_test.go` and helpers left without a caller (AC-3) — check: seeds
  pass
- [x] T4 — `tests/fuzz`: `FuzzServeHTTP` (AC-4) — check: seeds pass
- [x] T5 — `tests/fuzz`: `TestLayout` (AC-1) — test: `TestLayout`
- [x] T6 — Coverage at least 90% after the move (AC-7)
- [x] T7 — Each fuzz target for 30s (AC-5)
- [x] T8 — `tests/loadtest`: `TestLoad` behind the tag `load` (AC-8, AC-9, AC-10) —
  check: `go test ./...` skips it, `go vet -tags load ./...`, a 1s run passes
- [x] T9 — Load baseline in `docs/benchmarks.md` (AC-11)
- [x] T10 — README Testing section; `sdd-build` and `sdd-validate` skills (AC-12)
- [x] T11 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%, `go list -deps ./...` without Gin or
  Fiber
