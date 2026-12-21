# 009 — Tasks

Test first, then code, for every task.

- [x] T1 — `reflection`: function form in `operation`, `Operation.Func` (AC-2, AC-3,
  AC-4) — test: `TestFuncOperation`
- [x] T2 — `execute`: `call` reads `(T, error)` (AC-7, AC-8) — test: `TestFuncCall`
- [x] T3 — End to end through the engine (AC-1, AC-5, AC-6) — test: `TestFunctionForm`
- [x] T4 — `examples/hello/main.go` and README quick start (AC-9) — test:
  `TestReadmeExample`
- [x] T5 — `docs/syntax.md` function form section (AC-10)
- [x] T6 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%, `go list -deps ./...` without Gin or
  Fiber
