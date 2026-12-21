# 008 — Tests folder: fuzz and load

Status: Validated
Covers: NFR-06, NFR-08, FR-20, NFR-04 (load numbers, no target), D-16

## Goal
Fuzz tests move to `tests/fuzz`, gain a handler-level target, and use exported APIs
only; unit tests and benchmarks stay beside the code (D-16). A load test in
`tests/loadtest`, behind the build tag `load`, drives a real loopback server with
concurrent clients and records throughput and latency without a target.

## Out of scope
- Allocation work on the encoder and the executor (a later spec).
- External load tools (vegeta, k6) or any new dependency (NFR-02).
- Moving unit tests or benchmarks.
- A performance target for the load test (NFR-04).

## Layout (D-16)

```
x.go, x_test.go          unit tests, beside the code (unchanged)
bench_test.go, ...       benchmarks, beside the code they measure (unchanged)
tests/fuzz/              package fuzz: FuzzParse, FuzzDecode, FuzzServeHTTP
tests/loadtest/          package loadtest, //go:build load
```

## Acceptance criteria

### Fuzz
- **AC-1** WHEN the module is scanned, THE SYSTEM SHALL find `func FuzzXxx` only in
  `tests/fuzz`, checked by a test that walks the module (D-16).
- **AC-2** WHEN `FuzzParse` runs, THE SYSTEM SHALL feed arbitrary bodies to
  `request.Parser.Parse` from seeds covering variables, `@include`/`@skip`, fragment
  spreads and definitions, field references by ID, a mutation, several operations and
  an empty body, and SHALL fail if results come with a request error or a result holds
  both or neither of `Operation` and `Err` (NFR-06).
- **AC-3** WHEN `FuzzDecode` runs, THE SYSTEM SHALL feed arbitrary bytes to
  `wire.Decode` for an input table, a recursive table and a table holding a vector of
  tables, from seeds including a valid buffer of each, an empty buffer and a bad offset,
  and SHALL fail if a successful decode returns another type (NFR-06, FR-20).
- **AC-4** WHEN `FuzzServeHTTP` posts arbitrary bodies to an engine, THE SYSTEM SHALL
  never panic, SHALL answer `Content-Type: application/vnd.flatql+flatbuffers`, and
  SHALL return a `Batch` with at least one response (NFR-08, FR-20).
- **AC-5** WHEN each fuzz target runs for 30 seconds
  (`go test ./tests/fuzz -run=^$ -fuzz=^FuzzXxx$ -fuzztime=30s`), it SHALL find no
  failure.
- **AC-6** WHEN a test builds a request with `internal/testbody`, THE SYSTEM SHALL
  support field references by ID, fragment spreads and fragment definitions, and the
  body SHALL parse with `request.Parser`.
- **AC-7** WHEN the fuzz tests have moved, statement coverage SHALL stay at least 90%
  (NFR-05).

### Load
- **AC-8** WHEN `go test ./...` runs without tags, THE SYSTEM SHALL neither build nor
  run the load test; `go vet -tags load ./...` SHALL compile it.
- **AC-9** WHEN `go test -tags load ./tests/loadtest -v` runs, THE SYSTEM SHALL drive the
  **user** and **users** scenarios of 007 against a net/http server and a fasthttp
  server on loopback, each for `-duration` (default 10s) with `-clients` concurrent
  clients (default 32), and log requests, requests per second, p50/p95/p99 latency and
  errors.
- **AC-10** IF any request fails, answers a status other than 200, or answers a body
  that is not a `Batch` whose response has data, THEN the load test SHALL fail.
- **AC-11** WHEN the load results are recorded, `docs/benchmarks.md` SHALL gain a Load
  section with the command, Go version, CPU, date, one row per server and scenario,
  and the note that the numbers hold only for that machine.

### Process
- **AC-12** WHEN the spec is done, `docs/requirements.md` SHALL hold D-16, the README
  SHALL describe how to run each kind of test, and the `sdd-build` and `sdd-validate`
  skills SHALL point fuzz tests and the fuzz gate at `tests/fuzz`.

## Assumptions
All confirmed by the user on 2026-12-21:
- Folder `tests/loadtest` (lowercase, Go convention), not `tests/loadTest`.
- Move `FuzzParse` and `FuzzDecode`, and add `FuzzServeHTTP`.
- The fuzz package uses exported APIs only; its types and seeds live in `tests/fuzz`,
  and `internal/testbody` gains fragments and ID references to build the seeds.
- Load test with the standard library only, behind the build tag `load`.
- net/http and fasthttp servers; scenarios user and users; 10s and 32 clients by
  default, set by `-duration` and `-clients`.
- The load test fails only on errors; numbers are logged and recorded without a target.
- Benchmarks stay beside the code.
- The `sdd-build` and `sdd-validate` skills are updated for `tests/fuzz`.

## Deviations
