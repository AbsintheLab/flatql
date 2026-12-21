## Summary
Adds benchmarks that compare flatQL with `encoding/json` for the same query, at two
levels: the response format alone (`wire.Encode` against `json.Marshal`) and a whole
request through `ServeHTTP`. The first results are recorded as a baseline in
`docs/benchmarks.md` (NFR-04). In this baseline flatQL is slower and allocates more
than a hand-written JSON endpoint, most of all for a list with a batched resolver,
which points the next optimization work at the encoder's per-table allocations
(NFR-03).

## Spec
- Spec: `docs/specs/007-benchmarks-against-json-baseline/spec.md`
- Covers: NFR-04, NFR-03 (recorded, not enforced), D-14
- Validation: `docs/specs/007-benchmarks-against-json-baseline/validation.md`

## Changes
- `bench_test.go`: the JSON handler, `TestBenchScenarios` (both sides return the same data) and `BenchmarkServe` (user, users, user-cold).
- `internal/wire/bench_test.go`: `BenchmarkEncode` (user, users).
- `internal/testbody/fixture.go`: the shared benchmark fixture: types, a store built once, use cases, DTOs.
- `internal/testbody/read.go`: one set of readers over the official FlatBuffers reader (`Root`, `Child`, `Has`, `Vector`, `Len`, `Table`, `String`, `Slot`).
- `internal/testbody/read_test.go`: tests of the readers and the fixture.
- `internal/testbody/testbody.go`: package doc covers the new helpers.
- `internal/execute/encode_test.go`, `internal/execute/execute_test.go`, `internal/wire/encode_test.go`, `internal/wire/envelope_test.go`, `flatql_test.go`: local readers replaced by the shared ones; `fieldOf` and `pick` take `testing.TB`.
- `docs/benchmarks.md`: the baseline.
- `README.md`: status line and a link to the baseline.

## Design decisions
- Two levels, so the format cost is separate from parsing, the plan cache and execution.
- The JSON side calls the same use cases, the batched resolver included, and writes a DTO with only the selected fields, as a REST endpoint would; flatQL gets no advantage from field selection.
- Both sides run through `ServeHTTP` with `httptest`, the same overhead on each.
- user-cold uses a one-entry plan cache and two alternating documents, so every request misses.
- `TestBenchScenarios` reads the flatQL response with the official reader and compares it with the JSON response, so no benchmark measures a broken path.
- No target and no allocation limit: CI only checks that the benchmarks run (`-benchtime=1x`).
- Baseline: medians of `-benchmem -count=5` on one machine, no `benchstat`.

## Deviations and fixes
- No spec deviations.
- First validation: FAIL on duplicated FlatBuffers readers and a duplicated benchmark fixture. Fixed by moving both into `internal/testbody`. The baseline was re-run afterwards: bytes and allocations identical, times within noise.
- Second validation: FAIL on reader copies left in the wire and root tests. Fixed: `testbody` gained `Has` and `Vector`, and every test file uses the shared readers.
- Third validation: PASS.

## Acceptance criteria
7/7 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS (v0.8.2) |
| go test -race | PASS |
| coverage | 97.2% |
| fuzz | N/A: no new code reads untrusted bytes |
| Gin/Fiber dependencies | none |
| benchmarks (`-benchtime=1x`) | 9 run, no failure |

## How to review
- Start with `docs/benchmarks.md`, then `bench_test.go`, `internal/testbody/fixture.go` and `internal/wire/bench_test.go`.
- `go test -race ./...`
- `go test -run='^$' -bench=. -benchmem ./...`

## Risks and follow-ups
- Numbers vary between runs and machines; the baseline holds only for the recorded machine.
- Other JSON designs (code-generated encoders, other libraries) would give other numbers.
- Follow-up: reduce the encoder's allocations (about 15 per user in the users scenario) and the executor's on top of it (NFR-03).
- Warnings left open: bare user ID and slot IDs in the benchmarks; pre-existing discarded `Analyze` errors in `internal/wire/encode_test.go:321` and `:364`.
