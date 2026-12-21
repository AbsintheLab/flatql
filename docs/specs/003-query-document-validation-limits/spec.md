# 003 — Query document, validation and limits

Status: Validated
Covers: FR-05, FR-06 (operation type), FR-07, FR-08 (parsing), FR-13, FR-20, FR-21,
FR-22, NFR-03, NFR-06, NFR-08

## Goal
`internal/request` reads the binary request body, resolves every selection against the
schema by ID or name, expands fragments, enforces query limits and caches each
validated document in a bounded LRU keyed by its bytes. Per request it only binds
variables: it decodes root field inputs, applies `@include`/`@skip`, merges duplicate
fields and hands 004 ready-to-run operations.

## Out of scope
- Running use cases, mutation ordering, memoization, building errors from `Failed()`
  (004).
- Mapping request errors to RFC 9457 problems and HTTP statuses, `Config` defaults,
  the dev JSON fallback, the browser-key note of FR-22 (005).
- Introspection (FR-09), `.fbs` text generation (006).
- Literal arguments and literal directive values inside the document.
- Aliases, unions, interfaces, inline fragments, type conditions.

## Wire schema (library-owned)

```
table Request   { operations: [Operation] (0); }             // buffer root
table Operation { document: [ubyte] (0);                      // nested buffer, root Document
                  variables: [Variable] (1);
                  signature: [ubyte] (2); }                   // HMAC-SHA256(key, document)
table Variable  { name: string (0);
                  input: [ubyte] (1);                         // nested buffer, root = an input table
                  bool: bool (2); }                           // value for @include / @skip
table Document  { mutation: bool (0); selections: [Selection] (1); fragments: [Fragment] (2); }
table Selection { id: ushort = null (0); name: string (1);    // a field reference
                  fragment: string (2);                       // or a fragment spread
                  arguments: string (3);                      // variable name; root fields only
                  include: string (4); skip: string (5);      // boolean variable names
                  selections: [Selection] (6); }
table Fragment  { name: string (0); selections: [Selection] (1); }
```

The document bytes are the plan cache key and the HMAC input. Variables live outside
the document, so a document with new variable values still hits the cache.

## Acceptance criteria

### Request
- **AC-1** WHEN a body holding a valid `Request` is parsed, THE SYSTEM SHALL return one
  result per operation, in request order (FR-08).
- **AC-2** IF the body is not a valid `Request` buffer, THEN THE SYSTEM SHALL return a
  request-level error and no operation results (FR-20).
- **AC-3** IF a request has no operations or more than `MaxBatch` operations, THEN THE
  SYSTEM SHALL return a request-level error (FR-21).
- **AC-4** IF one operation is invalid, THEN THE SYSTEM SHALL return an error for that
  operation only; the results of the other operations SHALL be unaffected.
- **AC-5** IF a document is not a valid `Document` buffer, or has no selections, THEN
  THE SYSTEM SHALL return an operation error.

### Operation type
- **AC-6** WHEN `mutation` is true, THE SYSTEM SHALL resolve root fields against the
  registered mutations, otherwise against the registered queries, and SHALL return
  the operation type and the root fields in document order (FR-06).

### Field references
- **AC-7** WHEN a selection has `id`, THE SYSTEM SHALL resolve it by slot ID
  (`Operation.ID` at the root, `Field.ID` below); WHEN it has `name`, by name (FR-05).
- **AC-8** IF a selection sets none, or more than one, of `id`, `name` and `fragment`,
  THEN THE SYSTEM SHALL return an error naming its path.
- **AC-9** WHILE the mode is `RefsIDs`, IF a selection uses `name`, THEN THE SYSTEM
  SHALL return an error; WHILE the mode is `RefsNames`, IF it uses `id`, THEN THE
  SYSTEM SHALL return an error. `RefsBoth` accepts both.
- **AC-10** IF a reference matches no field of its parent type, or no registered root
  operation, THEN THE SYSTEM SHALL return an error naming the path and the reference,
  with no suggested names.

### Selection shape
- **AC-11** IF a leaf field (scalar, string, text type, vector of scalars or strings)
  has child selections, or a table field or vector of tables (resolver fields
  included) has none, THEN THE SYSTEM SHALL return an error naming the path.
- **AC-12** WHEN a field is selected more than once under the same parent, directly or
  through fragments, THE SYSTEM SHALL return it once, with its child selections
  merged recursively.
- **AC-12a** IF the same root field is selected more than once with different
  `arguments`, THEN THE SYSTEM SHALL return an error naming the field: without aliases
  the results cannot be told apart.

### Arguments and variables
- **AC-13** WHEN a root field names a variable in `arguments`, THE SYSTEM SHALL decode
  that variable's `input` with the operation's input plan and return it as the
  field's input; WHEN it has no `arguments`, THE SYSTEM SHALL return the zero input.
- **AC-14** IF `arguments` is set on a non-root selection, on a fragment spread, or on
  a root field whose input has no fields, THEN THE SYSTEM SHALL return an error naming
  the path.
- **AC-15** IF a selection names a variable that the operation does not carry, or two
  variables share a name, THEN THE SYSTEM SHALL return an error naming the variable.
- **AC-16** IF a variable's `input` fails to decode, THEN THE SYSTEM SHALL return an
  error naming the root field and the decoding failure.
- **AC-17** WHEN a variable is never referenced, THE SYSTEM SHALL ignore it.

### Fragments
- **AC-18** WHEN a selection spreads a fragment, THE SYSTEM SHALL replace it with the
  fragment's selections, resolved against the type where it is spread (FR-07).
- **AC-19** IF a spread names an unknown fragment, two fragments share a name, or
  fragments spread each other in a cycle, THEN THE SYSTEM SHALL return an error naming
  the fragment.
- **AC-20** WHEN a fragment is never spread, THE SYSTEM SHALL ignore it.

### Directives
- **AC-21** WHEN a field or spread has `include` naming a variable whose `bool` is
  false, or `skip` naming one whose `bool` is true, THE SYSTEM SHALL drop that
  selection; with both, it SHALL keep it only if `include` is true and `skip` is false
  (FR-07).
- **AC-22** WHEN directives drop every child of a field, THE SYSTEM SHALL keep the
  field with an empty selection.

### Limits
- **AC-23** IF the expanded selections nest deeper than `MaxDepth`, a root field being
  depth 1, THEN THE SYSTEM SHALL return an operation error (FR-21).
- **AC-24** IF an operation's expanded selections, counted before merging and before
  directives, exceed `MaxSelections`, THEN THE SYSTEM SHALL return an operation error,
  stopping the expansion as soon as the count passes the limit (FR-21, NFR-08).
- **AC-25** IF `MaxDepth` is not in `1..30`, or `MaxSelections`, `MaxBatch` or the cache
  size is below 1, THEN creating the parser SHALL return an error.

### Plan cache
- **AC-26** WHEN the same document bytes arrive again, THE SYSTEM SHALL reuse the
  cached validated document without decoding or validating it, and SHALL still bind
  that request's variables (FR-13).
- **AC-27** WHEN the cache is full and a new document is validated, THE SYSTEM SHALL
  evict the least recently used document.
- **AC-28** IF a document fails validation, THEN THE SYSTEM SHALL NOT cache it.
- **AC-29** WHEN requests are parsed concurrently, THE SYSTEM SHALL return correct
  results with no data race.

### Signing
- **AC-30** WHILE an HMAC key is set, IF an operation's `signature` is absent or is not
  HMAC-SHA256(key, document), THEN THE SYSTEM SHALL return an operation error, checked
  before the cache lookup and compared in constant time (FR-22).
- **AC-31** WHILE no HMAC key is set, THE SYSTEM SHALL ignore `signature`.

### Robustness
- **AC-32** WHEN an operation error is returned, THE SYSTEM SHALL return it as an error
  value that carries the selection path as a list of names.
- **AC-33** WHEN any byte sequence is parsed, THE SYSTEM SHALL NOT panic (fuzz test,
  NFR-06, NFR-08).
- **AC-34** WHEN the parser is created, THE SYSTEM SHALL analyze the request schema
  types once; parsing SHALL NOT analyze types (NFR-03).

## Assumptions
All confirmed by the user on 2026-12-21 (AC-12a and counting spreads in AC-24 included):
- Arguments come only from variables: a root field's variable carries its whole input
  table. There are no literal arguments in the document.
- `@include`/`@skip` reference boolean variables only.
- Fragments have no type condition; the spread location sets the type.
- Unknown, duplicate or cyclic fragments, and missing or duplicate variables, are
  errors. Unused fragments and variables are ignored.
- Each operation of a batch is validated on its own. Only a malformed outer buffer or
  `MaxBatch` rejects the whole request.
- Limits: depth counts the root field as 1; `MaxSelections` is per operation and counts
  the expanded tree before merging and directives; defaults are depth 10, 500
  selections, batch 10, cache 1024 (resolved by 005).
- Exactly one of `id`, `name` and `fragment` per selection; the mode rejects the other
  reference kind.
- The signature covers the document only, is checked on every request before the cache
  lookup, and is ignored when no key is set.
- Error details carry no name suggestions. 004 and 005 map them to 400.
- The schema is frozen before the first request; 005 enforces it.
- The cache key is `sha256(document)`, so a crafted collision cannot poison a cached
  plan.
- `MaxDepth` is capped at 30: the `wire` decoder allows depth 64 and each selection
  level costs a table and a vector.
- The request schema types are Go structs read with `wire.Decode`, which supplies
  bounds checks, the depth and object limits, UTF-8 checks and unknown-slot errors.

## Deviations
