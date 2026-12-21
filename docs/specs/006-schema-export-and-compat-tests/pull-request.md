## Summary
Adds `e.FBS()`, which returns the engine's derived schema as `.fbs` text, and
`flatqltest.AssertCompatible`, which keeps that text as a lock file and fails a test
when a change would break existing clients. Client authors get a schema they can read
or feed to `flatc`, and applications get a guard against removed fields, changed IDs
and changed types. FR-09 (introspection) leaves v1 (D-15): a user who wants the schema
over the wire registers a query that returns `e.FBS()`.

## Spec
- Spec: `docs/specs/006-schema-export-and-compat-tests/spec.md`
- Covers: FR-23, FR-24, FR-09 (removed from v1, D-15), NFR-02, NFR-08
- Validation: `docs/specs/006-schema-export-and-compat-tests/validation.md`

## Changes
- `internal/fbs/fbs.go`: `Write`, the `.fbs` generator: library tables, `Query`/`Mutation` roots, user tables reached from every operation, type mapping, gap placeholders.
- `internal/fbs/lock.go`: `Parse` reads `Write`'s output back with line-numbered errors; `Compare` lists breaking changes and additions.
- `internal/fbs/testdata/schema.fbs`: golden output of the fixture schema, reviewed by hand.
- `fbs.go`: `(*Engine).FBS()`, under the registration mutex, without freezing the schema.
- `flatqltest/flatqltest.go`: `AssertCompatible`: creates, compares, fails or rewrites the lock.
- `README.md`: schema export, the replacement for introspection with its exposure warning, and the compatibility test.
- `docs/requirements.md`: FR-09 removed from v1; D-15.
- `docs/syntax.md`: §2 points to `e.FBS()`; §10 states the lock rules.

## Design decisions
- Namespace `flatql` holds the library tables (envelope, request document, `Query`, `Mutation`); namespace `api` holds user types, so a user struct named `Error` or `Request` cannot collide.
- `Response.data` is typed `Query`; a comment says a mutation's data has the `Mutation` layout at the same offset, since the wire carries no union type.
- Gaps in field IDs become `_slotN: bool (id: N, deprecated);` because `flatc` requires consecutive IDs.
- The lock is the `.fbs` text itself: readable diffs and no second format. The parser accepts only `Write`'s shape and fails with a line number otherwise.
- The fixed length of `[N]T` is part of the compared type, because the decoder checks it.
- A renamed Go type counts as a type change (conservative); deleting the lock accepts an intended break.
- New fields pass, are logged and rewrite the lock, so it always holds the latest compatible schema.
- Root operation IDs stay in registration order; reordering is caught by the assertion.

## Deviations and fixes
- No spec deviations.
- First validation: FAIL on `internal/fbs/lock_test.go:120-121`, the discarded errors of `Parse` in a subtest. Fixed: both errors are checked. Second validation: PASS.

## Acceptance criteria
19/19 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS (v0.8.2) |
| go test -race | PASS |
| coverage | 97.2% |
| fuzz | N/A: no untrusted bytes are read; the lock is a repository file and the request path is unchanged |
| Gin/Fiber dependencies | none |

## How to review
- Start with `internal/fbs/testdata/schema.fbs` to see the output, then `internal/fbs/fbs.go`, `internal/fbs/lock.go` and `flatqltest/flatqltest.go`.
- Tests: `internal/fbs/fbs_test.go`, `internal/fbs/lock_test.go`, `fbs_test.go`, `flatqltest/flatqltest_test.go`.
- `go test -race ./...`

## Risks and follow-ups
- `flatc` was not run on the output: check it in a real project, especially the field named `bool` in `flatql.Variable` and `Response.data: Query`.
- A user field tagged `flatql:"_slotN"` could clash with a placeholder name.
- The branch of `AssertCompatible` where `Write` and `Parse` disagree (a flatQL bug) is untested.
- Warnings left open: `field` has 7 parameters, `Parse` has 51 lines, two long test functions.
- Next: 007, benchmarks (NFR-04, D-14).
