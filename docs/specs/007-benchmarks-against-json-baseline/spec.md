# 007 — Benchmarks against a JSON baseline

Status: Validated
Covers: NFR-04, NFR-03 (recorded, not enforced), D-14

## Goal
Benchmarks compare flatQL with `encoding/json` for the same query, at two levels: the
response format alone, and a whole request through the handler. The first results are
recorded as a baseline in `docs/benchmarks.md`, with no fixed target.

## Out of scope
- A performance target or an allocation limit (NFR-04: no target before the first
  real project test).
- `FastHTTP` and a real network server: both sides use `ServeHTTP` with
  `httptest.NewRecorder`.
- `benchstat` or any new dependency.
- Optimizations: this spec measures; changes come from what the baseline shows.

## Scenarios
- **user**: one root query, selecting `id`, `name`, `email` of a user with more
  fields.
- **users**: a root query returning 100 users, selecting `id`, `name` and
  `posts { title }`, where `posts` is a batched resolver returning 3 posts per user.
- **user-cold** (flatQL only): the user request with a plan cache that always misses,
  to measure parsing and validation.

The JSON side is a plain `http.Handler` that decodes a JSON body with the arguments,
calls the same use cases (the batched resolver included), and writes a hand-written
DTO holding only the selected fields with `json.NewEncoder`.

## Acceptance criteria
- **AC-1** WHEN `go test -bench=BenchmarkEncode -benchmem` runs, THE SYSTEM SHALL report
  `ns/op`, `B/op` and `allocs/op` for `wire.Encode` and for `json.Marshal` of the same
  selected data, for **user** and **users**.
- **AC-2** WHEN `go test -bench=BenchmarkServe -benchmem` runs, THE SYSTEM SHALL report
  the same metrics for a whole request through `ServeHTTP` on the flatQL engine and on
  the JSON handler, for **user** and **users**.
- **AC-3** WHEN `go test -bench=BenchmarkServe` runs, THE SYSTEM SHALL also report
  **user-cold** for flatQL, with every request missing the plan cache.
- **AC-4** WHEN the scenarios are set up, THE SYSTEM SHALL check once, in a test, that
  both sides answer 200 with the same data: the flatQL response read with the official
  FlatBuffers reader equals the JSON response, field for field.
- **AC-5** WHEN the JSON side writes a response, THE SYSTEM SHALL write only the
  selected fields, as AC-4 proves by comparing key sets.
- **AC-6** WHEN `go test -run=^$ -bench=. -benchtime=1x ./...` runs, every benchmark
  SHALL complete without failing, so CI can run them without depending on numbers.
- **AC-7** WHEN the baseline is recorded, `docs/benchmarks.md` SHALL state the command
  (`-benchmem -count=5`), the Go version, the CPU, the date, the median of each
  benchmark for the three metrics, and that the numbers hold only for that machine.

## Assumptions
All confirmed by the user on 2026-12-21:
- Two levels: format (`wire.Encode` vs `json.Marshal`) and end to end (`ServeHTTP`).
- Three scenarios: user, users with a batched resolver, user-cold for flatQL.
- Both sides through `ServeHTTP` with `httptest.NewRecorder`.
- Files: `bench_test.go` (package `flatql_test`) and `internal/wire/bench_test.go`;
  nothing exported, no new dependency.
- Baseline: `-benchmem -count=5` on this machine, medians in `docs/benchmarks.md`,
  no `benchstat`.
- NFR-03 is recorded through `allocs/op` only; no allocation limit.

## Deviations
