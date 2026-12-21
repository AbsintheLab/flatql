package testbody_test

import (
	"context"
	"encoding/json"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/testbody"
)

func TestRead(t *testing.T) {
	// root { name: "r" (0), kids: [{ name: "a" }, { name: "b" }] (1), child: { name: "c" } (2) }
	b := flatbuffers.NewBuilder(0)
	table := func(name string) flatbuffers.UOffsetT {
		s := b.CreateString(name)
		b.StartObject(1)
		b.PrependUOffsetTSlot(0, s, 0)
		return b.EndObject()
	}
	a, bk, c := table("a"), table("b"), table("c")
	b.StartVector(4, 2, 4)
	b.PrependUOffsetT(bk)
	b.PrependUOffsetT(a)
	kids := b.EndVector(2)
	name := b.CreateString("r")
	b.StartObject(4)
	b.PrependUOffsetTSlot(0, name, 0)
	b.PrependUOffsetTSlot(1, kids, 0)
	b.PrependUOffsetTSlot(2, c, 0)
	b.Finish(b.EndObject())

	root := testbody.Root(b.FinishedBytes())
	if got := testbody.String(root, 0); got != "r" {
		t.Fatalf("String = %q", got)
	}
	if n := testbody.Len(root, 1); n != 2 {
		t.Fatalf("Len = %d", n)
	}
	if got := testbody.String(testbody.Table(root, 1, 1), 0); got != "b" {
		t.Fatalf("Table(1) = %q", got)
	}
	if got := testbody.String(testbody.Child(root, 2), 0); got != "c" {
		t.Fatalf("Child = %q", got)
	}
	if start, n := testbody.Vector(root, 1); n != 2 || start == 0 {
		t.Fatalf("Vector = %d, %d", start, n)
	}
	if !testbody.Has(root, 0) || testbody.Has(root, 3) {
		t.Fatal("Has must report present and absent slots")
	}
	if testbody.Child(root, 3) != nil || testbody.Len(root, 3) != -1 || testbody.String(root, 3) != "" {
		t.Fatal("absent slots must read as nil, -1 and \"\"")
	}
	if _, n := testbody.Vector(root, 3); n != -1 {
		t.Fatalf("Vector of an absent slot: len %d", n)
	}
}

func TestFixture(t *testing.T) {
	ctx := context.Background()
	users := testbody.ListUsers{}.Perform(ctx, struct{}{}).Data
	if len(users) != testbody.BenchUsers || &users[0] != &testbody.Users()[0] {
		t.Fatalf("%d users", len(users))
	}
	if u := (testbody.GetUser{}).Perform(ctx, testbody.UserInput{ID: 7}).Data; u.ID != 7 || u.Name != "user 7" {
		t.Fatalf("GetUser(7) = %+v", u)
	}
	for _, id := range []int32{0, testbody.BenchUsers + 1} {
		if u := (testbody.GetUser{}).Perform(ctx, testbody.UserInput{ID: id}).Data; u != (testbody.User{}) {
			t.Fatalf("GetUser(%d) = %+v, want the zero user", id, u)
		}
	}
	posts := testbody.UserPosts{}.Perform(ctx, users[:2]).Data
	if len(posts) != 2 || len(posts[1]) != testbody.PostsPerUser || posts[1][0].Title != "post 0 of 2" {
		t.Fatalf("posts %+v", posts)
	}

	for name, tc := range map[string]struct {
		v    any
		want string
	}{
		"user":  {testbody.UserResponse(users[0]), `{"user":{"id":1,"name":"user 1","email":"user1@example.com"}}`},
		"users": {testbody.UsersResponse(users[:1], posts[:1]), `{"users":[{"id":1,"name":"user 1","posts":[{"title":"post 0 of 1"},{"title":"post 1 of 1"},{"title":"post 2 of 1"}]}]}`},
	} {
		got, err := json.Marshal(tc.v)
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s: %s (%v)", name, got, err)
		}
	}
}

func TestData(t *testing.T) {
	// batch builds Batch{responses: [Response{data: {x: 1}?}...]}, one entry per bool.
	batch := func(withData ...bool) []byte {
		b := flatbuffers.NewBuilder(0)
		resps := make([]flatbuffers.UOffsetT, len(withData))
		for i, has := range withData {
			var data flatbuffers.UOffsetT
			if has {
				b.StartObject(1)
				b.PrependInt32Slot(0, 1, 0)
				data = b.EndObject()
			}
			b.StartObject(2)
			if has {
				b.PrependUOffsetTSlot(0, data, 0)
			}
			resps[i] = b.EndObject()
		}
		b.StartVector(flatbuffers.SizeUOffsetT, len(resps), flatbuffers.SizeUOffsetT)
		for i := len(resps) - 1; i >= 0; i-- {
			b.PrependUOffsetT(resps[i])
		}
		vec := b.EndVector(len(resps))
		b.StartObject(1)
		b.PrependUOffsetTSlot(0, vec, 0)
		b.Finish(b.EndObject())
		return b.FinishedBytes()
	}

	data, err := testbody.Data(batch(true))
	if err != nil || data.GetInt32Slot(testbody.Slot(0), 0) != 1 {
		t.Fatalf("data %v: %v", data, err)
	}
	for name, buf := range map[string][]byte{
		"short":         {1, 2},
		"no responses":  batch(),
		"two responses": batch(true, true),
		"no data":       batch(false),
	} {
		if _, err := testbody.Data(buf); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
