# 007 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `BenchmarkEncode` (flatql/json × user/users, `ReportAllocs`) | PASS |
| AC-2 | `BenchmarkServe` (flatql/json × user/users) | PASS |
| AC-3 | `BenchmarkServe/flatql/user-cold`; misses follow from a one-entry LRU and two alternating documents, eviction proven by `TestCache/least_recently_used_evicted` (003) | PASS |
| AC-4 | `TestBenchScenarios` (status 200 on both sides, official reader, `reflect.DeepEqual`) | PASS |
| AC-5 | `TestBenchScenarios` (equal maps imply equal key sets) | PASS |
| AC-6 | gate `go test -run=^$ -bench=. -benchtime=1x ./...`: 9 benchmarks, no failure | PASS |
| AC-7 | `docs/benchmarks.md`: command, Go, CPU, date, medians of 3 metrics, machine note; medians match the second `-count=5` run | PASS |

## Code smells
- Blocking: none
- Warnings:
  - `internal/wire/bench_test.go` — user ID `7` is a bare number (`benchUserID` in
    `bench_test.go`).
  - `bench_test.go` (`fbUser`) — slot IDs 0, 1, 2, 5 are bare numbers, explained by a
    comment.
  - Pre-existing, outside the diff: `internal/wire/encode_test.go:321` and `:364`
    discard the error of `Analyze` (`p, _ :=`).
- Not counted: `flatql_test.go:64` discards the `ok` of a type assertion and
  `internal/testbody/read.go:51` a vector length; neither is an error.

## Gates
- gofmt -l .: PASS (no output)
- go vet ./...: PASS
- staticcheck ./... (v0.8.2): PASS
- go test -race ./...: PASS (8 packages)
- coverage: 97.2% (PASS)
- fuzz: N/A. No new code reads untrusted bytes.
- Tasks: 7/7 ticked
- Dependencies: no Gin or Fiber (NFR-02)
- Drift: nothing exported from the module's public packages; `docs/syntax.md`
  unchanged. No open deviations.
- FlatBuffers readers: one set, `internal/testbody/read.go`; no other test file builds
  a `flatbuffers.Table` by hand.

## Findings
- none

## History
- 2026-12-21, first run: FAIL. Duplicated FlatBuffers readers (`bench_test.go` against
  `internal/execute/encode_test.go`) and a duplicated benchmark fixture. Fixed in
  `sdd-build` with `internal/testbody/read.go` and `internal/testbody/fixture.go`.
- 2026-12-21, second run: FAIL. The readers still had copies in
  `internal/wire/encode_test.go`, `internal/wire/envelope_test.go` and
  `flatql_test.go`. Fixed in `sdd-build`: `testbody` gained `Has` and `Vector`, and
  every test file uses the shared readers.
- 2026-12-21, third run: PASS.
