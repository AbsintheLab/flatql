# 006 — Plan

## Files
- `internal/fbs/fbs.go`: `Write(s *reflection.Schema) string`, the `.fbs` generator,
  and the library tables as a constant.
- `internal/fbs/lock.go`: `Parse` reads `.fbs` text written by `Write` into fields;
  `Compare` returns breaking changes and additions.
- `internal/fbs/testdata/schema.fbs`: golden output of the fixture schema (AC-7).
- `fbs.go` (root): `(e *Engine) FBS() string`.
- `flatqltest/flatqltest.go`: `AssertCompatible`.
- Tests: `internal/fbs/fbs_test.go`, `internal/fbs/lock_test.go`, `fbs_test.go`,
  `flatqltest/flatqltest_test.go`.
- `README.md`: schema export and compatibility test.

## Design

### Generator (`internal/fbs`)

```go
func Write(s *reflection.Schema) string
```

1. Header comment, `namespace flatql;`, the library tables (one constant string).
2. `table Query` and `table Mutation`: the schema's root operations sorted by ID,
   `name: type (id: N);` plus `  // input: api.<InputPlan.Name>` when `InputPlan` is not
   nil.
3. `namespace api;`: plans reached from every root operation's `Data` and `InputPlan`,
   walking field types (`Table`, `Elem.Table`) recursively; resolver fields are already
   in their parent plan's `Fields`. Dedup by `*Plan`, sort by `Name`.
4. Each table: fields sorted by ID; a gap `N` becomes
   `_slotN: bool (id: N, deprecated);` (AC-5).
5. `root_type flatql.Batch;`.

Every table is multi-line: `table Name {` (optional trailing comment), one field per
line indented two spaces, `}`. The parser relies on that shape.

```go
// typeName writes a field type; ns is the namespace being written, so tables are
// qualified (api.User) only from namespace flatql.
func typeName(t *reflection.Type, optional bool, ns string) (typ, comment string)
```

- Scalars by `Kind`; optional scalars get ` = null`.
- `Text` and `KindString`: `string`.
- `KindVector`: `[elem]`; `FixedLen > 0` adds the comment `length N`.
- `KindTable`: the plan name, qualified as above.

`Response.data` is `Query` with the comment `a mutation's data has the Mutation layout`.

### Lock (`internal/fbs`)

```go
type Field struct {
    ID   int
    Type string // as written, plus " length N" from a trailing length comment
}

// Parse reads text in Write's shape into "namespace.Table.field" -> Field.
func Parse(text string) (map[string]Field, error) // error: "line N: ..."

// Compare lists what breaks clients of old, and what current adds.
func Compare(old, current map[string]Field) (broken, added []string)
```

- Parse: blank lines, `//` comments and `root_type` are skipped; `namespace X;` sets
  the namespace; `table Name {` opens a table; `}` closes it; a field line matches
  `name: type (id: N[, deprecated]);` with an optional `// comment`. `deprecated`
  placeholders are dropped (AC-19). Any other line, a field outside a table, or a
  duplicate key is an error with its line number.
- The length comment is part of the type, so `[4]byte` to `[8]byte` is a type change:
  the decoder checks fixed lengths.
- Compare: for each old key, missing → `removed`; ID differs → `id 0 -> 2`; type
  differs → `type int -> int = null`. New keys are additions. Both lists sorted.

### Root

```go
func (e *Engine) FBS() string {
    e.mu.Lock()
    defer e.mu.Unlock()
    return fbs.Write(e.schema)
}
```

The mutex already guards registration, and the schema is read-only after the freeze,
so `FBS` is safe at any time and does not freeze (AC-8).

### flatqltest

```go
func AssertCompatible(t testing.TB, e *flatql.Engine, lockPath string) {
    t.Helper()
    current := e.FBS()
    old, err := os.ReadFile(lockPath)
    // missing: MkdirAll(filepath.Dir), WriteFile 0o644, Logf, return     (AC-10)
    // other read error: Fatalf with the path                             (AC-18)
    // equal: return                                                     (AC-11)
    // Parse(old) error: Fatalf "path: line N: ..."                      (AC-18)
    // broken: one Errorf per field, lock untouched, return              (AC-12..17)
    // added: Logf each, WriteFile current, Fatalf on write error        (AC-16, AC-18)
}
```

Imports: `testing`, `os`, `path/filepath`, `errors`, `io/fs`, the root package and
`internal/fbs` (NFR-02).

## Tests
- AC-1, AC-2: `TestWriteLayout` — namespaces, library order, `Query`/`Mutation`
  fields, input comments, `root_type` last.
- AC-3, AC-4, AC-5: `TestWriteTypes` — every row of the mapping table, resolver
  fields, reachability through inputs and resolver data, gap placeholders.
- AC-6: `TestWriteStable` — two calls equal; types registered in another order give
  the same table order.
- AC-7: `TestWriteGolden` — fixture against `internal/fbs/testdata/schema.fbs`.
- AC-8: `TestFBS` — concurrent `FBS`, requests and registration under `-race`;
  registration after `FBS` still succeeds.
- AC-9: `TestFBSQuery` — a query returning `e.FBS()` answers the text (dev JSON).
- AC-18 (parse), AC-19: `TestParse` — round trip of `Write`, placeholders and
  comments skipped, length in the type, errors with line numbers.
- AC-12 to AC-15: `TestCompare` — removed, renamed, ID, type, optional scalar,
  renamed table, input table, `Query`, additions.
- AC-10, AC-11, AC-16, AC-17, AC-18: `TestAssertCompatible` — with a fake
  `testing.TB` that records `Errorf`/`Logf` and ends the goroutine on `Fatalf`, and
  lock files in `t.TempDir()`.
- AC-15: `TestAssertCompatibleReorder` — two engines registering two queries in
  opposite order fail on both IDs.
- Fuzz: none. The lock is a file of the user's repository, not untrusted input; the
  request path is unchanged.

## Risks
- `flatc` is not run: the output's validity rests on the golden file and a manual
  `flatc` check by the user.
- The parser accepts only `Write`'s shape; a hand-edited lock in another layout fails
  with a line number, and deleting it regenerates it.
- A user field named `_slotN` would clash with a placeholder; schema names are
  checked by `validName` (001), to be confirmed in the build.
- A root operation whose data is a scalar (`string`) must pass request validation
  (003) for AC-9; checked by `TestFBSQuery`.
