# 001 — Validation

Date: 2026-12-18
Result: PASS

Changes are not committed yet, so `git diff main...HEAD` is empty; the review covered
the working tree (`internal/reflection/`, `docs/`).

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestAnalyzeScalars`, `TestSlotIDs` | PASS |
| AC-2 | `TestAnalyzeScalars` | PASS |
| AC-3 | `TestAnalyzeScalars` | PASS |
| AC-4 | `TestAnalyzeTextTypes` | PASS |
| AC-5 | `TestAnalyzeVectors` | PASS |
| AC-6 | `TestAnalyzeOptional` | PASS |
| AC-7 | `TestAnalyzeNestedTable` | PASS |
| AC-8 | `TestAnalyzeFile` | PASS |
| AC-9 | `TestAnalyzeRejects`, `TestAnalyzeRejectsUnsafePointer` | PASS |
| AC-10 | `TestAnalyzeRejects` | PASS |
| AC-11 | `TestAnalyzeRejects` | PASS |
| AC-12 | `TestAnalyzeRecursive` | PASS |
| AC-13 | `TestAnalyzeNameCollision` | PASS |
| AC-14 | `TestLowerCamel` | PASS |
| AC-15 | `TestAnalyzeExclusion` | PASS |
| AC-16 | `TestValidName`, `TestAnalyzeDuplicateNames` | PASS |
| AC-17 | `TestAnalyzeDuplicateNames` | PASS |
| AC-18 | `TestSlotIDs`, `TestAnalyzeExclusion` | PASS |
| AC-19 | `TestSlotIDs` | PASS |
| AC-20 | `TestSlotIDErrors` | PASS |
| AC-21 | `TestSlotIDErrors` | PASS |
| AC-22 | `TestAddOperation` | PASS |
| AC-23 | `TestAddOperationErrors` | PASS |
| AC-24 | `TestAddOperationErrors` | PASS |
| AC-25 | `TestAddOperationErrors` | PASS |
| AC-26 | `TestAddOperationErrors` | PASS |
| AC-27 | `TestOperationNames` | PASS |
| AC-28 | `TestAddField` | PASS |
| AC-29 | `TestAddField` | PASS |
| AC-30 | `TestAddFieldErrors` | PASS |
| AC-31 | `TestAnalyzeCached` | PASS |
| AC-32 | `TestFailedAnalysisLeavesNoState`, `TestAddOperationErrors`, `TestAddFieldErrors` | PASS |

## Code smells
- Blocking: none.
- Warnings:
  - `internal/reflection/plan.go`, `operation.go`: exported fields not read yet by
    production code (`Type.Go`, `Plan.Go`, `Field.Index`, `Operation.Perform`,
    `Operation.DataIndex`). They are the package API that `plan.md` defines for
    002–004; not dead code, but they stay unproven until those specs consume them.
  - `internal/reflection/operation.go:151,155`: the same error message is built twice.

## Gates
- tasks.md: 15/15 ticked (PASS)
- gofmt -l .: empty (PASS)
- go vet ./...: PASS
- staticcheck ./... (v0.8.2, built with go1.27.5): PASS
- go test -race ./...: PASS
- coverage: 98.5% (PASS, minimum 90%)
- fuzz: none in this spec; plan.md justifies it (no untrusted input) (N/A)
- dependencies: `go list -deps ./...` shows no Gin or Fiber (PASS)
- drift: no public API in this spec; Deviations empty (PASS)
- requirements: FR-01, FR-02, FR-03, FR-04 (alias deferred to 005 as assumed),
  FR-25 (registration side), NFR-03, NFR-08 hold (PASS)

## Findings
- None open.
- **F-1** (resolved 2026-12-18): `internal/reflection/operation.go:105` error string
  started with `Data` (staticcheck ST1005); now starts in lower case.

## Notes
- `staticcheck` is not installed locally. `go run honnef.co/go/tools/cmd/staticcheck@latest`
  picks go1.26.12 and fails to load the go1.27.5 standard library; run it with
  `GOTOOLCHAIN=go1.27.5`.
