# 002 — Plan

## Files
- `go.mod`: require `github.com/google/flatbuffers v26.12.11+incompatible`.
- `internal/reflection/operation.go`: `Operation.ID`, set in `addRoot` (AC-1).
- `internal/wire/encode.go`: `Selection`, `Lookup`, pooled builders, table and value
  encoding.
- `internal/wire/envelope.go`: `Response`, `RootValue`, `Error`, `Encode` (the `Batch`
  root).
- `internal/wire/reader.go`: bounds-checked reader over untrusted bytes, limits.
- `internal/wire/decode.go`: `Decode`, value decoding by plan.
- Tests: `encode_test.go`, `envelope_test.go`, `decode_test.go`, `fuzz_test.go`;
  `internal/reflection/operation_test.go` gains `TestOperationIDs`.

## Design

```go
// Selection is one selected field and the fields selected under it. 003 builds it.
type Selection struct {
    Field    *reflection.Field
    Children []Selection
}

// Lookup returns a resolver field's value for one parent. 004 implements it.
type Lookup func(f *reflection.Field, parent reflect.Value) (reflect.Value, error)

type RootValue struct {
    Op        *reflection.Operation
    Value     reflect.Value // the output's Data
    Selection []Selection
}

type Error struct {
    Type, Title, Detail, Instance string
    Status int32
    Path   []string
}

type Response struct {
    Data   []RootValue // nil: data absent
    Errors []Error     // nil: errors absent
}

func Encode(responses []Response, lookup Lookup) ([]byte, error)
func Decode(buf []byte, plan *reflection.Plan) (reflect.Value, error)
```

### Encoding
- FlatBuffers needs children built before their parent: for each table, a first pass
  builds strings, vectors and child tables and keeps their offsets; a second pass runs
  `StartObject(maxSelectedID+1)`, writes scalars and offsets, then `EndObject`.
- The root `data` table reuses the same path: each `RootValue` becomes a synthetic
  field `{ID: Op.ID, Type: Op.Data, Optional: Op.DataOptional}`.
- Field values: `parent.FieldByIndex(f.Index)`; resolver fields (`Index == nil`) go
  through `Lookup`.
- Scalars use `Prepend<Kind>Slot`, which skips defaults (AC-8). Non-nil optional
  scalars use `Prepend<Kind>` + `Slot` so the default is still written (AC-7).
- Text types: `MarshalText` then `CreateByteString`. `[]byte`: `CreateByteVector`.
- Builders come from a `sync.Pool`; the finished bytes are copied out before `Reset`
  and `Put`, so results never share memory (AC-11).
- Encoding follows the selection, not the value graph, so pointer cycles in user data
  cannot loop.

### Decoding
- `reader` holds the buffer, the current depth and the object count. Every read goes
  through helpers that check `pos+size <= len(buf)` with `uint64` arithmetic, so no
  index ever panics (AC-19, AC-27).
- Table: `soffset` at the table gives the vtable; vtable size even and `>= 4`, table
  size `>= 4`, both inside the buffer. A slot entry beyond the vtable is absent; a
  non-zero entry must point inside the table.
- Every vtable entry with a value must match a struct field of the plan (linear scan
  of `plan.Fields`; resolver fields count as unknown) (AC-25).
- Vector: the declared length times the element size must fit in the remaining bytes,
  and the count is added to the object budget **before** `reflect.MakeSlice` (AC-21,
  AC-22).
- String: terminator byte inside the buffer and equal to 0, `utf8.Valid` (AC-23).
- Depth: incremented per nested table or vector, error above 64 (AC-20).
- Strings and `[]byte` are copied out of the buffer: fasthttp reuses request bodies.
- Text types: `UnmarshalText` on `v.Addr()`. Optional: `reflect.New`, decode, set.

### Scalar sizes
`bool`, `byte`, `ubyte`: 1; `short`, `ushort`: 2; `int`, `uint`, `float`: 4;
`long`, `ulong`, `double`: 8.

## Tests
- AC-1: `TestOperationIDs`.
- AC-2 to AC-8: `TestEncodeSelection`, `TestEncodeScalars`, `TestEncodeStrings`,
  `TestEncodeVectors`, `TestEncodeNested`, `TestEncodeOptional`, `TestEncodeDefaults`.
  Buffers are read back with the official `flatbuffers.Table` API as an independent
  oracle.
- AC-9, AC-10: `TestEncodeLookup`, `TestEncodeErrors`.
- AC-11: `TestEncodeIndependentResults` (sequential and concurrent, under `-race`).
- AC-12 to AC-15: `TestEncodeEnvelope`.
- AC-16, AC-17: `TestDecode`, `TestDecodeAbsent`; inputs are built with
  `flatbuffers.Builder` directly, not with our encoder.
- AC-18: `TestRoundTrip`.
- AC-19: `TestDecodeBounds` (truncated, root, vtable, field, vector and string out of
  range).
- AC-20 to AC-22: `TestDecodeDepth`, `TestDecodeObjectLimit`, `TestDecodeVectorLength`.
- AC-23 to AC-26: `TestDecodeStrings`, `TestDecodeFixedArray`, `TestDecodeUnknownSlot`,
  `TestDecodeTextError`.
- AC-27: `FuzzDecode`, seeded with valid buffers, run 30 s in validation.

## Risks
- The `Builder` panics on misuse (nested objects). Only our encoder drives it; tests
  cover every path.
- Linear slot lookup is O(fields × slots) per table; fine for typical structs.
  shortcut noted in code; a per-plan ID index can come later if benchmarks ask.
- Response size has no limit: responses are server data, not untrusted input.
