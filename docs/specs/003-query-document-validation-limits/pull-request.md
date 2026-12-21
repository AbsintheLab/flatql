## Summary
Adds `internal/request`, which turns a binary request body into validated operations
ready to run. It resolves selections by slot ID or name, expands fragments, enforces
depth, selection and batch limits, and verifies optional HMAC signatures. Validated
documents are cached in a bounded LRU keyed by `sha256` of their bytes, so a repeated
document costs only its signature check and the binding of its variables. Variables
travel outside the document, so the cache still hits when their values change.

## Spec
- Spec: `docs/specs/003-query-document-validation-limits/spec.md`
- Covers: FR-05, FR-06 (operation type), FR-07, FR-08 (parsing), FR-13, FR-20, FR-21, FR-22, NFR-03, NFR-06, NFR-08
- Validation: `docs/specs/003-query-document-validation-limits/validation.md`

## Changes
- `internal/request/config.go`: `Config`, `Refs`, `Parser` and `New`.
  - `New` checks the limits, with `MaxDepth` in `1..30`.
  - It analyzes the request wire types once in a private schema.
  - It indexes root operations by `Operation.ID`.
- `internal/request/parse.go`: `Parse` and its result types.
  - A malformed body or `MaxBatch` fails the whole request; any other problem fails only its own operation.
  - The HMAC is checked before the cache lookup.
  - Result types: `Result`, `Operation`, `Field`, and `Error` with a path.
- `internal/request/validate.go`: builds the validated tree.
  - Resolves root fields against queries or mutations, and lower fields against plans.
  - Applies the `Refs` mode and the leaf and composite shape rules.
  - Expands fragments with cycle detection.
  - Checks depth and selection count while expanding.
  - Rejects root fields selected twice with different arguments.
- `internal/request/bind.go`: runs per request.
  - Checks variables: duplicates, and missing ones even under dropped selections.
  - Decodes root inputs with `wire.Decode`.
  - Applies `@include`/`@skip`, including conditions inherited from spreads.
  - Merges duplicate fields recursively into `[]wire.Selection`.
- `internal/request/cache.go`: bounded LRU of `container/list` plus a map, under one mutex.
- `internal/request/*_test.go`:
  - Test buffers are built with the official `flatbuffers.Builder`, independent of `wire`.
  - A fixture schema covers every field shape.
  - Tests per criterion, a concurrent test under `-race`, and `FuzzParse`.
- `docs/specs/003-query-document-validation-limits/`: spec, plan, tasks, validation and this description.

## Design decisions
- **Request wire types as Go structs.** They are read with the existing `wire.Decode`, which supplies bounds checks, depth and object limits, UTF-8 checks and unknown-slot errors, so no second decoder was written.
- **Arguments only through variables.** A variable carries the root field's whole input table, and the document holds no literals, so every document can be cached.
- **Directives take boolean variables only.** `@include` and `@skip` have no literal form.
- **No type condition on fragments.** Without unions and interfaces, the spread location fixes the type.
- **`sha256` cache key.** A weak hash would let a crafted collision swap the cached plan other clients receive.
- **`MaxSelections` counts fields and spreads.** It counts the expanded tree before merging and before directives. Counting spreads stops chains of empty fragments, which would otherwise expand 2^30 times without growing the count.
- **`MaxDepth` capped at 30.** The wire decoder stops at depth 64, and each selection level costs a table and a vector.
- **`id` is an optional scalar (`ushort = null`).** Builders that skip default values would otherwise drop `id: 0`.
- **No name suggestions in error details.** A client probing the schema learns nothing from them.
- **The HMAC covers the document only and runs on every request.** It is compared with `hmac.Equal`, and an empty key disables it.

## Deviations and fixes
- AC-12a was added during planning, with the user's approval: the same root field selected twice with different arguments is an error, because without aliases the results cannot be told apart.
- The user also approved counting spreads against `MaxSelections` (AC-24) during planning.
- No deviations during the build, and no findings in validation.

## Acceptance criteria
35/35 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS |
| go test -race | PASS |
| coverage | 96.7% |
| fuzz | PASS (`FuzzParse`, 30 s, 4.5 M executions) |
| Gin/Fiber dependencies | none |

## How to review
- Start with `docs/specs/003-query-document-validation-limits/spec.md` for the wire schema.
- Then read `internal/request/parse.go`, `validate.go` and `bind.go`, in the order a request flows through them.
- `go test -race ./...`

## Risks and follow-ups
- **Frozen schema.** Cached documents point into schema plans, so 005 must forbid registration after the first request.
- **Work for 005.**
  - Turn `Config` zero values into defaults (depth 10, 500 selections, batch 10, cache 1024).
  - Map `Error` to RFC 9457 problems with status 400.
  - Document that an HMAC key shipped to a browser can be extracted (FR-22).
- **Work for 004.** Run `Field.Op.Perform(ctx, Field.Input)` and encode `Data` with `Field.Selection`.
- **`shortcut:` notes.** Reference lookup and sibling merging are linear scans, and selections are rebuilt per request even without directives. Revisit them when the NFR-04 benchmarks exist.
- **Warnings left open.** `validator.selections` and `spread` take 6 parameters, and `cache.go` uses `[32]byte` instead of `[sha256.Size]byte`.
- **Wire type names in errors.** Errors from `wire.Decode` name the private request types, for example `wireSelection`. They describe the request schema, not the user's.
