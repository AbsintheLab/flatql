---
name: sdd-plan
description: Plan one flatQL feature with spec-driven development. Writes docs/specs/NNN-<slug>/spec.md, plan.md and tasks.md from docs/requirements.md and docs/syntax.md, asking the user to clarify and approve before anything is built. Use for "sdd-plan", "plan a feature", "write the spec for X".
---

# sdd-plan

Turn one feature into an approved spec, a technical plan and an ordered task list.
No production code is written here.

## Sources of truth

Read these first, every time. They outrank anything in a spec:

1. `CLAUDE.md`: project rules.
2. `docs/requirements.md`: FR-xx, NFR-xx and D-xx decisions.
3. `docs/syntax.md`: the public API users write.
4. Existing `docs/specs/*/spec.md`: what is already planned or built.

If the feature contradicts any of them, stop and ask the user. Change
`requirements.md` or `syntax.md` only after the user agrees, and record the change as a
new D-xx entry.

## Steps

0. **Git gate.** Stop and ask the user when any check fails:
   - `git status --porcelain` is empty (clean working tree);
   - `git branch --no-merged main --list 'feat/*'` is empty. The previous spec's branch
     must be merged by the user before a new spec starts.
   Then `git switch main && git pull --ff-only` and `git switch -c feat/NNN-<slug>`.
   `<slug>` is 3 to 6 kebab-case words that say what the spec delivers, for example
   `feat/002-flatbuffers-wire-encode-decode`, never a bare label like `feat/002-wire`.
   The spec folder uses the same `NNN-<slug>`. Every spec file of this feature lives
   on that branch.
1. **Scope.** Restate the feature in two sentences. List the FR/NFR IDs it covers.
   A feature should fit in one `internal/` package or one public file. If it does not,
   propose a split and ask.
2. **Challenge.** Before accepting the request, look for problems in it and report
   them to the user, each with a proposed fix:
   - conflicts with `requirements.md`, `syntax.md` or another spec;
   - ambiguous or untestable wording ("fast", "simple", "secure");
   - security: untrusted input read without bounds, panics, unbounded allocation or
     recursion, data exposed in errors;
   - performance: reflection or allocation on the request path (NFR-03);
   - missing error cases, edge cases or limits;
   - dependency on a spec that is not `Validated` yet;
   - scope too big for one spec, or features nobody asked for.
   A request with no problems is fine; say so in one line.
3. **Clarify.** List every assumption and open question: inputs, limits, error cases,
   edge cases. Ask the user, grouped, with a recommended answer for each. Do not write
   the spec on guesses.
4. **Spec.** Create `docs/specs/NNN-<slug>/spec.md` (NNN = next free number) from the
   template below. Every acceptance criterion is EARS and testable by one Go test.
   Stop and ask the user to approve it.
5. **Plan.** After approval, write `plan.md`: files, types, functions, data flow, test
   strategy, risks. Respect the approved folder layout and NFR-02 dependencies.
6. **Tasks.** Write `tasks.md`: small ordered tasks, each naming the acceptance
   criteria it satisfies and the test that proves it. Test first, then code.
7. **Approval.** Show the user a short summary. On approval, set the spec status to
   `Approved`. Only `sdd-build` moves it further.

## Suggested feature order

Each stage depends on the previous one:

1. `001-reflection`: struct and Perform analysis (done).
2. `002-flatbuffers-wire-encode-decode`: FlatBuffers encoding and bounds-checked
   decoding.
3. `003-query-document-validation-limits`: request document, validation, limits, plan
   cache.
4. `004-batched-execution-and-errors`: executor, batched fields, memoization, errors.
5. `005-engine-registration-and-handlers`: Engine, Config, registration, ServeHTTP,
   FastHTTP.
6. `006-schema-export-and-compat-tests`: `FBS()` and `AssertCompatible`.

## Rules

- Never invent requirements. Every criterion traces to an FR/NFR ID or to a user answer.
- State assumptions explicitly; an assumption the user has not confirmed is an open
  question.
- Keep specs short: what changes, why, boundaries, and how we verify it.
- Write everything in English.

## Template: spec.md

```markdown
# NNN — <Feature name>

Status: Draft | Approved | Built | Validated
Covers: FR-xx, NFR-xx

## Goal
<two sentences>

## Out of scope
- ...

## Acceptance criteria
- **AC-1** WHEN <trigger>, THE SYSTEM SHALL <observable result>.
- **AC-2** IF <unwanted condition>, THEN THE SYSTEM SHALL <result>.

## Assumptions
- <confirmed by the user on YYYY-MM-DD>

## Deviations
<filled by sdd-build when the spec proves wrong; empty at approval>
```

## Template: plan.md

```markdown
# NNN — Plan

## Files
- `path/file.go`: <responsibility>

## Design
<types, function signatures, data flow>

## Tests
- AC-1: `TestXxx` (unit) ...
- Fuzz: `FuzzXxx` when the code reads untrusted input

## Risks
- ...
```

## Template: tasks.md

```markdown
# NNN — Tasks

- [ ] T1 — <task> (AC-1) — test: `TestXxx`
- [ ] T2 — ...
```
