## Summary
Adds `internal/wire`, the FlatBuffers layer of flatQL: it encodes use case results into
binary responses that hold only the selected fields, and decodes request inputs from
untrusted bytes with a bounds-checked reader. The official Go runtime has no verifier
and panics on bad offsets, so every read here is checked, with limits on depth and
object count. Operations get stable slot IDs so the response envelope can address them.

## Spec
- Spec: `docs/specs/002-flatbuffers-wire-encode-decode/spec.md`
- Covers: FR-03, FR-04, FR-10, FR-15, FR-16 (wire format), FR-20, NFR-03, NFR-06, NFR-08
- Validation: `docs/specs/002-flatbuffers-wire-encode-decode/validation.md`

## Changes
- `internal/reflection/operation.go`: `Operation.ID`, assigned in registration order per root type; a failed registration takes no ID; more than 32,764 operations is an error.
- `internal/wire/encode.go`: encodes a value along a `Selection` tree; only selected fields are written; zero scalars are omitted unless the field is optional; resolver fields come from a `Lookup`; builders are pooled with `sync.Pool`.
- `internal/wire/envelope.go`: `Encode` builds the `Batch` root of `Response` tables; `data` slots are the operation IDs; `Error` carries RFC 9457 members plus `path`.
- `internal/wire/reader.go`: bounds-checked reads of root, tables, vtables, slots, offsets and strings, with uint64 bounds math; depth limit 64 and object budget 100,000.
- `internal/wire/decode.go`: `Decode(buf, plan)` reads every supported type, rejects unknown slots, wrong fixed-array lengths, invalid UTF-8 and missing terminators, and copies strings and bytes out of the buffer.
- `internal/wire/*_test.go`: unit tests per criterion, the official `flatbuffers.Table` as encode oracle, buffers from the official `Builder` as decode input, and `FuzzDecode`.
- `go.mod`, `go.sum`: add `github.com/google/flatbuffers v26.12.11+incompatible`.
- `docs/specs/002-flatbuffers-wire-encode-decode/`: spec, plan, tasks, validation and this description.

## Design decisions
- Own reader instead of `flatbuffers.Table` for decoding: the runtime does not bounds-check and panics on malformed input (FR-20, NFR-08).
- Strings and `[]byte` are copied on decode: fasthttp reuses request buffers, so slices into them would change under the caller.
- Object budget counts tables and elements of string and table vectors, checked before allocation; scalar vectors are bounded by the buffer size instead (DEV-1).
- Unknown slots are an error, like unknown GraphQL arguments; resolver fields count as unknown in input.
- Two-pass object encoding: children are built before `StartObject`, as FlatBuffers requires no nesting.
- Unknown-slot lookup is a linear scan of plan fields, marked `shortcut:` until benchmarks ask for an index.

## Deviations and fixes
- DEV-1: AC-21 counted every vector element, which rejected a 1 MB `File.Data` upload (FR-04). Resolved with the user: scalar vector elements are not counted.
- Build: a nil optional pointer was encoded in the second pass and panicked; fixed with an `absent` marker.
- Build: mutation testing showed the object budget was not tested without vectors and a field past its table was not tested; added a shared-node tree test and a bounds case.
- Validation F-1: the object-budget check existed twice; now one `fits` helper.
- Validation F-2: the encode-to-bytes test sequence existed three times; now one `encodeBytes` helper.

## Acceptance criteria
27/27 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS |
| go test -race | PASS |
| coverage | 96.2% |
| fuzz | PASS (`FuzzDecode`, 30 s, no crash) |
| Gin/Fiber dependencies | none |

## How to review
- Start with `internal/wire/reader.go` (the trust boundary), then `decode.go`, then `encode.go` and `envelope.go`.
- `internal/reflection/operation.go` for the ID change.
- `go test -race ./...`
- `go test -run='^$' -fuzz='^FuzzDecode$' -fuzztime=30s ./internal/wire/`

## Risks and follow-ups
- On 32-bit builds a Go `int` field takes a wire `long` without an overflow check.
- `vector` and `scalar` in `decode.go` are slightly over 50 lines; the builder size `1024` and layout sizes are inline numbers.
- The table-vector pre-check (fail before allocating) has no isolated test.
- `Selection`, `Lookup` and `RootValue` have no production caller yet: 003 builds selections from the query document, 004 supplies the batched `Lookup`.
