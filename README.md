# flatQL

GraphQL-style queries over FlatBuffers for Go.

Clients select exactly the fields they need, and requests and responses travel as
binary FlatBuffers. Your existing use cases become operations: no `.fbs` files, no code
generation, no adapters. One engine serves net/http, Gin, Fiber v3 and fasthttp.

> Status: design phase. Nothing is implemented yet.

```go
e := flatql.Default()

e.Query("user", users_usecases.NewGetUserByIDUseCase(usersRepository))
e.Mutation("createUser", users_usecases.NewCreateUserUseCase(usersRepository))
e.Field("User.posts", posts_usecases.NewListPostsByUsersUseCase(postsRepository))

http.Handle("/wire", e)           // net/http
r.POST("/wire", gin.WrapH(e))     // Gin
app.Post("/wire", e.FastHTTP)     // Fiber v3
```

The binary format adds friction against scraping and automated probing. It is not a
security boundary: authorization belongs in your use cases.

## Documentation

- [Requirements](docs/requirements.md)
- [Syntax](docs/syntax.md)

## License

[MIT](LICENSE)
