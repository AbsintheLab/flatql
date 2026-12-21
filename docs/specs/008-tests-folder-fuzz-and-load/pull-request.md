## Summary
Sets the test layout of flatQL (D-16): unit tests and benchmarks stay beside the code,
fuzz tests move to `tests/fuzz` and load tests live in `tests/loadtest`. The two fuzz
targets now use exported APIs only, and a new `FuzzServeHTTP` checks that any body gets
a readable FlatBuffers envelope without a panic (FR-20, NFR-08). A load test behind the
build tag `load` drives net/http and fasthttp servers on loopback and records
throughput and latency, without a target (NFR-04).

## Spec
- Spec: `docs/specs/008-tests-folder-fuzz-and-load/spec.md`
- Covers: NFR-06, NFR-08, FR-20, NFR-04 (load numbers, no target), D-16
- Validation: `docs/specs/008-tests-folder-fuzz-and-load/validation.md`

## Changes
- `tests/fuzz/doc.go`: package doc with the layout rule and the fuzz command.
- `tests/fuzz/parse_test.go`: `FuzzParse` with its own schema fixture, and `TestParseSeeds` (valid seeds parse).
- `tests/fuzz/decode_test.go`: `FuzzDecode` with its own types, and `TestDecodeSeeds` (valid seeds decode).
- `tests/fuzz/handler_test.go`: `FuzzServeHTTP`, arbitrary bodies through `ServeHTTP`.
- `tests/fuzz/layout_test.go`: `TestLayout`, no `func Fuzz` outside `tests/fuzz`.
- `tests/loadtest/doc.go`, `tests/loadtest/load_test.go`: `TestLoad` (tag `load`), flags `-duration` and `-clients`, two servers × two scenarios.
- `internal/request/fuzz_test.go`, `internal/wire/fuzz_test.go`: removed, moved to `tests/fuzz`.
- `internal/testbody/testbody.go`: requests with field references by ID, fragment spreads and fragment definitions.
- `internal/testbody/decode.go`: `Chain` and `Repeat`, decoder inputs shared by the wire unit tests and the fuzz seeds.
- `internal/testbody/fixture.go`: `Register` (through `Registrar`), `UserInputTable`, `UserRequest`, `UsersRequest`.
- `internal/testbody/read.go`: `Data`, the data table of a `Batch`'s only response.
- `internal/testbody/*_test.go`: tests of the new helpers (`TestRequest`, `TestRegisterAndBodies`, `TestDecoderInputs`, `TestData`).
- `internal/wire/decode_test.go`: local `chain` and `shared` replaced by `testbody.Chain` and `testbody.Repeat`.
- `bench_test.go`: registration, request bodies and response reading from `testbody`.
- `docs/requirements.md`: D-16.
- `docs/benchmarks.md`: Load section.
- `README.md`: Testing section.
- `agents/skills/sdd-build/SKILL.md`, `agents/skills/sdd-validate/SKILL.md`: fuzz tests and the fuzz gate in `tests/fuzz`.

## Design decisions
- `tests/loadtest` in lowercase, the Go package convention, instead of `loadTest`.
- Fuzz tests use exported APIs only, internal packages included, so they exercise the code as a caller does.
- The load test uses the standard library only (NFR-02) and sits behind the build tag `load`, so `go test ./...` stays fast; an untagged `doc.go` keeps the directory a package in every build.
- The load test fails only on errors (status, transport, a response without data); its numbers are logged and recorded, never asserted (NFR-04).
- Each load client records into its own slice, so the hot loop takes no lock.
- `testbody.Registrar` is an interface because the root package's own tests import `testbody`; importing the root package from `testbody` would be a cycle.
- Benchmarks stay beside the code they measure.

## Deviations and fixes
- No spec deviations. AC-3's wording was aligned with the existing test type (a table holding a vector of tables) before approval.
- Plan: `FuzzDecode`'s `Input` uses a nested `reflection.File` table instead of a `[2]byte` text type, so the fuzz package needs no copy of the wire tests' `UnmarshalText`.
- Plan: `testbody` gained `Chain`, `Repeat`, `Register`, `UserRequest` and `UsersRequest` so each builder exists once.
- First validation: FAIL on a duplicated response reader (benchmarks and load test) and a duplicated `UserInput` table builder (fuzz seeds and `testbody`). Fixed with `testbody.Data` and `testbody.UserInputTable`.
- Second validation: PASS.

## Acceptance criteria
12/12 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet (with and without `-tags load`) | PASS |
| staticcheck (with and without `-tags load`) | PASS (v0.8.2) |
| go test -race | PASS |
| coverage | 97.3% |
| fuzz | PASS, 30 s per target: FuzzParse, FuzzDecode, FuzzServeHTTP |
| load test | PASS, no failed request |
| Gin/Fiber dependencies | none |

## How to review
- Start with `docs/requirements.md` (D-16), then `tests/fuzz/handler_test.go`, `tests/fuzz/layout_test.go` and `tests/loadtest/load_test.go`.
- `go test -race ./...`
- `go test ./tests/fuzz -run='^$' -fuzz='^FuzzServeHTTP$' -fuzztime=30s`
- `go test -tags load ./tests/loadtest -v -duration=2s`

## Risks and follow-ups
- Load numbers come from one run with clients and server sharing the CPU; they vary a lot between runs (a 1 s warm-up run gave 17k req/s against 48k for net/http user).
- The load test needs loopback networking.
- Warnings left open: the content type literal in the fuzz and load tests; the fuzz parse fixture mirrors `internal/request` helpers over another type; the pre-existing `userInput` builder in `internal/request/helpers_test.go`; `TestRequest` is 62 lines.
- Follow-up: reduce the encoder's and the executor's allocations (NFR-03), as the 007 baseline suggests.
