# 007 — Tasks

Test first, then code, for every task.

- [x] T1 — `bench_test.go`: fixture, flatQL engine, JSON handler, request bodies
  (AC-4, AC-5) — test: `TestBenchScenarios`
- [x] T2 — `BenchmarkServe` flatql and json, user and users (AC-2) — check: runs with
  `-benchtime=1x`
- [x] T3 — `BenchmarkServe/flatql/user-cold` (AC-3) — check: every request misses the
  plan cache (two alternating bodies, `PlanCacheSize: 1`)
- [x] T4 — `internal/wire/bench_test.go`: `BenchmarkEncode` (AC-1) — check: runs with
  `-benchtime=1x`
- [x] T5 — All benchmarks with `go test -run=^$ -bench=. -benchtime=1x ./...` (AC-6)
- [x] T6 — Baseline: `-benchmem -count=5`, medians in `docs/benchmarks.md`, README link
  (AC-7)
- [x] T7 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%, `go list -deps ./...` without Gin or
  Fiber
