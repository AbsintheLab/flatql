package wire

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

// BenchmarkEncode measures the response format alone: wire.Encode against building a
// DTO of the same selected fields and json.Marshal, over the fixture of
// internal/testbody.
func BenchmarkEncode(b *testing.B) {
	s := reflection.New()
	for _, err := range []error{
		s.AddQuery("user", testbody.GetUser{}),
		s.AddQuery("users", testbody.ListUsers{}),
		s.AddField("User.posts", testbody.UserPosts{}),
	} {
		if err != nil {
			b.Fatal(err)
		}
	}
	userOp, usersOp := s.Queries["user"], s.Queries["users"]
	p := userOp.Data.Table
	posts := fieldOf(b, p, "posts")

	users := testbody.Users()
	postsOf := make([][]testbody.Post, len(users))
	postValues := make([]reflect.Value, len(users)) // as the executor's memo holds them
	for i, u := range users {
		postsOf[i] = testbody.PostsOf(u.ID)
		postValues[i] = reflect.ValueOf(postsOf[i])
	}
	lookup := func(_ *reflection.Field, parent reflect.Value) (reflect.Value, error) {
		return postValues[parent.Field(0).Int()-1], nil // field 0 is User.ID
	}

	user := testbody.GetUser{}.Perform(b.Context(), testbody.UserInput{ID: 7}).Data
	userResp := []Response{{Data: []RootValue{{Op: userOp, Value: reflect.ValueOf(user), Selection: pick(b, p, "id", "name", "email")}}}}
	usersSel := append(pick(b, p, "id", "name"), Selection{Field: posts, Children: pick(b, posts.Type.Elem.Table, "title")})
	usersResp := []Response{{Data: []RootValue{{Op: usersOp, Value: reflect.ValueOf(users), Selection: usersSel}}}}

	flat := func(responses []Response) func(*testing.B) {
		return func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Encode(responses, lookup); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	marshal := func(body func() any) func(*testing.B) {
		return func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := json.Marshal(body()); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	b.Run("flatql/user", flat(userResp))
	b.Run("json/user", marshal(func() any { return testbody.UserResponse(user) }))
	b.Run("flatql/users", flat(usersResp))
	b.Run("json/users", marshal(func() any { return testbody.UsersResponse(users, postsOf) }))
}
