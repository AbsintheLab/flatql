# 002 — FlatBuffers wire encode and decode

Status: Validated
Covers: FR-03, FR-04, FR-10, FR-15, FR-16 (wire format), FR-20, NFR-03, NFR-06, NFR-08

## Goal
`internal/wire` turns Go values into FlatBuffers using the 001 plans, writing only the
selected fields plus the `Batch`/`Response`/`Error` envelope. It decodes input
arguments from untrusted bytes with a bounds-checked reader that returns errors and
never panics.

## Out of scope
- The request document, selections parsing, validation and query limits (003).
- Running use cases, building errors from `Failed()`, memoization (004).
- HTTP handling and the dev JSON fallback (005).
- `.fbs` text generation (006).

## Wire schema (library-owned)

```
table Error    { type: string (0); title: string (1); status: int (2);
                 detail: string (3); instance: string (4); path: [string] (5); }
table Response { data: <root table> (0); errors: [Error] (1); }
table Batch    { responses: [Response] (0); }   // always the buffer root
```

The root table of `data` has one slot per root field, at that operation's `ID`.

## Acceptance criteria

### Root slot IDs
- **AC-1** WHEN queries or mutations are registered, THE SYSTEM SHALL set
  `Operation.ID` to the registration order within its root type, starting at 0;
  query and mutation IDs are independent.

### Encoding
- **AC-2** WHEN a value is encoded with a selection, THE SYSTEM SHALL write exactly the
  selected fields; unselected fields SHALL be absent from the table (FR-10).
- **AC-3** WHEN a selected field is a scalar, THE SYSTEM SHALL write it with the width
  of its kind, readable by the official `flatbuffers` Go `Table` API.
- **AC-4** WHEN a selected field is a string, a text type (through `MarshalText`) or
  `[]byte`, THE SYSTEM SHALL write a string or a `[ubyte]` vector.
- **AC-5** WHEN a selected field is a vector of scalars, strings or tables, or a fixed
  array, THE SYSTEM SHALL write a vector with one element per Go element.
- **AC-6** WHEN a selected field is a nested table, THE SYSTEM SHALL write only the
  sub-fields selected under it.
- **AC-7** WHEN an optional `*T` field is nil, THE SYSTEM SHALL leave it absent; WHEN it
  is non-nil, THE SYSTEM SHALL write it even if the value equals the default.
- **AC-8** WHEN a required scalar field holds its default value, THE SYSTEM MAY omit it,
  and a reader SHALL still get the default.
- **AC-9** WHEN a selected field is a resolver field, THE SYSTEM SHALL take its value
  from the supplied lookup function; IF the lookup fails, THEN encoding SHALL return
  that error with the field path.
- **AC-10** IF a `[]*T` element is nil, or `MarshalText` fails, THEN encoding SHALL
  return an error naming the path (for example `users.2`).
- **AC-11** WHEN encodes run one after another or concurrently, THE SYSTEM SHALL return
  independent byte slices: a later encode never changes an earlier result, while
  builders are reused from a pool (NFR-03).

### Envelope
- **AC-12** WHEN responses are encoded, THE SYSTEM SHALL make `Batch` the buffer root,
  with one `Response` per operation in request order, also for a single operation.
- **AC-13** WHEN a response has data, THE SYSTEM SHALL write `data` as a table with each
  selected root field at its `Operation.ID`.
- **AC-14** WHEN a response has errors, THE SYSTEM SHALL write each with `type`, `title`,
  `status`, `detail`, `instance` and `path`, list indices written as decimal strings.
- **AC-15** WHEN a response has no errors, THE SYSTEM SHALL leave `errors` absent; WHEN
  it has no data, THE SYSTEM SHALL leave `data` absent.

### Decoding
- **AC-16** WHEN a valid table is decoded with a plan, THE SYSTEM SHALL return the Go
  value with every present field set: scalars, strings, text types (through
  `UnmarshalText`), vectors, fixed arrays, nested tables, `File`, optional pointers and
  `[]*T`.
- **AC-17** WHEN a field is absent, THE SYSTEM SHALL leave its zero value; an absent
  optional field SHALL be nil.
- **AC-18** WHEN a value with every field selected is encoded and then decoded with the
  same plan, THE SYSTEM SHALL return a value equal to the original.
- **AC-19** IF a root offset, table, vtable, vector or string points outside the buffer,
  THEN decoding SHALL return an error.
- **AC-20** IF decoding nests deeper than 64 levels, including through offset cycles,
  THEN decoding SHALL return an error.
- **AC-21** IF decoding produces more than 100,000 objects (tables, and elements of
  string and table vectors), THEN decoding SHALL return an error, checked before the
  vector is allocated. Scalar vector elements, `[]byte` included, are not counted:
  AC-22 already bounds them by the buffer size (DEV-1).
- **AC-22** IF a vector's declared length needs more bytes than remain in the buffer,
  THEN decoding SHALL return an error before allocating it.
- **AC-23** IF a string has no null terminator or is not valid UTF-8, THEN decoding
  SHALL return an error.
- **AC-24** IF a fixed array arrives with a length other than `N`, THEN decoding SHALL
  return an error naming the field.
- **AC-25** IF a table holds a value in a slot that is not in the plan, THEN decoding
  SHALL return an error naming the slot ID.
- **AC-26** IF `UnmarshalText` fails, THEN decoding SHALL return an error naming the
  field.
- **AC-27** WHEN any byte sequence is decoded, THE SYSTEM SHALL NOT panic (fuzz test,
  NFR-06, NFR-08).

## Assumptions
All confirmed by the user on 2026-12-18:
- The envelope wire format belongs here; building errors from `Failed()` is 004.
- Resolver field values come from a lookup function that 004 implements.
- Root slot IDs follow registration order, stored as `Operation.ID` in
  `internal/reflection`.
- Decode limits: depth 64, 100,000 objects per request, internal constants in v1.
- Absent input fields decode to zero values; only pointers distinguish nil.
- A value in an unknown slot is an error, like GraphQL's unknown argument.
- Strings must be null-terminated and valid UTF-8.
- A nil `[]*T` element is an encoding error; 004 turns it into an `errors[]` entry.
- The response root is always `Batch`, even for one operation.
- `Error.path` is `[string]` with list indices in decimal.
- Required fields equal to the default may be omitted; non-nil optional fields are
  always written.
- Encoding uses `github.com/google/flatbuffers` `Builder`; decoding uses an own
  bounds-checked reader, because the Go runtime (v26.12.11) has no verifier and its
  `Table` reads do not check bounds.

## Deviations

- **DEV-1 (resolved 2026-12-18, option a): AC-21 conflicts with FR-04.** AC-21 counts every vector
  element against the 100,000-object budget. A 1 MB upload (`File.Data`, a `[ubyte]`
  vector) has 1,000,000 elements and would be rejected, which breaks FR-04. Scalar
  vectors cannot amplify memory: every element occupies its own bytes in the buffer,
  so their allocation is already bounded by the buffer size (AC-22). Only shared
  offsets amplify, and offsets point to tables and strings.
  Options:
  - (a) Count tables and the elements of string and table vectors; scalar vector
    elements are not counted. Recommended.
  - (b) Raise the limit: does not fix it, a 10 MB file still fails.
  - (c) Budget allocated bytes instead of objects (for example 4× the buffer size):
    more precise, more code.
