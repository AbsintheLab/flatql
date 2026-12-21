# 009 — Validation

Date: 2026-12-21
Result: PASS

| Criterion | Test | Result |
|-----------|------|--------|
| AC-1 | `TestFunctionForm` (function and `Perform` engines give equal `FBS()`); `TestFuncOperation` (query and mutation register, input plan, optional data) | PASS |
| AC-2 | `TestFuncOperation/batched_field` | PASS |
| AC-3 | `TestFuncOperationErrors` (nil, no context, one parameter, one result, no error, variadic, unnamed input, no Perform; both forms named; schema unchanged) | PASS |
| AC-4 | `TestFuncOperation/Perform_wins` | PASS |
| AC-5 | `TestFunctionForm` (ID 1: 200 and the selected name) | PASS |
| AC-6 | `TestFunctionForm` (ID 2: 404; ID 3: nil `*flatql.Problem` is 200); `TestFuncCall` (404 problem in `errors`, typed nil is success) | PASS |
| AC-7 | `TestBatchFailure` rows `fnBad` (410 per parent), `fnShort` (500 per parent), `fnPanics` (500 per parent) | PASS |
| AC-8 | `TestFuncCall` (`fnBoom`: 500, `panic: kaboom` in dev mode) | PASS |
| AC-9 | `TestReadmeExample`; `examples/hello/main.go` checks the registration error and uses `http.MaxBytesHandler` | PASS |
| AC-10 | `docs/syntax.md` (Principle, §3, Function form, §5); `docs/requirements.md` (FR-25, D-17) | PASS |

## Code smells
- Blocking: none
- Warnings:
  - `internal/execute/execute.go:126-129` and `:133-136` — the same three lines
    (`p := r.problem(err)`, return) in both branches of `call`; computing the error per
    form and checking it once would remove the copy.
  - `README.md` quick start — the `Perform` form illustration uses placeholder
    packages (`users_usecases`), as `docs/syntax.md` does.
  - Pre-existing, outside the diff: `internal/reflection/operation_test.go:188` and
    `:263` discard the error of `Analyze` (`u, _ :=`).
- Not counted: `internal/execute/execute.go:126` discards the `ok` of a type
  assertion; `panic` calls in `internal/execute/helpers_test.go` are fixtures that test
  recovery.

## Gates
- gofmt -l .: PASS (no output)
- go vet ./... and go vet -tags load ./...: PASS
- staticcheck ./... and -tags load (v0.8.2): PASS
- go test -race ./...: PASS
- coverage: 96.8% (PASS); `call`, `operation`, `function` 100%;
  `examples/hello` 0% (no tests, as planned)
- fuzz: no new target (the function form reads no bytes); `FuzzServeHTTP` 30 s as a
  regression: PASS
- Dependencies: no Gin or Fiber (NFR-02)
- Drift: no exported identifier added to the public packages; `Operation.Func` is in
  `internal/reflection`. `docs/syntax.md` documents the function form. No open
  deviations.
- Tasks: 6/6 ticked
- Manual: `examples/hello` served a hand-built FlatBuffers client: ID 1 gave 200 with
  `{id:1 name:Ana}`, ID 2 gave 404.

## Findings
- none

## History
- 2026-12-21, first run: PASS.
