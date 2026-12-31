# flatQL

GraphQL-style queries over FlatBuffers for Go.

Clients select exactly the fields they need, and requests and responses travel as
binary FlatBuffers. Your existing use cases become operations: no `.fbs` files, no code
generation, no adapters. One engine serves net/http, Gin, Fiber v3 and fasthttp.

> Status: the engine serves queries, mutations, batched fields and errors, exports its
> schema and checks compatibility in tests. A first benchmark baseline against
> `encoding/json` is in [docs/benchmarks.md](docs/benchmarks.md).

## Quick start

```sh
go get github.com/AbsintheLab/flatql
```

A whole API in one file:

```go
package main

import (
	"context"
	"log"
	"net/http"

	"github.com/AbsintheLab/flatql"
)

type User struct {
	ID   int32
	Name string
}

type UserInput struct{ ID int32 }

func main() {
	e := flatql.Default()

	err := e.Query("user", func(ctx context.Context, in UserInput) (User, error) {
		if in.ID != 1 {
			return User{}, flatql.NotFound("user not found") // 404
		}
		return User{ID: 1, Name: "Ana"}, nil
	})
	if err != nil {
		log.Fatal(err)
	}

	http.Handle("/wire", http.MaxBytesHandler(e, 1<<20))
	log.Fatal(http.ListenAndServe(":8080", nil))
}
```

`go run ./examples/hello` serves `POST /wire`. A client calls `user` with the input
`{ID: 1}`, selects the fields it wants and gets only those back; any other ID answers
404. Requests and responses are FlatBuffers: clients build them from the schema
`e.FBS()` returns (see [Schema export](#schema-export)).

An operation is a function `func(ctx context.Context, input I) (T, error)`:

- `I` defines the arguments; it is a named struct, or `struct{}` for none.
- `T` is the result; only the selected fields are encoded.
- A non-nil error is reported as an RFC 9457 problem, with its status (404 above).

Mutations and fields on your types register the same way. A field resolver receives the
whole batch of parents and returns one result per parent:

```go
e.Mutation("createUser", func(ctx context.Context, in CreateUserInput) (User, error) { ... })
e.Field("User.posts", func(ctx context.Context, users []User) ([][]Post, error) { ... })
```

Wrapping a function in `flatql.Func` is optional and changes nothing but speed: requests
then call it directly instead of through reflection.

```go
e.Query("user", flatql.Func(getUser))
```

Existing use cases register unchanged: any value with
`Perform(ctx context.Context, input I) O`, where `O.Data` is the result,
`O.Failed() error` the failure, and an optional `O.HTTPStatus() int` a success status
such as 201. Only this form can set a success status.

```go
e.Query("user", users_usecases.NewGetUserByIDUseCase(usersRepository))
```

Register everything before the first request: the engine freezes its schema when it
starts serving, and later registration returns an error.

## Mounting

The engine is the handler.

```go
http.Handle("/wire", http.MaxBytesHandler(e, 1<<20)) // net/http
r.POST("/wire", gin.WrapH(e))                        // Gin
app.Post("/wire", e.FastHTTP)                        // Fiber v3
fasthttp.ListenAndServe(":8080", e.FastHTTP)         // fasthttp
```

Only POST is accepted. Use cases receive the request's context, so values your
middleware stores there reach them; on fasthttp and Fiber, the user values (Locals) do.

## Responses and status codes

The body is always the envelope `Batch { responses: [Response { data, errors }] }`,
with `Content-Type: application/vnd.flatql+flatbuffers`. The HTTP status follows it:

| Situation | Status |
|---|---|
| No errors | 200, or the 2xx `HTTPStatus()` shared by every successful root field |
| Errors and data (partial) | 200 |
| No data, one shared error status | that status, e.g. 404 from `flatql.NotFound` |
| No data, mixed statuses | 500 with a 5xx among them, else 400 |
| Not POST | 405 |
| Body over the limit | 413 |
| Context done | 503 |

Errors that are not RFC 9457 problems become a 500 whose message is shown only in dev
mode.

## Schema export

```go
fbs := e.FBS()
```

`FBS()` returns the derived schema as `.fbs` text for client authors: read it, or
generate readers with `flatc`. Library tables live in namespace `flatql` (envelope,
request document, `Query`, `Mutation`) and your types in namespace `api`. Field ids are
the wire contract. Root operation ids follow registration order, so reordering
`e.Query` calls changes them.

There is no built-in introspection. To serve the schema, register a query of your own:

```go
type SchemaOutput struct{ Data string }
type SchemaUseCase struct{ e *flatql.Engine }

func (u SchemaUseCase) Perform(context.Context, struct{}) SchemaOutput {
    return SchemaOutput{Data: u.e.FBS()}
}

e.Query("schema", SchemaUseCase{e})
```

Anyone who can call the endpoint then reads the schema, which removes most of the
friction the binary format adds: check permissions in the use case.

## Compatibility test

```go
func TestSchemaCompatible(t *testing.T) {
    flatqltest.AssertCompatible(t, newEngine(), "testdata/schema.lock")
}
```

The lock is the `.fbs` text; commit it. A missing lock is created. New fields pass and
rewrite it. A removed or renamed field, a changed id or a changed type fails the test
and names the field. Delete the lock to accept an intended break.

## Dev mode

```go
e := flatql.New(flatql.Config{DevMode: true})
```

With `DevMode`, a request with `Accept: application/json` gets the same envelope as
JSON, and internal error messages are shown. Keep it off in production.

## Security notes

- **Body size.** Limits belong to your framework. net/http has none by default: wrap
  the engine with `http.MaxBytesHandler`. fasthttp limits bodies to 4 MB by default.
- **Signing.** `Config.HMACKey` makes every operation carry
  HMAC-SHA256(key, document). A key shipped to a browser can be extracted, so signing
  browser requests only adds friction.
- **Authorization.** The binary format adds friction against scraping and automated
  probing. It is not a security boundary: check permissions in your use cases.

## Testing

Unit tests and benchmarks sit beside the code they cover (`x.go`, `x_test.go`).
Fuzz and load tests have their own folders:

```sh
go test -race ./...                                   # unit tests, fuzz seeds included
go test -run='^$' -bench=. -benchmem ./...            # benchmarks
go test ./tests/fuzz -run='^$' -fuzz='^FuzzParse$' -fuzztime=30s   # one fuzz target
go test -tags load ./tests/loadtest -v                # load test, 10s per run, 32 clients
go test -tags load ./tests/loadtest -v -duration=30s -clients=64
```

The fuzz targets are `FuzzParse`, `FuzzDecode` and `FuzzServeHTTP`. The load test
runs only with the build tag `load`.

## Documentation

- [Requirements](docs/requirements.md)
- [Syntax](docs/syntax.md)
- [Benchmarks](docs/benchmarks.md)

## License

[MIT](LICENSE)
