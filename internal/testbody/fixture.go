package testbody

import (
	"context"
	"fmt"
)

// The benchmark fixture (spec 007), shared by the end-to-end and the format-level
// benchmarks: the same use cases and data behind flatQL and behind JSON. The store is
// built once, so no benchmark pays for data creation.

const (
	BenchUsers   = 100
	PostsPerUser = 3
)

type User struct {
	ID    int32
	Name  string
	Email string
	Bio   string // never selected
	Age   int32  // never selected
}

type Post struct {
	ID    int32
	Title string
	Body  string // never selected
}

type UserInput struct{ ID int32 }

type userOut struct{ Data User }
type usersOut struct{ Data []User }
type postsOut struct{ Data [][]Post }

var (
	store       = make([]User, BenchUsers)
	postsByUser = make([][]Post, BenchUsers)
)

func init() {
	for i := range store {
		id := int32(i + 1)
		store[i] = User{ID: id, Name: fmt.Sprintf("user %d", id), Email: fmt.Sprintf("user%d@example.com", id), Bio: "a short bio", Age: 30}
		for p := range PostsPerUser {
			postsByUser[i] = append(postsByUser[i], Post{ID: id*10 + int32(p), Title: fmt.Sprintf("post %d of %d", p, id), Body: "a body"})
		}
	}
}

// Users returns the store; callers must not modify it.
func Users() []User { return store }

// PostsOf returns the posts of the user with the given ID.
func PostsOf(id int32) []Post { return postsByUser[id-1] }

type GetUser struct{}
type ListUsers struct{}
type UserPosts struct{}

func (GetUser) Perform(_ context.Context, in UserInput) userOut {
	if in.ID < 1 || int(in.ID) > len(store) {
		return userOut{}
	}
	return userOut{Data: store[in.ID-1]}
}

func (ListUsers) Perform(context.Context, struct{}) usersOut { return usersOut{Data: store} }

// Perform is batched: one call for every user of the request.
func (UserPosts) Perform(_ context.Context, users []User) postsOut {
	out := make([][]Post, len(users))
	for i, u := range users {
		out[i] = PostsOf(u.ID)
	}
	return postsOut{Data: out}
}

// DTOs hold only the selected fields, as a hand-written REST endpoint would.

type UserDTO struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type PostDTO struct {
	Title string `json:"title"`
}

type UserPostsDTO struct {
	ID    int32     `json:"id"`
	Name  string    `json:"name"`
	Posts []PostDTO `json:"posts"`
}

// UserResponse is the JSON body of the user scenario.
func UserResponse(u User) any {
	return struct {
		User UserDTO `json:"user"`
	}{UserDTO{u.ID, u.Name, u.Email}}
}

// UsersResponse is the JSON body of the users scenario; posts[i] belongs to users[i].
func UsersResponse(users []User, posts [][]Post) any {
	out := make([]UserPostsDTO, len(users))
	for i, u := range users {
		out[i] = UserPostsDTO{ID: u.ID, Name: u.Name, Posts: make([]PostDTO, len(posts[i]))}
		for j, p := range posts[i] {
			out[i].Posts[j] = PostDTO{p.Title}
		}
	}
	return struct {
		Users []UserPostsDTO `json:"users"`
	}{out}
}
