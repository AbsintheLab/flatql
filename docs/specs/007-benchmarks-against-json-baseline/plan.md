# 007 — Plan

## Files
- `bench_test.go` (package `flatql_test`): the end-to-end fixture (use cases, flatQL
  engine, JSON handler, request bodies), `TestBenchScenarios`, `BenchmarkServe`.
- `internal/wire/bench_test.go`: `BenchmarkEncode`, with its own copy of the fixture
  types, since test files of other packages cannot be shared.
- `docs/benchmarks.md`: the baseline.
- `README.md`: link to `docs/benchmarks.md` under Documentation.

## Design

### Fixture (end to end)

```go
type User struct { ID int32; Name, Email, Bio string; Age int32 }
type Post struct { ID int32; Title, Body string }
type UserInput struct{ ID int32 }

getUser.Perform(ctx, UserInput) userOut        // store[in.ID]
listUsers.Perform(ctx, struct{}) usersOut      // the 100 users
userPosts.Perform(ctx, []User) postsOut        // 3 posts per user, one call per batch
```

The store is built once, so neither side pays for data creation inside the loop.

- flatQL: `flatql.New(Config{})`, `Query("user")`, `Query("users")`,
  `Field("User.posts")`. Bodies built with `internal/testbody`; the `user` input
  table is built with `flatbuffers.Builder` once.
- JSON: an `http.ServeMux` with `POST /user` (body `{"id":1}`, decoded into
  `UserInput`) and `POST /users`. Each calls the same `Perform`, `/users` calls
  `userPosts` once for all users, then builds a DTO with only the selected fields
  and writes `{"user":{...}}` or `{"users":[...]}` with `json.NewEncoder(w)`.
- user-cold: a second engine with `PlanCacheSize: 1` and two bodies that select the
  same fields in a different order, sent alternately, so every request misses.

### Equivalence (AC-4, AC-5)

`TestBenchScenarios` sends each scenario once to both sides and checks status 200.
It reads the flatQL buffer with `flatbuffers.Table` (known slot IDs:
`Query.user` 0, `Query.users` 1; `User.id` 0, `name` 1, `email` 2, `posts` 5;
`Post.title` 1) into `map[string]any`, unmarshals the JSON into `map[string]any`, and
compares with `reflect.DeepEqual` after converting integers to `float64`. Equal maps
prove the same values and the same key sets.

### Benchmarks

```go
func BenchmarkServe(b *testing.B) // sub-benchmarks:
//   flatql/user, json/user, flatql/users, json/users, flatql/user-cold
```

Each sub-benchmark calls `b.ReportAllocs()` and, per iteration, builds an
`httptest.NewRequest` from a prebuilt body, a fresh `httptest.NewRecorder`, and calls
`ServeHTTP`. A non-200 status fails the benchmark.

```go
func BenchmarkEncode(b *testing.B) // sub-benchmarks:
//   flatql/user, json/user, flatql/users, json/users
```

flatQL: `wire.Encode` of one `Response` with the root value, its selection and a
lookup returning each user's posts from a map. JSON: building the DTO from the same
values and `json.Marshal`.

### Baseline

`go test -run='^$' -bench=. -benchmem -count=5 ./...`; a script in the scratchpad
takes the median of each metric per benchmark. `docs/benchmarks.md` holds: date, Go
version, CPU (`goos`/`goarch`/`cpu` lines from the output), the command, one table per
level with ns/op, B/op, allocs/op, the flatQL/JSON ratio of each metric, and a note
that the numbers hold only for that machine and are not a target.

## Tests
- AC-1: `BenchmarkEncode`.
- AC-2: `BenchmarkServe` (flatql and json, user and users).
- AC-3: `BenchmarkServe/flatql/user-cold`.
- AC-4, AC-5: `TestBenchScenarios`.
- AC-6: gate `go test -run=^$ -bench=. -benchtime=1x ./...`.
- AC-7: review of `docs/benchmarks.md` against the run output.
- Fuzz: none; nothing new reads untrusted bytes.

## Risks
- Numbers vary between runs and machines; medians of 5 reduce noise but do not remove
  it.
- The JSON side is a fair hand-written REST endpoint, but other designs (code-generated
  JSON, other libraries) would give other numbers; the baseline says what it measures.
- `httptest` adds the same overhead to both sides; absolute numbers include it.
