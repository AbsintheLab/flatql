# 001 — Tasks

- [x] T1 — `lowerCamel` and `validName` (AC-14, AC-16) — test: `TestLowerCamel`, `TestValidName`
- [x] T2 — `Kind`, `Type`, `Field`, `Plan`, `Schema`, `New`; scalar and string mapping (AC-1, AC-2, AC-3) — test: `TestAnalyzeScalars`
- [x] T3 — Text marshaler rule ahead of kinds (AC-4) — test: `TestAnalyzeTextTypes`
- [x] T4 — Vectors, fixed arrays, `[]*T`, optional `*T` (AC-5, AC-6) — test: `TestAnalyzeVectors`, `TestAnalyzeOptional`
- [x] T5 — Nested tables and `File` (AC-7, AC-8) — test: `TestAnalyzeNestedTable`, `TestAnalyzeFile`
- [x] T6 — Rejections: unsupported kinds, embedded, unnamed and generic structs (AC-9, AC-10, AC-11) — test: `TestAnalyzeRejects`
- [x] T7 — Recursive types and plan cache (AC-12, AC-31) — test: `TestAnalyzeRecursive`, `TestAnalyzeCached`
- [x] T8 — Type name collision (AC-13) — test: `TestAnalyzeNameCollision`
- [x] T9 — Exclusion and duplicate names (AC-15, AC-17) — test: `TestAnalyzeExclusion`, `TestAnalyzeDuplicateNames`
- [x] T10 — Slot IDs: defaults, `id=N`, gaps, conflicts, range and unknown options (AC-18, AC-19, AC-20, AC-21) — test: `TestSlotIDs`, `TestSlotIDErrors`
- [x] T11 — Rollback on failed analysis (AC-32) — test: `TestFailedAnalysisLeavesNoState`
- [x] T12 — `AddQuery` / `AddMutation`: signature, `Data`, `Failed`, pointer hint, typed nil (AC-22, AC-23, AC-24, AC-25, AC-26) — test: `TestAddOperation`, `TestAddOperationErrors`
- [x] T13 — Operation names: duplicates, validity, query and mutation sharing a name (AC-27) — test: `TestOperationNames`
- [x] T14 — `AddField`: parent from `[]P`, element type, automatic slot ID, errors (AC-28, AC-29, AC-30) — test: `TestAddField`, `TestAddFieldErrors`
- [x] T15 — Gates: `gofmt -l .`, `go vet ./...`, `go test -race ./...`, coverage ≥ 90% for `internal/reflection` (NFR-05)
