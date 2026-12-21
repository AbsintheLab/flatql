## Summary
`Query`, `Mutation` and `Field` now also accept a plain function,
`func(context.Context, I) (T, error)`, so a flatQL API fits in one file like a net/http
handler (D-17). The README's quick start is that one-file API, kept in
`examples/hello/main.go` and checked against the README by a test. Existing `Perform`
use cases register unchanged.

## Spec
- Spec: `docs/specs/009-register-plain-functions/spec.md`
- Covers: FR-25, FR-11, NFR-03, D-17
- Validation: `docs/specs/009-register-plain-functions/validation.md`

## Changes
- `internal/reflection/operation.go`: `operation` accepts the function form when there is no `Perform` method; `Operation.Func`; errors name both accepted forms.
- `internal/execute/execute.go`: `call` reads `(T, error)` for the function form; copy, panic recovery and batch checks are shared with the `Perform` form.
- `internal/reflection/operation_test.go`: `TestFuncOperation`, `TestFuncOperationErrors`.
- `internal/execute/helpers_test.go`, `execute_test.go`, `resolve_test.go`: function-form fixture cases, `TestFuncCall`, three function rows in `TestBatchFailure`.
- `func_test.go`: `TestFunctionForm`, end to end through `ServeHTTP` against an equivalent `Perform` use case.
- `examples/hello/main.go`: the one-file API.
- `readme_test.go`: `TestReadmeExample`, README quick start equal to the example file.
- `README.md`: quick start with the function form, then the `Perform` form.
- `docs/syntax.md`: function form section and its batched field shape.
- `docs/requirements.md`: FR-25 amended, D-17.

## Design decisions
- One function shape, `func(ctx, I) (T, error)`; `func(ctx, I) T` and other shapes are rejected.
- The input must be a named struct (or `struct{}`): `FBS()` names the input table after it.
- No success status for the function form; `HTTPStatus()` stays on the `Perform` form.
- A `Perform` method wins on a named function type that has both, so existing behavior never changes.
- The function form reuses `root` and `resolver` unchanged, so names, slots, `FBS()` tables and batch checks are the same for both forms; reflection still runs only at registration (NFR-03).
- The README example keeps the registration error check and `http.MaxBytesHandler`, as the Security notes ask.

## Deviations and fixes
- No spec deviations.
- Plan: AC-7 is proven by three function rows in `TestBatchFailure` instead of `TestFuncCall`, so the per-parent checks exist once.
- Plan: every function-form error names both forms, the nil function and the unnamed input included, as AC-3 reads.
- First validation: PASS.

## Acceptance criteria
10/10 PASS. The table is in validation.md.

## Quality gates
| Gate | Result |
|------|--------|
| gofmt | PASS |
| go vet (with and without `-tags load`) | PASS |
| staticcheck (with and without `-tags load`) | PASS (v0.8.2) |
| go test -race | PASS |
| coverage | 96.8% |
| fuzz | No new target (no new byte reading); `FuzzServeHTTP` 30 s regression PASS |
| Gin/Fiber dependencies | none |

## How to review
- Start with `examples/hello/main.go` and the README quick start, then `internal/reflection/operation.go` (`function`) and `internal/execute/execute.go` (`call`).
- `go test -race ./...`
- `go run ./examples/hello`

## Risks and follow-ups
- `examples/hello` has no tests and counts at 0% coverage.
- Clients still build FlatBuffers requests by hand or from `e.FBS()`; there is no `curl`-friendly way to try the example.
- Warnings left open: the duplicated problem return in `call`; placeholder packages in the README's `Perform` illustration; pre-existing discarded `Analyze` errors in `internal/reflection/operation_test.go:188` and `:263`.
