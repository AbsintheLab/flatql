# 009 — Register plain functions

Status: Validated
Covers: FR-25, FR-11, NFR-03, D-17

## Goal
`Query`, `Mutation` and `Field` also accept a plain function,
`func(context.Context, I) (T, error)`, so an API fits in one file like a net/http
handler. The README's quick start becomes that one-file API, kept in
`examples/hello/main.go` and checked against the README by a test.

## Out of scope
- `func(context.Context, I) T` without an error, and any other function shape.
- Unnamed (anonymous struct) inputs for the function form.
- A success status (`HTTPStatus`) for the function form; the `Perform` form keeps it.
- Changes to the `Perform` form.

## Acceptance criteria

### Registration
- **AC-1** WHEN `e.Query` or `e.Mutation` receives a `func(context.Context, I) (T,
  error)` whose `I` is a named struct and whose `T` is a valid data type, THE SYSTEM
  SHALL register it, and `e.FBS()` SHALL list the operation with the same tables as
  an equivalent `Perform` use case.
- **AC-2** WHEN `e.Field("Parent.name", fn)` receives a `func(context.Context,
  []Parent) ([]T, error)`, THE SYSTEM SHALL register it as a batched field (FR-11).
- **AC-3** IF the function is nil, takes other parameters, returns other results, is
  variadic, or has an unnamed non-empty input, THEN registration SHALL return an error
  that names both accepted forms, and the schema SHALL stay unchanged.
- **AC-4** WHEN the value is a named function type that also has a `Perform` method,
  THE SYSTEM SHALL use `Perform`.

### Execution
- **AC-5** WHEN a registered function returns `(v, nil)`, THE SYSTEM SHALL encode the
  selected fields of `v` with status 200.
- **AC-6** WHEN it returns a non-nil error, THE SYSTEM SHALL report it as for
  `Failed()`: an RFC 9457 problem in `errors`, and the D-13 status (404 for
  `flatql.NotFound`). An error holding a nil pointer SHALL count as success.
- **AC-7** WHEN a batched field function returns an error, or a result whose length
  differs from the parents', THE SYSTEM SHALL report an error for every parent of that
  batch (FR-11).
- **AC-8** IF a function panics, THEN THE SYSTEM SHALL answer a 500 problem, as for a
  `Perform` use case.

### Documentation
- **AC-9** WHEN the README's quick start is compared with `examples/hello/main.go`, the
  code block SHALL equal the file, checked by a test. The example registers one query
  as a function, checks the registration error, and mounts the engine with
  `http.MaxBytesHandler`.
- **AC-10** WHEN the spec is done, `docs/syntax.md` SHALL describe the function form
  next to the `Perform` form, and `docs/requirements.md` SHALL hold D-17 and the
  amended FR-25.

## Assumptions
All confirmed by the user on 2026-12-21:
- Only `func(context.Context, I) (T, error)` (and `[]Parent` / `[]T` for fields).
- The input must be a named type; `struct{}` stays allowed for no arguments.
- No success status for the function form.
- `Perform` wins on a named function type that has both.
- The README example keeps the registration error check and `http.MaxBytesHandler`.
- `examples/hello/main.go` holds the example; a test keeps the README equal to it.
- One spec for `internal/reflection`, `internal/execute` and the docs: the executor
  change is a few lines.

## Deviations
