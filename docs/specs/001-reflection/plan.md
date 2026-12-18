# 001 — Plan

## Files
- `internal/reflection/plan.go`: `Kind`, `Type`, `Field`, `Plan`.
- `internal/reflection/analyze.go`: `Schema`, `New`, `Analyze`, type mapping, tag
  parsing, slot IDs, rollback.
- `internal/reflection/names.go`: `lowerCamel`, `validName`.
- `internal/reflection/operation.go`: `Operation`, `AddQuery`, `AddMutation`,
  `AddField`, `Perform` signature checks.
- `internal/reflection/file.go`: `File`.
- Tests: `names_test.go`, `analyze_test.go`, `operation_test.go` in the same package.

Only the standard library is imported (`reflect`, `context`, `encoding`, `strconv`,
`strings`, `fmt`, `errors`).

## Design

```go
type Kind uint8 // KindBool, KindByte, KindShort, KindInt, KindLong, KindUByte,
                // KindUShort, KindUInt, KindULong, KindFloat, KindDouble,
                // KindString, KindVector, KindTable

type Type struct {
    Kind     Kind
    Elem     *Type        // KindVector: element type
    Table    *Plan        // KindTable
    FixedLen int          // [N]T: N; 0 otherwise
    Nullable bool         // KindVector of []*T: elements may be nil
    Text     bool         // encoded through MarshalText/UnmarshalText
    Go       reflect.Type
}

type Field struct {
    Name     string
    ID       uint16
    Type     Type
    Optional bool         // *T
    Index    []int        // struct field index; nil for resolver fields
    Resolver *Operation   // set for resolver fields only
}

type Plan struct {
    Name   string
    Go     reflect.Type
    Fields []Field        // declaration order, then resolver fields
}

type Operation struct {
    Name      string
    Perform   reflect.Value // bound method
    Input     reflect.Type
    InputPlan *Plan         // nil for an unnamed empty struct{} input
    Data      Type          // field resolvers: the element type of Data
    DataOptional bool       // Data (or its element) is *T
    DataIndex []int
    HasFailed bool
}

type Schema struct {
    Queries   map[string]*Operation
    Mutations map[string]*Operation
    plans     map[reflect.Type]*Plan
    names     map[string]reflect.Type
}

func New() *Schema
func (s *Schema) Analyze(t reflect.Type) (*Plan, error)
func (s *Schema) AddQuery(name string, useCase any) error
func (s *Schema) AddMutation(name string, useCase any) error
func (s *Schema) AddField(path string, useCase any) error
```

### Type mapping order (first match wins)
1. `*T`: analyze `T`, set `Optional`. `**T` is rejected. Unwrapped first so
   `*time.Time` stays optional.
2. Implements `TextMarshaler` and `TextUnmarshaler` (value or pointer): `KindString`,
   `Text: true`, ahead of every kind rule (AC-4).
3. Scalars by `reflect.Kind` (AC-2), `string`.
4. `[]T` / `[N]T`: `KindVector`; element `*T` sets `Nullable`; element vector rejected
   (`[][]T`). `[]byte` falls out of this rule as `[ubyte]` with no special case.
5. Named, non-generic struct: `KindTable` through `Analyze`.
6. Anything else: error with the field path.

### Analyze
- The plan is stored in `plans` **before** its fields are analyzed, so recursive
  types find it and stop (AC-12).
- Every type added during one top-level call is recorded; on any error they are all
  removed from `plans` and `names`, so a failed registration leaves no state.
- Fields: skip unexported and `flatql:"-"`, then reject embedded, then parse the tag
  `name,id=N`. Names default to `lowerCamel`; IDs default to the position among
  included fields. Duplicate names or IDs are checked with local maps.

### Operations
- `reflect.ValueOf(useCase)`: invalid or typed nil pointer is an error.
- `Perform` missing on the value but present on `reflect.PointerTo(T)`: the
  "pass a pointer" error.
- Signature: `NumIn == 2`, `In(0) == context.Context`, `NumOut == 1`.
- `O` must be a struct with a `Data` field; `Failed` is looked up on `O` and on
  `*O` to tell "missing" (allowed) from "pointer receiver" or "wrong signature"
  (rejected).
- `AddField("Parent.field")`: `I` must be `[]P` with `P` named `Parent`; `P` is
  analyzed from `I`, so registration order between queries and fields does not matter.
  All checks run before the parent plan is touched; the new field gets
  `max(ID)+1`, and exceeding 32764 is an error.

### Concurrency
Registration happens at startup on one goroutine. After it, the schema is read-only
and safe for concurrent reads; `Schema` is not safe for concurrent writes.

## Tests
- AC-1, AC-2, AC-3: `TestAnalyzeScalars` (table test over every kind).
- AC-4: `TestAnalyzeTextTypes` (`time.Time` and a local `[16]byte` type with text
  methods).
- AC-5, AC-6: `TestAnalyzeVectors`, `TestAnalyzeOptional`.
- AC-7, AC-8: `TestAnalyzeNestedTable`, `TestAnalyzeFile`.
- AC-9, AC-10, AC-11: `TestAnalyzeRejects` (table test, asserts the field path in the
  error).
- AC-12, AC-31: `TestAnalyzeRecursive`, `TestAnalyzeCached` (same pointer).
- AC-13: `TestAnalyzeNameCollision` (a type declared inside the test function has the
  same name as a package-level one but a different `reflect.Type`).
- AC-14, AC-16: `TestLowerCamel`, `TestValidName`.
- AC-15, AC-17: `TestAnalyzeExclusion`, `TestAnalyzeDuplicateNames`.
- AC-18 to AC-21: `TestSlotIDs`, `TestSlotIDErrors`.
- AC-22 to AC-26: `TestAddOperation`, `TestAddOperationErrors`.
- AC-27: `TestOperationNames`.
- AC-28 to AC-30: `TestAddField`, `TestAddFieldErrors`.
- AC-32: `TestFailedAnalysisLeavesNoState`, and every error test also asserts no panic.
- No fuzz test: this package reads developer code, not untrusted input.

## Risks
- `lowerCamel` turns `IDs` into `iDs`; the tag override covers it.
- A user type named `File` collides with the built-in `File` (AC-13 error); renaming
  or the tag is the way out.
- The root `type File = reflection.File` alias lands with 005, which owns the root
  package.
