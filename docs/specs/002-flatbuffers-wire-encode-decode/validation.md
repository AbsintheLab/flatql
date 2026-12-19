# 002 — Validation

Date: 2026-12-18
Result: PASS

Changes are not committed before this validation, so `git diff main...HEAD` is empty;
the review covered the working tree (`internal/wire/`, `internal/reflection/operation*.go`,
`go.mod`, `go.sum`, the spec folder).

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestOperationIDs` | PASS |
| AC-2 | `TestEncodeSelection` | PASS |
| AC-3 | `TestEncodeScalars` | PASS |
| AC-4 | `TestEncodeStrings` | PASS |
| AC-5 | `TestEncodeVectors` | PASS |
| AC-6 | `TestEncodeNested` | PASS |
| AC-7 | `TestEncodeOptional` | PASS |
| AC-8 | `TestEncodeDefaults` | PASS |
| AC-9 | `TestEncodeLookup` | PASS |
| AC-10 | `TestEncodeErrors` | PASS |
| AC-11 | `TestEncodeIndependentResults` | PASS |
| AC-12 | `TestEncodeEnvelope` | PASS |
| AC-13 | `TestEncodeEnvelope` | PASS |
| AC-14 | `TestEncodeEnvelope` | PASS |
| AC-15 | `TestEncodeEnvelope` | PASS |
| AC-16 | `TestDecode`, `TestRoundTripScalars` | PASS |
| AC-17 | `TestDecodeAbsent` | PASS |
| AC-18 | `TestRoundTrip`, `TestRoundTripScalars` | PASS |
| AC-19 | `TestDecodeBounds` | PASS |
| AC-20 | `TestDecodeDepth` | PASS |
| AC-21 | `TestDecodeObjectLimit` | PASS |
| AC-22 | `TestDecodeVectorLength` | PASS |
| AC-23 | `TestDecodeStrings` | PASS |
| AC-24 | `TestDecodeFixedArray` | PASS |
| AC-25 | `TestDecodeUnknownSlot` | PASS |
| AC-26 | `TestDecodeTextError` | PASS |
| AC-27 | `FuzzDecode` (30 s) | PASS |

## Code smells
- Blocking: none
- Warnings:
  - `internal/wire/decode.go`: `vector` and `scalar` are a little over 50 lines.
  - `internal/wire/encode.go:28`: initial builder size `1024` has no named constant.
  - `internal/wire/reader.go`: FlatBuffers layout sizes (`4`, `2`) are inline numbers.
  - Exported `Selection`, `Lookup`, `RootValue` are not yet used by production code;
    003 and 004 consume them, as `plan.md` defines.

## Gates
- tasks.md: 15/15 ticked (PASS)
- gofmt -l .: empty (PASS)
- go vet ./...: PASS
- staticcheck ./... (`GOTOOLCHAIN=go1.27.5`): PASS
- go test -race ./...: PASS
- coverage: 96.2% total (PASS, minimum 90%)
- FuzzDecode, 30 s: PASS, no crash, no new corpus files
- dependencies: `go list -deps ./...` shows no Gin or Fiber (PASS)
- drift: no public API in this spec; DEV-1 resolved (PASS)
- requirements: FR-03, FR-04, FR-10, FR-15, FR-16 (wire format), FR-20, NFR-03,
  NFR-06, NFR-08 hold (PASS)

## Findings
- none open.
- **F-1 (resolved)** duplicated object-budget check in `decode.go` and `reader.go`:
  now one `fits` helper, used by `reserve` and by table vectors.
- **F-2 (resolved)** three copies of the encode-to-bytes test sequence: now one
  `encodeBytes` helper in `encode_test.go`.

## Notes
- AC-16 covers `byte`, `ubyte`, `ushort`, `uint` and `float` decoding only through
  `TestRoundTripScalars`, which uses our own encoder; the other kinds are also checked
  against buffers from the official Builder.
- AC-20 mentions offset cycles: FlatBuffers offsets to tables are unsigned and point
  forward, so cycles cannot form; the depth limit still bounds nesting.
- The table-vector pre-check in `vector` (fail before allocating) is not isolated by a
  test: `reserve` per table also stops at 100,000, so removing it keeps tests green.
