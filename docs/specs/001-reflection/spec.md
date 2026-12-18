# 001 — Reflection

Status: Validated
Covers: FR-01, FR-02, FR-03, FR-04, FR-25, NFR-03, NFR-08

## Goal
`internal/reflection` analyzes Go types and use cases once, at registration, and caches
a plan per type: field names, slot IDs, FlatBuffers types and optionality. It keeps the
schema registry (queries, mutations, fields) and rejects invalid registrations with
clear errors, never panics.

## Out of scope
- Encoding and decoding buffers (002), request documents (003), execution (004).
- The public `Engine` API, `Config` and handlers (005).
- `.fbs` text generation and the compatibility lock file (006).
- Behavior of `nil` elements in `[]*T` at request time (004).

## Acceptance criteria

### Type mapping
- **AC-1** WHEN a struct type is analyzed, THE SYSTEM SHALL return a plan with one entry
  per exported, non-excluded field, holding its name, slot ID, FlatBuffers type and
  optionality.
- **AC-2** WHEN a field is `bool`, `int8`, `int16`, `int32`, `int64`, `uint8`, `uint16`,
  `uint32`, `uint64`, `float32` or `float64`, THE SYSTEM SHALL map it to `bool`, `byte`,
  `short`, `int`, `long`, `ubyte`, `ushort`, `uint`, `ulong`, `float` or `double`;
  `int` SHALL map to `long` and `uint` to `ulong`.
- **AC-3** WHEN a field is `string`, THE SYSTEM SHALL map it to `string`; WHEN it is
  `[]byte`, to `[ubyte]`.
- **AC-4** WHEN a field type implements both `encoding.TextMarshaler` and
  `encoding.TextUnmarshaler` (on the value or its pointer), THE SYSTEM SHALL map it to
  `string`, ahead of every kind-based rule.
- **AC-5** WHEN a field is `[]T`, THE SYSTEM SHALL map it to a vector of `T`; WHEN it is
  `[N]T`, to a vector of `T` with fixed length `N`; WHEN it is `[]*T`, to a vector of
  `T` with nullable elements.
- **AC-6** WHEN a field is `*T`, THE SYSTEM SHALL mark it optional.
- **AC-7** WHEN a field is a named struct, THE SYSTEM SHALL map it to a table reference
  to that struct's plan.
- **AC-8** WHEN a field is `File`, THE SYSTEM SHALL map it to the built-in table
  `File { name: string, contentType: string, data: [ubyte] }`.
- **AC-9** IF a field's type is `map`, `interface`, `func`, `chan`, `complex64`,
  `complex128`, `uintptr`, `unsafe.Pointer` or `[][]T`, THEN THE SYSTEM SHALL return an
  error naming the field path (for example `User.Meta`) and the kind.
- **AC-10** IF a schema type has an embedded field, THEN THE SYSTEM SHALL return an
  error naming the field path.
- **AC-11** IF a struct used in the schema is unnamed or is a generic instantiation,
  THEN THE SYSTEM SHALL return an error naming the field path.

### Types graph
- **AC-12** WHEN types reference each other recursively, THE SYSTEM SHALL analyze each
  type exactly once and return the same plan pointer for the same `reflect.Type`.
- **AC-13** IF two distinct types share the same Go type name, THEN THE SYSTEM SHALL
  return an error naming both package paths.

### Names
- **AC-14** WHEN a field has no tag name, THE SYSTEM SHALL name it in lowerCamel case:
  `ID` → `id`, `UserID` → `userID`, `HTTPStatus` → `httpStatus`, `Name` → `name`.
- **AC-15** WHEN a field has `flatql:"-"` or is unexported, THE SYSTEM SHALL exclude it.
- **AC-16** IF a name does not match `[_A-Za-z][_0-9A-Za-z]*`, THEN THE SYSTEM SHALL
  return an error naming the field.
- **AC-17** IF two fields of one type resolve to the same name, THEN THE SYSTEM SHALL
  return an error naming both fields.

### Slot IDs
- **AC-18** WHEN a field has no `id=N`, THE SYSTEM SHALL give it its position among the
  included fields of the type, starting at 0.
- **AC-19** WHEN a field has `id=N`, THE SYSTEM SHALL use `N`; gaps are allowed.
- **AC-20** IF two fields of one type resolve to the same slot ID, THEN THE SYSTEM SHALL
  return an error naming both fields (FR-02).
- **AC-21** IF `id=N` is not an integer in `0..32764`, or the tag has an unknown option,
  THEN THE SYSTEM SHALL return an error naming the field.

### Use cases
- **AC-22** WHEN a value with `Perform(context.Context, I) O` is registered as a query
  or mutation, where `I` is a struct (possibly empty) and `O` has a field `Data`, THE
  SYSTEM SHALL record the operation name, the input plan, the `Data` type and whether
  `O` has `Failed() error`.
- **AC-23** IF the value is nil (including a typed nil pointer) or has no `Perform` method with exactly one
  `context.Context` parameter, one input parameter and one result, THEN THE SYSTEM
  SHALL return an error stating the expected signature.
- **AC-24** IF `Perform` exists only on the pointer receiver and a value was passed,
  THEN THE SYSTEM SHALL return an error that says to pass a pointer.
- **AC-25** IF `O` has no `Data` field, or a query/mutation `I` is not a struct, THEN
  THE SYSTEM SHALL return an error naming the operation.
- **AC-26** IF `O` has a method `Failed` that is not `func() error`, or has it only on
  the pointer receiver, THEN THE SYSTEM SHALL return an error naming the operation.
- **AC-27** IF a query name, or a mutation name, is registered twice or is not a valid
  name, THEN THE SYSTEM SHALL return an error. A query and a mutation MAY share a name.

### Field resolvers
- **AC-28** WHEN a value is registered as field `"Parent.field"` with `I = []P`, where
  `P` is the analyzed type named `Parent`, and `Data` is a slice, THE SYSTEM SHALL add
  `field` to `Parent`'s plan with the element type of `Data` as its type.
- **AC-29** WHEN a resolver field is added, THE SYSTEM SHALL give it the slot ID after
  the highest slot ID already in the parent's plan.
- **AC-30** IF the field name has no single dot, the parent type is unknown, `I` is not
  exactly `[]P` (for example `[]*P`), `Data` is not a slice, or the field name collides
  with an existing field of the parent, THEN THE SYSTEM SHALL return an error naming
  the field.

### Robustness
- **AC-31** WHEN the same type is analyzed again, THE SYSTEM SHALL return the cached
  plan without re-analyzing it (NFR-03).
- **AC-32** IF any registration input is invalid, THEN THE SYSTEM SHALL return an error
  and SHALL NOT panic.

## Assumptions
- Type mapping, lowerCamel names, slot ID rules, rejection of embedded fields, optional
  `Failed`, input contracts, Go type names and the pointer-receiver hint: confirmed by
  the user on 2026-12-18.
- `File` is defined in `internal/reflection`; the root package re-exports it as
  `type File = reflection.File`: confirmed by the user on 2026-12-18.
- AC-29 (resolver field slot IDs follow the highest slot ID, in registration order):
  confirmed by the user on 2026-12-18. Reordering registrations changes IDs;
  `flatqltest.AssertCompatible` (006) detects it.

## Deviations
