# 006 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestWriteLayout` | PASS |
| AC-2 | `TestWriteLayout` | PASS |
| AC-3 | `TestWriteTypes` | PASS |
| AC-4 | `TestWriteTypes` | PASS |
| AC-5 | `TestWriteTypes` | PASS |
| AC-6 | `TestWriteStable` | PASS |
| AC-7 | `TestWriteGolden` | PASS |
| AC-8 | `TestFBS` (with `-race`) | PASS |
| AC-9 | `TestFBSQuery` | PASS |
| AC-10 | `TestAssertCompatible/missing_lock_is_created` | PASS |
| AC-11 | `TestAssertCompatible/equal_lock_is_left_alone` | PASS |
| AC-12 | `TestAssertCompatible/breaking_changes`, `TestCompare` | PASS |
| AC-13 | `TestCompare`, `TestAssertCompatibleReorder` | PASS |
| AC-14 | `TestCompare`, `TestAssertCompatible/breaking_changes` | PASS |
| AC-15 | `TestCompare`, `TestAssertCompatibleReorder` | PASS |
| AC-16 | `TestAssertCompatible/additions_rewrite_the_lock` | PASS |
| AC-17 | `TestAssertCompatible/breaking_changes` | PASS |
| AC-18 | `TestAssertCompatible` (unparseable, unreadable, cannot be created, cannot be rewritten), `TestParse/errors` | PASS |
| AC-19 | `TestParse` | PASS |

## Code smells
- Blocking: none
- Warnings:
  - `internal/fbs/fbs.go` (`field`) — 7 parameters.
  - `internal/fbs/lock.go` (`Parse`) — 51 lines.
  - `flatqltest/flatqltest_test.go` (`TestAssertCompatible`, 93 lines) and
    `internal/fbs/lock_test.go` (`TestCompare`, 64 lines) — long test functions.
- Not counted: `strings.Builder` writes in `internal/fbs/fbs.go` are unchecked;
  `strings.Builder` documents that its writes always return a nil error.
  `internal/fbs/fbs.go:160` and `internal/fbs/lock_test.go:103` discard a string and a
  slice, not errors.

## Gates
- gofmt -l .: PASS (no output)
- go vet ./...: PASS
- staticcheck ./... (v0.8.2): PASS
- go test -race ./...: PASS (8 packages)
- coverage: 97.2% (PASS)
- fuzz: N/A. The spec reads no untrusted bytes: the lock is a file of the user's
  repository, and the request path is unchanged.
- Tasks: 10/10 ticked
- Dependencies: `go list -deps ./...` shows no Gin or Fiber; `flatqltest` imports the
  standard library, the root package and `internal/fbs` (NFR-02)
- Drift: the new exports, `(*Engine).FBS` and `flatqltest.AssertCompatible`, match
  `docs/syntax.md` §10; nothing extra is exported. No open deviations.

## Findings
- none

## History
- 2026-12-21, first run: FAIL. `internal/fbs/lock_test.go:120-121` discarded the
  errors of `Parse` in `TestCompare/new_table`. Fixed in `sdd-build`: both errors are
  checked with `t.Fatal`. Second run: PASS.
