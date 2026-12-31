# flatQL — Requirements

Status: Draft v0.1 — 2026-12-18
Acceptance criteria use EARS notation (WHEN / WHILE / IF … THE SYSTEM SHALL …).

## 1. Vision

flatQL is a Go library that serves GraphQL-style APIs over FlatBuffers.
Clients ask for exactly the fields they need (no over- or under-fetching), and both
requests and responses travel as binary FlatBuffers. The binary format is a thin layer
of friction against casual scraping and LLM-assisted probing. It is **not** a security
boundary: authorization stays in the developer's resolvers.

The developer writes plain Go structs and resolvers. There is no `.fbs` file, no code
generation and no client SDK.

## 2. Scope

In scope (v1): queries, mutations, variables, fragments, `@include`/`@skip`, operation
batching, file upload as bytes, mounting on net/http, Gin, Fiber v3 and fasthttp
(D-08).

Out of scope (v1): subscriptions, aliases, unions/interfaces, code generation, client
SDKs, persisted-query allowlist, HTTP response caching, multipart requests, built-in
middleware, logging, metrics and tracing.

## 3. Functional requirements

### Schema

- **FR-01 Schema from structs.** The system SHALL derive the type system and the
  FlatBuffers table layout from Go structs at registration time, using reflection once.
  - WHEN a type is registered, THE SYSTEM SHALL build and cache its field plan.
  - THE SYSTEM SHALL NOT require any `.fbs` file or generated code.
- **FR-02 Field IDs.** Field slot IDs SHALL default to struct declaration order. The tag
  `flatql:"name,id=N"` SHALL override name and ID.
  - IF two fields of one type resolve to the same ID, THEN registration SHALL fail with
    an error naming both fields.
- **FR-03 Inputs.** Arguments and input types SHALL be derived from Go structs and
  encoded as FlatBuffers tables.
- **FR-04 File upload.** An input field of type `flatql.File` (`Name`, `ContentType`,
  `Data []byte`) SHALL reach the resolver like any other argument. Size is bounded by
  the framework's body limit.

### Operations

- **FR-05 Binary query document.** The request SHALL carry the operation as a binary
  FlatBuffers document in a fixed, library-owned request schema. No GraphQL text is
  sent on the wire.
  - Each selection SHALL reference its field by numeric ID or by name. An engine option
    SHALL choose the accepted mode: IDs only, names only, or both (default: both).
- **FR-06 Operation types.** The system SHALL support `query` and `mutation`.
  - WHEN an operation is a mutation, THE SYSTEM SHALL execute its root fields serially,
    in request order.
  - WHEN an operation is a query, THE SYSTEM SHALL execute root fields sequentially.
    Parallel execution is out of scope for v1.
- **FR-07 Language features.** The system SHALL support variables, fragments and the
  `@include` / `@skip` directives.
- **FR-08 Batching.** A request MAY carry several operations.
  - WHEN a request carries N operations, THE SYSTEM SHALL return N response envelopes
    in the same order.
- **FR-09 Introspection.** Removed from v1 (D-15): `e.FBS()` (FR-24) gives client
  authors the schema, and a user can serve it from a query of their own.

### Execution

- **FR-10 Selection-driven encoding.** THE SYSTEM SHALL write only the selected fields
  into the response buffer. Unselected fields SHALL be absent, not zero-filled.
- **FR-11 Batched resolution.** Nested field resolvers SHALL always receive the whole
  batch of parents and return one result per parent, in order (see syntax.md §5).
  - IF a field resolver returns a result count different from its parent count, THEN
    THE SYSTEM SHALL report an error for every parent of that batch.
- **FR-12 Request memoization.** Within one request, a resolver called again with the
  same parent and arguments SHALL return the memoized result.
- **FR-13 Plan cache.** The decoded and validated operation SHALL be cached, keyed by a
  hash of the operation bytes, in a bounded LRU.
  - WHEN the same operation bytes arrive again, THE SYSTEM SHALL skip decoding and
    validation.
- **FR-14 Context.** Resolvers SHALL receive the framework request's `context.Context`.
  - WHEN the context is cancelled, THE SYSTEM SHALL stop executing pending resolvers
    and return.

### Responses and errors

- **FR-15 Envelope.** Every response SHALL be a binary envelope
  `Response { data, errors[] }`. Partial results are allowed: resolved fields stay in
  `data` while failed fields add entries to `errors`.
- **FR-16 Problem details.** Each error SHALL carry the RFC 9457 members `type`,
  `title`, `status`, `detail`, `instance`, plus `path`, encoded in FlatBuffers.
  - IF the request fails before execution (malformed buffer, unknown field, limit
    exceeded), THEN THE SYSTEM SHALL return the envelope with empty `data` and one error.
  - IF a resolver returns a non-flatQL error, THEN THE SYSTEM SHALL NOT expose its
    message outside dev mode.
- **FR-17 Dev JSON fallback.** WHILE dev mode is enabled, WHEN the request asks for
  JSON through a header, THE SYSTEM SHALL return the same envelope as JSON. Dev mode
  SHALL be off by default.

### Transport

- **FR-18 Mounting.** The engine SHALL implement `http.Handler` and expose
  `FastHTTP(*fasthttp.RequestCtx)`. This covers net/http, Gin (`gin.WrapH`), Fiber v3
  (latest `github.com/gofiber/fiber/v3`) and fasthttp with no adapter packages. The
  developer mounts it on any route of their choice.
- **FR-18a Method.** The handler SHALL read the operation from the request body only.
  GET with the document in the URL is out of scope for v1.
- **FR-19 Framework ownership.** Middleware, body size limits, timeouts, CORS, cache
  headers and observability SHALL remain the framework's job. The system SHALL honor
  them by reading only the body the framework provides and by respecting context
  cancellation.

### Protection

- **FR-20 Buffer validation.** THE SYSTEM SHALL bounds-check every offset of an
  incoming buffer before reading it.
  - IF a buffer is malformed, THEN THE SYSTEM SHALL return an error and SHALL NOT panic.
- **FR-21 Query limits.** The system SHALL enforce maximum selection depth, maximum
  selection count and maximum batch size, with safe defaults set through options.
  - IF a limit is exceeded, THEN THE SYSTEM SHALL reject the request before executing
    any resolver.
- **FR-22 Optional signing.** The system SHALL offer HMAC verification of the operation
  bytes, disabled by default.
  - The documentation SHALL state that a key shipped to a browser is extractable.

### Schema evolution

- **FR-25 Use cases as operations.** Any value with
  `Perform(context.Context, I) O` SHALL register as a query, mutation or field under an
  explicit name. The result is `O.Data`; the error is `O.Failed() error`. RFC 9457
  members are read from the error's json tags. All of it is duck-typed.
  - A function `func(context.Context, I) (T, error)` SHALL register the same way: the
    result is `T`, the error is the returned error (D-17).
  - IF the value has neither a matching `Perform` method nor that function shape, THEN
    registration SHALL return an error.
- **FR-23 Compatibility check.** The package `flatqltest` SHALL provide
  `AssertCompatible(t, e, lockPath)`.
  - WHEN the lock file is missing, THE SYSTEM SHALL create it.
  - IF a field is removed, its ID changes or its type changes, THEN the assertion SHALL
    fail and name the field.

- **FR-24 Schema export.** The engine SHALL offer an optional `e.FBS()` that returns
  the derived schema as `.fbs` text for client authors. Serving it never requires it.

## 4. Non-functional requirements

- **NFR-01 Go version.** `go.mod` SHALL declare `go 1.27` and `toolchain go1.27.5`.
- **NFR-02 Dependencies.** One Go module. The library SHALL import only the standard
  library, `github.com/google/flatbuffers` and `github.com/valyala/fasthttp`. It SHALL
  NOT import Gin or Fiber.
- **NFR-03 Hot path.** Type analysis SHALL happen only at registration. The request path
  SHALL reuse pooled builders and SHALL NOT re-analyze types.
- **NFR-04 Benchmarks.** `go test -bench` SHALL compare flatQL against `encoding/json`
  for the same query, reporting `ns/op`, `B/op` and `allocs/op`. Results are recorded as
  a baseline in `docs/benchmarks.md`; there is no fixed target before the first real
  project test.
- **NFR-05 Coverage.** Statement coverage SHALL be at least 90%.
- **NFR-06 Fuzzing.** The request decoder and buffer validation SHALL have Go fuzz
  tests.
- **NFR-07 CI gates.** CI SHALL run `go vet`, `staticcheck` and `go test -race`.
- **NFR-08 Robustness.** No untrusted input SHALL cause a panic, unbounded allocation or
  unbounded recursion.
- **NFR-09 Language.** Code, comments, documentation and specs SHALL be in English.
- **NFR-10 License.** MIT.
- **NFR-11 Target clients.** Backend services and browsers.

## 5. Decisions

- **D-01** Binary query document over persisted queries: clients keep full GraphQL
  flexibility. Protection comes from resolver authorization (developer) and query
  limits (library).
- **D-02** No HTTP response cache in v1. Performance comes from the plan cache, builder
  pools and request memoization. Cache headers stay with the user's framework.
- **D-03** No `.fbs`, no codegen, no client SDK. The Go structs are the contract.
- **D-04** ~~Adapters in subpackages~~ superseded by D-08.
- **D-05** Field references by ID or name are the developer's choice (FR-05).
- **D-06** No GET transport in v1 (FR-18a).
- **D-07** Optional `e.FBS()` for client authors (FR-24).
- **D-08** The engine itself is the handler (`ServeHTTP`, `FastHTTP`); no adapters.
- **D-09** Operations are the user's existing use cases (`Perform(ctx, I) O`).
- **D-10** No parallel field execution in v1.
- **D-11** Scope wording aligned with D-08: mounting, not adapters (2026-12-18).
- **D-12** `Introspection` leaves `Config` until a spec implements FR-09, so no option
  exists that does nothing (2026-12-21).
- **D-13** The HTTP status follows the envelope: 200 without errors (or the 2xx shared
  by every successful root field's optional `HTTPStatus() int`), 200 for partial
  results, the shared error status when there is no data (500 if mixed with a 5xx,
  400 if mixed 4xx), 405 for non-POST, 503 when the context is done. The envelope is
  always the body (2026-12-21).
- **D-14** Benchmarks (NFR-04) get their own spec after `FBS()` (2026-12-21).
- **D-15** FR-09 introspection leaves v1. `e.FBS()` covers client authors; the
  schema is never served unless the user registers a query that returns it. `.fbs`
  output uses namespace `flatql` for library tables and `api` for user types, and the
  compatibility lock is that text (2026-12-21).
- **D-16** Test layout: unit tests stay beside the code (`x.go`, `x_test.go`), and so
  do benchmarks. Fuzz tests live in `tests/fuzz` and use exported APIs only, internal
  packages included. Load tests live in `tests/loadtest` behind the build tag `load`,
  so `go test ./...` stays fast (2026-12-21).
- **D-17** Plain functions register as operations, like `http.HandleFunc`:
  `func(context.Context, I) (T, error)`, and `func(context.Context, []Parent) ([]T,
  error)` for a batched field. The `Perform` form stays; only it can set a success
  status with `HTTPStatus()`. The input must be a named type, since `FBS()` names its
  table after it (2026-12-21).
- **D-18** `flatql.Func(fn)` is an optional wrapper for the function form of D-17. Its
  types are known at compile time, so requests call it without `reflect.Value.Call`.
  Schema and answers are the same as registering `fn` (2026-12-31).
