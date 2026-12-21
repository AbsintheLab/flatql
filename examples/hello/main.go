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
