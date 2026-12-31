# flatQL — User-facing Syntax

Status: Draft v0.1 — 2026-12-18
Companion to [requirements.md](requirements.md). This file fixes what user code looks like.

## 1. Principle

A flatQL operation **is** a use case: any value with a method
`Perform(ctx context.Context, input I) O`, or a plain function
`func(ctx context.Context, input I) (T, error)` (D-17). Existing use cases register
unchanged; the controller layer shrinks to one line per operation.

## 2. Engine

```go
e := flatql.Default() // New with safe defaults

e := flatql.New(flatql.Config{
    DevMode:       false,               // JSON fallback + internal error messages
    MaxDepth:      10,
    MaxSelections: 500,
    MaxBatch:      10,                  // operations per request
    FieldRefs:     flatql.RefsBoth,     // RefsIDs | RefsNames | RefsBoth
    PlanCacheSize: 1024,
    HMACKey:       nil,                 // nil disables signing
})
```

Zero values in `Config` mean "use the default", so `New(flatql.Config{})` equals
`Default()`. An invalid value (negative, `MaxDepth` above 30) makes `New` panic at
startup. There is no introspection option: `e.FBS()` gives the schema (D-15).

## 3. Registering operations

Names are always explicit. Registration validates the `Perform` or function signature
by reflection and returns an error on mismatch; the engine never panics at request time because of a
bad registration.

```go
e.Query("user", users_usecases.NewGetUserByIDUseCase(usersRepository))
e.Query("users", users_usecases.NewListUsersUseCase(usersRepository))
e.Mutation("createUser", users_usecases.NewCreateUserUseCase(usersRepository))
e.Mutation("deleteUser", users_usecases.NewDeleteUserByIDUseCase(usersRepository))
```

`Query` and `Mutation` return `error`:

```go
if err := e.Query("user", getUser); err != nil {
    return err
}
```

## 4. Input and output conventions

```go
type GetUserByIDUseCaseInput struct {
    ID uuid.UUID // becomes the operation arguments
}

type GetUserByIDUseCaseOutput struct {
    entities.Failure      // Failed() error -> one entry in errors[]
    Data entities.User    // the result; only selected fields are encoded
}

func (u GetUserByIDUseCase) Perform(ctx context.Context, input GetUserByIDUseCaseInput) GetUserByIDUseCaseOutput
```

Rules, all duck-typed (the library imports nothing from the user's project):

- The **input** type `I` defines the operation arguments.
- The **result** is the output field named `Data`.
- The **error** comes from the output method `Failed() error`. A nil error means success.
- A success status comes from an optional output method `HTTPStatus() int`, for
  example 201 for a creation (D-13):

  ```go
  func (CreateUserUseCaseOutput) HTTPStatus() int { return http.StatusCreated }
  ```

- The RFC 9457 members are read from the error's json tags `type`, `title`, `status`,
  `detail`, `instance`. Any other error becomes a generic 500 problem; its message is
  shown only in dev mode.

Users without an error type of their own can use the library's:

```go
return Output{Failure: entities.Fail(flatql.NotFound("user not found"))}
return Output{Failure: entities.Fail(&flatql.Problem{Status: 422, Title: "invalid email"})}
```

### Function form

A plain function registers like `http.HandleFunc`, with no output struct (D-17):

```go
type UserInput struct{ ID int32 }

e.Query("user", func(ctx context.Context, in UserInput) (User, error) {
    if in.ID != 1 {
        return User{}, flatql.NotFound("user not found") // 404
    }
    return User{ID: 1, Name: "Ana"}, nil
})
```

- `T` is the result, as `Data` is in the `Perform` form.
- A non-nil error is the failure, as `Failed()` is; an error holding a nil pointer is
  success. The RFC 9457 rules above apply.
- The input is a named struct, or `struct{}` for none: `FBS()` names its table after it.
- There is no success status: a function answers 200. Use the `Perform` form with
  `HTTPStatus()` for 201.
- A named function type that also has `Perform` registers through `Perform`.
- `flatql.Func(fn)` registers the same as `fn`, for `Query`, `Mutation` and `Field`, and
  is called without reflection (D-18). The rules above still apply.
- Nothing else registers: `func(ctx, I) T` and other shapes return an error.

## 5. Nested fields (always batched)

Entities do no I/O. A relation is a use case that receives the whole batch of parents
and returns one result per parent, in the same order:

```go
e.Field("User.posts", posts_usecases.NewListPostsByUsersUseCase(postsRepository))

type ListPostsByUsersUseCaseOutput struct {
    entities.Failure
    Data [][]entities.Post // Data[i] belongs to input[i]
}

func (u ListPostsByUsersUseCase) Perform(ctx context.Context, users []entities.User) ListPostsByUsersUseCaseOutput
```

As a function: `func(ctx context.Context, users []User) ([][]Post, error)`.

- `len(Data) != len(input)` is reported as an error for every parent of the batch.
- An error fails the whole batch; there is no per-item error.
- Root queries and mutations are not batched: they run once per operation.

## 6. Struct tags

```go
type User struct {
    ID       uuid.UUID `flatql:"id,id=0"` // name and slot ID
    Name     string                       // exported fields are included by default
    Password string    `flatql:"-"`       // excluded
}
```

- Slot IDs default to declaration order; `id=N` pins one.
- `json` tags are ignored.

## 7. File upload

```go
type UploadAvatarUseCaseInput struct {
    UserID uuid.UUID
    Avatar flatql.File // Name, ContentType string; Data []byte
}
```

The file travels inside the request buffer, bounded by the framework's body limit.

## 8. Mounting

The engine is the handler. There are no adapter packages.

```go
api.POST("/wire", e.ServeHTTP)                 // net/http or a ServeMux-based router
http.Handle("/wire", e)                        // e implements http.Handler
r.POST("/wire", gin.WrapH(e))                  // Gin
app.Post("/wire", e.FastHTTP)                  // Fiber v3
fasthttp.ListenAndServe(":8080", e.FastHTTP)   // fasthttp
```

The response is always the envelope, with `Content-Type:
application/vnd.flatql+flatbuffers` (or `application/json` in dev mode when `Accept`
asks for it). The HTTP status follows it (D-13):

| Situation | Status |
|---|---|
| No errors | 200, or the 2xx `HTTPStatus()` shared by every successful root field |
| Errors and data (partial) | 200 |
| No data, one shared error status | that status, e.g. 404 from `flatql.NotFound` |
| No data, mixed statuses | 500 with a 5xx among them, else 400 |
| Not POST | 405 |
| Context done | 503 |

The framework owns body limits. net/http has none by default:

```go
http.Handle("/wire", http.MaxBytesHandler(e, 1<<20))
```

## 9. Request context

The use case receives the framework request's context. Middleware stores values in it
and use cases read them back, as with any net/http code:

```go
userID, err := auth.UserID(ctx) // the user's own helper over ctx.Value
```

On Gin, values must be in `c.Request.Context()`; `c.Set` values are not visible.

## 10. Schema export and tests

```go
fbs := e.FBS() // optional: derived .fbs text for client authors

func TestSchemaCompatible(t *testing.T) {
    flatqltest.AssertCompatible(t, e, "testdata/schema.lock")
}
```

The lock is the `.fbs` text. A missing lock is created; new fields pass and rewrite
it; a removed or renamed field, a changed ID or a changed type fails the test. Delete
the lock to accept an intended break. Root operation IDs follow registration order, so
reordering `e.Query` calls is a break.

## 11. Not in v1

Parallel execution of sibling fields, aliases, unions/interfaces, subscriptions,
GET transport.
