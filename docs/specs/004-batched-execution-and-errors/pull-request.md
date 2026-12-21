## Summary
Adds `internal/execute`, which runs flatQL requests end to end, from body to response
envelopes. Root use cases run once per operation. Nested fields resolve in batches,
one `Perform` per field per round, with request memoization by parent identity, which
removes N+1 calls. Every failure is turned into an RFC 9457 problem inside the
envelope, with partial results kept: `Failed()`, length mismatches, panics, encoding
errors and invalid requests. The engine (005) gets the responses plus a lookup, so it
can encode FlatBuffers or dev-mode JSON.

## Spec
- Spec: `docs/specs/004-batched-execution-and-errors/spec.md`
- Covers: FR-06 (execution order), FR-08 (responses), FR-11, FR-12, FR-14, FR-15, FR-16, FR-25 (result and error), NFR-03, NFR-08
- Validation: `docs/specs/004-batched-execution-and-errors/validation.md`

## Changes
- `internal/wire/encode.go`: a lookup returning an invalid `reflect.Value` leaves the field absent, so a failed resolver field disappears from the buffer instead of aborting the encode.
- `internal/execute/execute.go`: `Executor`, `New`, `Run` and `Result`.
  - Operations and root fields run in order.
  - `call` runs one `Perform`: it recovers panics, checks `Failed()` by type assertion (an error holding a nil pointer counts as success), and copies `Data` into addressable memory.
- `internal/execute/resolve.go`: resolves nested fields.
  - The walk collects parents per resolver field and skips nil optionals and nil `[]*T` elements.
  - Each round runs one batch per field; the results feed the next round.
  - The memo is keyed by field and parent address.
  - A failed batch adds one error per parent path.
  - `lookup` serves the encoders.
- `internal/execute/problem.go`: turns errors into problems.
  - Detects RFC 9457 problems by their json tags along the `errors.Unwrap` chain, with the analysis cached per error type.
  - A status outside `100..599` becomes 500.
  - Other errors become 500, with their message only in dev mode. Validation errors become 400.
- `internal/execute/encode.go`: `Result.Encode` writes the FlatBuffers `Batch`. When encoding fails, it encodes each root field alone and replaces the failing ones with 500 problems.
- `internal/execute/*_test.go`:
  - The fixture schema covers roots, a mutation, five resolvers and failure modes, with a recorder that logs calls and batches.
  - A minimal body builder supports the end-to-end test.
  - Encoded output is read back with the official `flatbuffers.Table`.
- `internal/wire/encode_test.go`: `TestEncodeLookupAbsent`.
- `docs/specs/004-batched-execution-and-errors/`: spec, plan, tasks, validation and this description.

## Design decisions
- **`Run` returns `*Result{Responses, Lookup}`, not bytes.** Errors travel inside the envelope in both formats, and the 005 JSON fallback needs the same resolved values (FR-17).
- **Parent identity is a memory address.** `Data` is copied into `reflect.New` memory, so every parent is addressable and stable. A shared pointer (two users with the same friend) is passed to the resolver once.
- **Root fields complete with their nested batches before the next starts.** That is mutation semantics, and it keeps execution sequential (D-10). The cost is that the same resolver under two root fields runs as two batches.
- **A failed batch reports one error per parent, with the parent's path** (`users.1.posts`), as FR-11 requires.
- **Problems are duck-typed through json tags.** The library imports nothing from user code; `flatql.Problem` (005) will match through the same tags.
- **Panics in `Perform` are recovered,** because fasthttp does not recover handler panics.
- **Encoding is tried once.** Only a failure re-encodes per root field, so the normal path pays nothing.
- **Cancellation is checked before every `Perform`.** `Run` then returns the context error with no responses.

## Deviations and fixes
- During planning, the API changed from `Run` returning bytes to returning `*Result` with `Encode()`, approved by the user, so the 005 JSON fallback can reuse the lookup.
- During the build, the first `TestEncodeLookupAbsent` passed without the code change: the `all()` helper skips resolver fields, so the field was never selected. The test was fixed to select it, failed with `reflect.Value.Len on zero Value`, and then the change was made.
- No spec deviations. No validation findings.

## Acceptance criteria
22/22 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS |
| go test -race | PASS |
| coverage | 97.2% |
| fuzz | N/A: untrusted bytes enter only through `request.Parse` (`FuzzParse`, 003) |
| Gin/Fiber dependencies | none |

## How to review
- Start with `internal/execute/execute.go`, then `resolve.go`, `problem.go` and `encode.go`.
- `internal/wire/encode.go` has the only change outside the new package.
- `go test -race ./...`

## Risks and follow-ups
- **`uintptr` memo keys** rely on the non-moving Go heap. Parents are heap-allocated and kept alive by the root data during the request.
- **Large failed batches** produce one error per parent, so `errors[]` can grow large.
- **Same resolver under several root fields** runs as one batch per root field. Merging those batches is a later optimization, once the NFR-04 benchmarks exist.
- **Work for 005.**
  - Map `Run` errors (context done) to the transport.
  - Choose the FlatBuffers or JSON encoding.
  - Define `flatql.Problem` and `flatql.NotFound` with RFC 9457 json tags.
- **Warnings left open.** `collect` takes 5 parameters, and statuses 400 and 500 are literals.
