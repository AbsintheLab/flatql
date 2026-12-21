package fuzz

import (
	"context"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/request"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

// The parse fixture: root queries with and without input, a mutation, a recursive
// optional table and a resolver field, so seeds reach every validation branch.

type User struct {
	ID     int32
	Name   string
	Friend *User
}

type UserInput struct{ ID int32 }

type userOut struct{ Data User }
type usersOut struct{ Data []User }
type countOut struct{ Data int32 }
type followersOut struct{ Data [][]User }

type getUser struct{}
type listUsers struct{}
type countUsers struct{}
type createUser struct{}
type followers struct{}

func (getUser) Perform(context.Context, UserInput) userOut     { return userOut{} }
func (listUsers) Perform(context.Context, struct{}) usersOut   { return usersOut{} }
func (countUsers) Perform(context.Context, struct{}) countOut  { return countOut{} }
func (createUser) Perform(context.Context, UserInput) userOut  { return userOut{} }
func (followers) Perform(context.Context, []User) followersOut { return followersOut{} }

func newParser(tb testing.TB) *request.Parser {
	s := reflection.New()
	for _, err := range []error{
		s.AddQuery("user", getUser{}),
		s.AddQuery("users", listUsers{}),
		s.AddQuery("count", countUsers{}),
		s.AddMutation("createUser", createUser{}),
		s.AddField("User.followers", followers{}),
	} {
		if err != nil {
			tb.Fatal(err)
		}
	}
	// A small cache, so the fuzzer also drives evictions.
	p, err := request.New(s, request.Config{MaxDepth: 10, MaxSelections: 500, MaxBatch: 10, CacheSize: 4})
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// nested selects user { friend { ... { id } } } with depth levels below user.
func nested(depth int) testbody.Selection {
	s := testbody.Selection{Name: "id"}
	for range depth - 1 {
		s = testbody.Selection{Name: "friend", Selections: []testbody.Selection{s}}
	}
	return testbody.Selection{Name: "user", Selections: []testbody.Selection{s}}
}

// parseSeeds covers every request feature, so the fuzzer mutates real documents,
// variables and fragments, not only random bytes. All but the last parse cleanly.
func parseSeeds() [][]byte {
	full := testbody.Operation{
		Selections: []testbody.Selection{
			{Name: "user", Arguments: "in", Selections: []testbody.Selection{
				{Name: "id", Include: "yes"},
				{Fragment: "U", Skip: "no"},
			}},
			{ByID: true, ID: 2}, // a root operation referenced by ID
		},
		Fragments: []testbody.Fragment{{Name: "U", Selections: []testbody.Selection{
			{Name: "friend", Selections: []testbody.Selection{{Name: "name"}}},
			{Name: "followers", Selections: []testbody.Selection{{ByID: true, ID: 0}}},
		}}},
		Variables: []testbody.Variable{{Name: "in", Input: testbody.UserInputTable(5)}, {Name: "yes", Bool: true}, {Name: "no"}},
	}
	mutation := testbody.Operation{Mutation: true, Selections: []testbody.Selection{
		{Name: "createUser", Selections: []testbody.Selection{{Name: "id"}}},
	}}
	return [][]byte{
		testbody.Request(full),
		testbody.Request(mutation, testbody.Operation{Selections: []testbody.Selection{nested(5)}}),
		{},
	}
}

// FuzzParse feeds arbitrary bodies to Parse: it may return errors, never panic, and
// each result holds exactly one of an operation and an error.
func FuzzParse(f *testing.F) {
	for _, seed := range parseSeeds() {
		f.Add(seed)
	}
	p := newParser(f)
	f.Fuzz(func(t *testing.T, body []byte) {
		results, err := p.Parse(body)
		if err != nil && results != nil {
			t.Fatal("results returned with a request error")
		}
		for _, r := range results {
			if (r.Err == nil) == (r.Operation == nil) {
				t.Fatalf("result must hold exactly one of Operation and Err: %+v", r)
			}
		}
	})
}

// TestParseSeeds keeps the seeds honest: a seed the parser rejects would leave the
// fuzzer mutating error paths only.
func TestParseSeeds(t *testing.T) {
	p := newParser(t)
	seeds := parseSeeds()
	for i, seed := range seeds[:len(seeds)-1] {
		results, err := p.Parse(seed)
		if err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
		for _, r := range results {
			if r.Err != nil {
				t.Fatalf("seed %d: %v", i, r.Err)
			}
		}
	}
}
