# 008 — Plan

## Files
- `internal/testbody/testbody.go`: `Selection` gains `ID`/`ByID` (field reference by
  ID) and `Fragment` (a spread); `Operation` gains `Fragments`; new type `Fragment`.
- `tests/fuzz/doc.go`: package `fuzz` and its doc comment (the layout rule).
- `tests/fuzz/parse_test.go`: `FuzzParse` with its own schema fixture.
- `tests/fuzz/decode_test.go`: `FuzzDecode` with its own types and seed builders.
- `tests/fuzz/handler_test.go`: `FuzzServeHTTP` over the `testbody` fixture.
- `tests/fuzz/layout_test.go`: `TestLayout`, no `func Fuzz` outside `tests/fuzz`.
- Removed: `internal/request/fuzz_test.go`, `internal/wire/fuzz_test.go`, and any
  seed helper left without a caller.
- `tests/loadtest/doc.go`: package `loadtest`, untagged, so the directory is a package
  in every build.
- `tests/loadtest/load_test.go` (`//go:build load`): the load test.
- `docs/benchmarks.md`: Load section.
- `README.md`: Testing section.
- `.claude/skills/sdd-build/SKILL.md`, `.claude/skills/sdd-validate/SKILL.md`: fuzz
  tests and the fuzz gate in `tests/fuzz`.

## Design

### testbody

```go
type Selection struct {
    Name, Arguments, Include, Skip string
    ID         uint16 // written when ByID: a reference by slot ID (slot 0)
    ByID       bool
    Fragment   string // a spread of the named fragment (slot 2)
    Selections []Selection
}
type Fragment struct { Name string; Selections []Selection }
type Operation struct { Mutation bool; Selections []Selection; Variables []Variable; Fragments []Fragment }
```

`document` writes `fragments` at slot 2 of `Document`; `selections` writes `id` with
`PrependUint16Slot` when `ByID`, and `fragment` at slot 2.

### tests/fuzz

Black-box: imports `internal/request`, `internal/reflection`, `internal/wire`,
`internal/testbody` and the root package, exported identifiers only.

- `FuzzParse`: schema `user(in: UserInput)`, `users`, `createUser` (mutation),
  `User.followers` (resolver), with `User { id, name, friend *User }`; parser
  `request.New(s, request.Config{MaxDepth: 10, MaxSelections: 500, MaxBatch: 10,
  CacheSize: 4})`. Seeds as today, built with `testbody`: variables and directives,
  a fragment `U` with a spread, `followers` referenced by ID, a mutation plus a deep
  query in one request, and an empty body. Property unchanged.
- `FuzzDecode`: types `Input` (scalars, string, `[2]byte` text, bytes, string vector),
  `Node { V int32; Next *Node }`, `Holder { Items []Item }`; seeds: a valid `Input`,
  a chain of 3 nodes, a holder repeating one table 4 times, an empty buffer and
  `{4,0,0,0,0xfc,0xff,0xff,0xff}`. Property unchanged.
- `FuzzServeHTTP`: an engine with the `testbody` fixture (`user`, `users`,
  `User.posts`); seeds: the user and users bodies of 007, a body with a bad variable,
  an empty body. Each input goes through `ServeHTTP` with `httptest`; the test checks
  the content type and reads the body with `testbody.Root`/`Len` (`>= 1`). A panic
  fails the fuzz run by itself.
- `TestLayout`: `filepath.WalkDir` from the module root (found by walking up to
  `go.mod`), skipping `.git` and `testdata`; every `.go` file outside `tests/fuzz`
  containing `\nfunc Fuzz` fails the test with its path.

### tests/loadtest

```go
var (
    duration = flag.Duration("duration", 10*time.Second, "time per run")
    clients  = flag.Int("clients", 32, "concurrent clients")
)

func TestLoad(t *testing.T) // sub-tests: nethttp/user, nethttp/users, fasthttp/user, fasthttp/users
```

- Servers: `httptest.NewServer(engine)`; fasthttp: `fasthttp.Server{Handler:
  engine.FastHTTP}` on `net.Listen("tcp", "127.0.0.1:0")`, shut down at the end.
- Client: one `http.Client` with `MaxIdleConnsPerHost = clients`, keep-alive.
- Each client loops until the deadline: POST the body, read it, check status 200 and
  `testbody` reading of a `Batch` whose response has data; record the latency in its
  own slice (no lock on the hot path). Errors are counted with the first one kept.
- After the run: merge latencies, sort, report requests, req/s, p50/p95/p99 and errors
  with `t.Logf`; any error fails the test (AC-10).

### Baseline
`go test -tags load ./tests/loadtest -v` with the defaults; results copied into the
Load section with date, Go, CPU and the machine note.

## Tests
- AC-1: `TestLayout`.
- AC-2, AC-3, AC-4: the seeds of each target run in every `go test`; AC-5: 30s fuzz per
  target.
- AC-6: `TestRequest` (testbody) extended with a fragment and an ID reference.
- AC-7: coverage gate.
- AC-8: `go test ./...` lists `tests/loadtest` with no test files run;
  `go vet -tags load ./...` passes.
- AC-9, AC-10: `go test -tags load ./tests/loadtest -v -duration=1s` during the build;
  a full default run for the baseline.
- AC-11, AC-12: review of the documents and skills.

## Build notes
- `FuzzDecode`'s `Input` uses a nested `reflection.File` table instead of a `[2]byte`
  text type, so the fuzz package needs no `UnmarshalText` copy of the wire tests'
  `Code`.
- To keep one copy of each builder, `internal/testbody` also gained:
  - `decode.go`: `Chain` and `Repeat`, the decoder inputs used by the wire unit tests
    and the fuzz seeds (the wire tests' local `chain` and `shared` were removed);
  - `fixture.go`: `Register` (through a `Registrar` interface, since the root
    package's own tests import `testbody`), `UserRequest` and `UsersRequest`, used by
    the benchmarks, `FuzzServeHTTP` and the load test;
  - after the first validation: `UserInputTable` (used by `UserRequest` and the
    `FuzzParse` seeds) and `read.go`'s `Data` (the only response's data table, used by
    the benchmarks and the load test).
- `TestParseSeeds` and `TestDecodeSeeds` check that the valid seeds parse and decode,
  so the fuzzers start from real inputs.

## Risks
- Moving the fuzz targets removes their seed runs from the internal packages'
  coverage; the unit tests should keep both packages above 90%, checked in T6.
- Load numbers depend on the machine and on what else runs; they are recorded, not
  asserted.
- The load test opens loopback sockets; a sandbox without networking cannot run it.
