# 002 — Tasks

- [x] T1 — `Operation.ID` in registration order per root type (AC-1) — test: `TestOperationIDs`
- [x] T2 — Add `flatbuffers`; `Selection`, `Lookup`, pooled builder; scalar encoding with selection and defaults (AC-2, AC-3, AC-8) — test: `TestEncodeSelection`, `TestEncodeScalars`, `TestEncodeDefaults`
- [x] T3 — Strings, text types, `[]byte` (AC-4) — test: `TestEncodeStrings`
- [x] T4 — Vectors and fixed arrays (AC-5) — test: `TestEncodeVectors`
- [x] T5 — Nested tables and optional pointers (AC-6, AC-7) — test: `TestEncodeNested`, `TestEncodeOptional`
- [x] T6 — Resolver lookup; nil `[]*T` element and `MarshalText` errors with paths (AC-9, AC-10) — test: `TestEncodeLookup`, `TestEncodeErrors`
- [x] T7 — Independent results with pooled builders (AC-11) — test: `TestEncodeIndependentResults`
- [x] T8 — Envelope: `Batch` root, `Response`, `data` by `Operation.ID`, `Error` (AC-12, AC-13, AC-14, AC-15) — test: `TestEncodeEnvelope`
- [x] T9 — Bounds-checked reader: root, table, vtable, slots, offsets (AC-19) — test: `TestDecodeBounds`
- [x] T10 — Decode all supported types; absent fields (AC-16, AC-17) — test: `TestDecode`, `TestDecodeAbsent`
- [x] T11 — Round trip encode then decode (AC-18) — test: `TestRoundTrip`
- [x] T12 — Depth, object budget, vector length limits (AC-20, AC-21, AC-22) — test: `TestDecodeDepth`, `TestDecodeObjectLimit`, `TestDecodeVectorLength`
- [x] T13 — Strings, fixed arrays, unknown slots, `UnmarshalText` errors (AC-23, AC-24, AC-25, AC-26) — test: `TestDecodeStrings`, `TestDecodeFixedArray`, `TestDecodeUnknownSlot`, `TestDecodeTextError`
- [x] T14 — Fuzz the decoder (AC-27) — test: `FuzzDecode` (30 s)
- [x] T15 — Gates: `gofmt -l .`, `go vet ./...`, staticcheck (`GOTOOLCHAIN=go1.27.5`), `go test -race ./...`, coverage ≥ 90% for `internal/wire` and `internal/reflection`
