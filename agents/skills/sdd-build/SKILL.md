---
name: sdd-build
description: Build one approved flatQL spec task by task, test first, without drifting from the spec. Reads docs/specs/NNN-<slug>/ and implements tasks.md in order. Use for "sdd-build", "build spec NNN", "implement the tasks".
---

# sdd-build

Implement an `Approved` spec. The spec is the contract: code follows it, and when the
spec proves wrong the build stops instead of quietly diverging.

## Before starting

1. Read `CLAUDE.md`, `docs/requirements.md`, `docs/syntax.md` and the spec folder
   (`spec.md`, `plan.md`, `tasks.md`).
2. Refuse to start unless the spec status is `Approved`. Point the user to `sdd-plan`.
3. **Git gate.** `sdd-plan` created `feat/NNN-<slug>`. Switch to it if needed, and stop
   and ask the user when any check fails:
   - the branch `feat/NNN-<slug>` exists;
   - `git branch --no-merged main --list 'feat/*'` lists only this branch. Any other
     unmerged spec branch must be merged by the user first.
4. Check `go version`. The module needs Go 1.27; an older local Go downloads
   `go1.27.5` through the `toolchain` line when `GOTOOLCHAIN=auto`.

## Loop, per task in `tasks.md` order

1. **Red.** Write the test named in the task, derived from its acceptance criterion.
   Run it and see it fail for the expected reason.
2. **Green.** Write the minimum code that passes it, in the files named in `plan.md`.
3. **Check.** Run `gofmt -l .`, `go vet ./...` and `go test -race ./...`. All clean.
4. **Mark.** Tick the task `[x]` in `tasks.md`.

## When the spec is wrong

A roadblock, a contradiction, or a criterion that cannot be met as written:

1. Stop coding.
2. Record it under `## Deviations` in `spec.md`: what failed, why, the options.
3. Ask the user. Change the spec only after the user agrees, then continue.

Never patch around the spec silently. Spec drift is a bug.

## Code rules

- Public API exactly as in `docs/syntax.md`; nothing extra is exported.
- Imports only the standard library, `github.com/google/flatbuffers` and
  `github.com/valyala/fasthttp` (NFR-02). Never Gin or Fiber outside `examples/`.
- No panic on untrusted input; bounds-check every buffer read (FR-20, NFR-08).
- Reflection only at registration; the request path reuses cached plans (NFR-03).
- Code that reads untrusted bytes gets a `FuzzXxx` test.
- Comments explain why, in English.

## Finish

1. All tasks ticked and all checks clean.
2. Set the spec status to `Built`.
3. Tell the user the next steps, in order: run `sdd-validate`; on PASS, commit, push,
   open the pull request and merge it into `main`. The next `sdd-build` refuses to start
   until `feat/NNN-<slug>` is merged.
4. Never commit, push, open or merge a pull request. The user is the sole author and
   does all of it.
