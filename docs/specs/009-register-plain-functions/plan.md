# 009 — Plan

## Files
- `internal/reflection/operation.go`: `operation` accepts the function form; `Operation`
  gains `Func bool`.
- `internal/reflection/operation_test.go`: `TestFuncOperation` (AC-2, AC-3, AC-4).
- `internal/execute/execute.go`: `call` reads `(T, error)` when `op.Func`.
- `internal/execute/execute_test.go`: `TestFuncCall` (AC-7, AC-8).
- `func_test.go` (root, package `flatql_test`): `TestFunctionForm` (AC-1, AC-5, AC-6)
  through `ServeHTTP`.
- `examples/hello/main.go`: the one-file API of the README.
- `readme_test.go` (root): `TestReadmeExample` (AC-9).
- `README.md`: quick start from `examples/hello/main.go`.
- `docs/syntax.md`: function form section (AC-10).

## Design

### reflection

```go
type Operation struct {
    ...
    Perform reflect.Value // bound Perform method, or the function itself
    Func    bool          // Perform returns (T, error) instead of O
}

const funcSignature = "func(context.Context, I) (T, error)"
```

`operation(name, useCase)`:
1. nil check as today, plus `v.Kind() == reflect.Func && v.IsNil()`.
2. A `Perform` method, when present, wins (AC-4): today's path, unchanged.
3. Otherwise, when `v.Kind() == reflect.Func`: `NumIn() == 2`, `In(0) == contextType`,
   `NumOut() == 2`, `Out(1) == errorType`, not variadic. An input struct with no name
   and fields is rejected (D-17). Returns `&Operation{Perform: v, Input: In(1),
   Func: true}` and `Out(0)` as the data type; `DataIndex` and `HasFailed` stay zero.
4. Otherwise: `"%s has no method Perform(context.Context, I) O and is not a
   func(context.Context, I) (T, error)"`. A function with a wrong shape reports
   `"%s is %s, want func(context.Context, I) (T, error)"` and names the Perform form
   too (AC-3).

`root` and `resolver` need no change: they take the data type and the input from
`operation`, so names, slots, `FBS()` tables and the batch checks are shared.

### execute

```go
res := op.Perform.Call([]reflect.Value{reflect.ValueOf(r.ctx), in})
if op.Func {
    if err, _ := res[1].Interface().(error); !isNil(err) {
        p := r.problem(err)
        return reflect.Value{}, 0, &p
    }
    d = res[0]          // status 200: no HTTPStatus for the function form
} else {
    out := res[0].Interface() // today's Failed / HTTPStatus / Data path
    ...
}
```

The copy into an addressable value, the panic recovery and the batch length check are
unchanged and apply to both forms.

### Example and README
`examples/hello/main.go` is the example (package `main`, built by `go vet ./...`).
`TestReadmeExample` reads `README.md`, takes the Go block after the line
`A whole API in one file:`, and compares it with the file byte for byte.

## Tests
- AC-1, AC-5, AC-6: `TestFunctionForm`: a function query and an equivalent `Perform`
  use case on two engines give equal `FBS()`; the function answers 200 with the
  selected fields, 404 for `flatql.NotFound`, and 200 for a nil `*flatql.Problem`
  returned as `error`.
- AC-2, AC-3, AC-4: `TestFuncOperation`: a batched field function registers; nil
  function, wrong parameters, wrong results, variadic and unnamed input each return an
  error naming both forms and leave the schema unchanged; a named func type with
  `Perform` registers through `Perform`.
- AC-7, AC-8: `TestFuncCall`: a batched function returning an error, and one returning
  a short slice, report an error for every parent; a panicking function gives a 500
  problem.
- AC-9: `TestReadmeExample`.
- AC-10: review of `docs/syntax.md` and `docs/requirements.md`.
- No new fuzz target: the function form reads no bytes; requests still go through
  `FuzzServeHTTP`.

## Build notes
- AC-7 lives in `TestBatchFailure` (`internal/execute/resolve_test.go`): three rows
  `fnBad`, `fnShort`, `fnPanics` run its per-parent checks for function resolvers, so
  the checks exist once. `TestFuncCall` covers the root function cases (data, problem,
  nil-pointer error, panic).
- `TestFuncOperationErrors` holds the AC-3 cases next to `TestFuncOperation`; every
  function-form error names both accepted forms, the nil function and the unnamed input
  included.
- The README's example uses `go run ./examples/hello`; it was also run against a
  hand-built FlatBuffers client: 200 with the data for ID 1, 404 for ID 2.

## Risks
- `examples/hello` is a package without tests; Go reports it at 0% coverage and its
  statements count in the total, a small drop.
- Function values have no type name in errors (`func(context.Context, ...)`), so
  registration errors name the operation, as today.
