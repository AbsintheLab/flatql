---
name: sdd-validate
description: Validate one built flatQL spec against its acceptance criteria and the project quality gates, and write docs/specs/NNN-<slug>/validation.md. Reports only; never fixes code. Use for "sdd-validate", "validate spec NNN", "check the build".
---

# sdd-validate

Prove that a `Built` spec does what it promised. This skill reads and runs, and never
edits production code or tests. A failure goes back to `sdd-build`.

## Before starting

Read `CLAUDE.md`, `docs/requirements.md`, `docs/syntax.md` and the spec folder.
Refuse unless the spec status is `Built`.

## Checks

1. **Traceability.** For every acceptance criterion, find the test that proves it. Read
   the test and confirm it asserts the criterion's observable result, not just that the
   code runs. A criterion without a real test fails.
2. **Tasks.** Every task in `tasks.md` is ticked.
3. **Gates.** Run and record the output:
   - `gofmt -l .` prints nothing
   - `go vet ./...`
   - `staticcheck ./...` (report "not installed" if missing; do not skip silently)
   - `go test -race ./...`
   - `go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out`:
     total at least 90% (NFR-05)
   - every `FuzzXxx` of the spec, all in `tests/fuzz` (D-16):
     `go test ./tests/fuzz -run=^$ -fuzz=^FuzzXxx$ -fuzztime=30s`
4. **Dependencies.** `go list -deps ./...` from the module root shows no Gin or Fiber
   package (NFR-02).
5. **Drift.** Exported identifiers match `docs/syntax.md`; nothing extra is exported.
   Deviations in `spec.md` are all resolved.
6. **Requirements.** Every FR/NFR the spec covers holds.
7. **Code smells.** Review every file changed on the branch (`git diff main...HEAD`).
   Blocking (any one fails the validation):
   - ignored errors (`_ =` on an error, unchecked `Close`/`Write` results);
   - dead code: unused functions, types, parameters or exports;
   - duplicated logic that should be one function;
   - `panic` reachable from untrusted input;
   - `TODO`/`FIXME` without a spec reference;
   - abstraction, option or interface with a single caller and no spec reason.
   Warning (reported, does not fail):
   - function longer than 50 lines or nested more than 3 levels;
   - more than 4 parameters;
   - magic numbers without a named constant;
   - unclear names, or comments that restate the code instead of the why.

## Report

Write `docs/specs/NNN-<slug>/validation.md`:

```markdown
# NNN — Validation

Date: YYYY-MM-DD
Result: PASS | FAIL

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestXxx` | PASS |

## Code smells
- Blocking: none | <file:line — smell>
- Warnings: <file:line — smell>

## Gates
- go vet: PASS
- coverage: 92.4% (PASS)
- ...

## Findings
- <each failure: what, where (file:line), which criterion or requirement>
```

On FAIL, leave the status `Built`, list the findings, tell the user to run
`sdd-build` on them, and stop: nothing is committed.

## Commit and push (PASS only)

1. Set the spec status to `Validated`.
2. Confirm the branch is `feat/NNN-<slug>`, never `main`.
3. Stage the spec's work: its `internal/` or root files, `docs/specs/NNN-<slug>/` and
   any doc the spec changed. Never stage secrets or files outside the spec.
4. Write `docs/specs/NNN-<slug>/pull-request.md` from the template below, filled with
   real content from the spec, the diff and the validation. Stage it too.
5. Commit with a Conventional Commits subject in English, for example
   `feat: add reflection analysis for types and use cases (001)`, and a body with one
   line per change. The user's git identity is the author and committer. No
   `Co-Authored-By`, co-author line or Claude attribution, in the commit or the pull
   request (CLAUDE.md).
6. `git push -u origin feat/NNN-<slug>`.
7. If `gh` is installed, run
   `gh pr create --base main --title "<commit subject>" --body-file docs/specs/NNN-<slug>/pull-request.md`.
   Otherwise print the description so the user can paste it.
8. Tell the user to merge into `main` with a merge commit (or delete the local branch
   after a squash merge), because the next `sdd-plan` refuses to start while the
   branch is unmerged.

## Template: pull-request.md

Every section is required. Write "none" rather than dropping a section.

```markdown
## Summary
<what the spec delivers and why it matters for flatQL, 2 to 4 sentences>

## Spec
- Spec: `docs/specs/NNN-<slug>/spec.md`
- Covers: FR-xx, NFR-xx
- Validation: `docs/specs/NNN-<slug>/validation.md`

## Changes
- `path/file.go`: <what it does and why> (one line per file or package)

## Design decisions
- <choices made in the plan or during the build, with the reason>

## Deviations and fixes
- <plan changes, spec deviations, validation findings and how they were resolved>

## Acceptance criteria
<N>/<N> PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet | PASS |
| staticcheck | PASS |
| go test -race | PASS |
| coverage | 98.5% |
| fuzz | PASS or N/A with the reason |
| Gin/Fiber dependencies | none |

## How to review
- Start with <file>, then <file>.
- `go test -race ./...`

## Risks and follow-ups
- <known limits, warnings left open, work for later specs>
```
