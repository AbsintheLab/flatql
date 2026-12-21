# 006 — Tasks

Test first, then code, for every task.

- [x] T1 — `internal/fbs`: header, library tables, `Query`/`Mutation`, `root_type`
  (AC-1, AC-2) — test: `TestWriteLayout`
- [x] T2 — `internal/fbs`: user tables, type mapping, resolver fields, gap placeholders
  (AC-3, AC-4, AC-5) — test: `TestWriteTypes`
- [x] T3 — Stable order and the golden file, reviewed by hand (AC-6, AC-7) — tests:
  `TestWriteStable`, `TestWriteGolden`
- [x] T4 — `fbs.go`: `(e *Engine) FBS()`, concurrency, no freeze, query serving the
  text (AC-8, AC-9) — tests: `TestFBS`, `TestFBSQuery`
- [x] T5 — `internal/fbs`: `Parse` (AC-18 parse errors, AC-19) — test: `TestParse`
- [x] T6 — `internal/fbs`: `Compare` (AC-12, AC-13, AC-14, AC-15) — test: `TestCompare`
- [x] T7 — `flatqltest`: `AssertCompatible` (AC-10, AC-11, AC-16, AC-17, AC-18) — test:
  `TestAssertCompatible`
- [x] T8 — Registration order end to end (AC-15) — test: `TestAssertCompatibleReorder`
- [x] T9 — README: schema export, compatibility test, deleting the lock, registration
  order, introspection replacement
- [x] T10 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%, `go list -deps ./...` without Gin or
  Fiber
