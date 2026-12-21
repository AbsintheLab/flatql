# 003 — Tasks

Test first, then code, for every task.

- [x] T1 — Test helpers: build `Request`, `Document`, `Variable` buffers with
  `flatbuffers.Builder`, plus a fixture schema (queries, mutation, nested table,
  vector of tables, resolver field, leaves) — test: `TestHelpers` decodes a built
  document with `wire.Decode`
- [x] T2 — `config.go`: request wire types, `Config`, `Refs`, `New` (limit checks,
  request plans, root ID index) (AC-25, AC-34) — test: `TestNew`
- [x] T3 — `parse.go`: `Parse` request level, `Result`, `Error` with path, per-operation
  isolation (AC-1, AC-2, AC-3, AC-4, AC-5, AC-32) — test: `TestParseRequest`
- [x] T4 — `validate.go`: root resolution by operation type, references by ID or name,
  `Refs` mode, unknown reference errors (AC-6, AC-7, AC-8, AC-9, AC-10) — tests:
  `TestOperationType`, `TestReferences`
- [x] T5 — Selection shape: leaves vs composite fields (AC-11) — test:
  `TestSelectionShape`
- [x] T6 — Fragments: expansion against the spread type, duplicate, unknown and cyclic
  fragments, unused ignored (AC-18, AC-19, AC-20) — test: `TestFragments`
- [x] T7 — Limits: depth and selection count during expansion, spreads counted, early
  abort, 30-level document accepted (AC-23, AC-24) — test: `TestLimits`
- [x] T8 — Root `arguments` rules and conflicting duplicates (AC-14, AC-12a) — tests:
  `TestArguments`, `TestMerge`
- [x] T9 — `bind.go`: variables map, input decoding, zero input, missing and duplicate
  variables, unused ignored (AC-13, AC-15, AC-16, AC-17) — test: `TestVariables`
- [x] T10 — Directives with spread conditions, empty selection kept (AC-21, AC-22) —
  test: `TestDirectives`
- [x] T11 — Merge duplicate fields recursively, first-occurrence order (AC-12) — test:
  `TestMerge`
- [x] T12 — `cache.go`: sha256-keyed LRU, hit, eviction, invalid not stored, concurrent
  parse (AC-26, AC-27, AC-28, AC-29) — tests: `TestCache`, `TestParseConcurrent`
- [x] T13 — HMAC check before the cache lookup, constant-time compare, ignored without
  a key (AC-30, AC-31) — test: `TestSignature`
- [x] T14 — Fuzz the parser, seeded with valid bodies (AC-33) — test: `FuzzParse`
- [x] T15 — Gates: `gofmt -l .`, `go vet ./...`, `staticcheck ./...`,
  `go test -race ./...`, coverage at least 90%
