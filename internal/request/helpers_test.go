package request

import (
	"context"
	"reflect"
	"strings"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/wire"
)

// Fixture schema: root queries with and without input, a leaf root, a mutation, a
// nested table, a vector of tables, a recursive optional table and a resolver field.

type Post struct {
	Title string
	Tags  []string
}

type User struct {
	ID     int32
	Name   string
	Best   Post
	Posts  []Post
	Scores []int32
	Friend *User
}

type UserInput struct {
	ID int32
}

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

func fixtureSchema(t testing.TB) *reflection.Schema {
	t.Helper()
	s := reflection.New()
	for _, err := range []error{
		s.AddQuery("user", getUser{}),
		s.AddQuery("users", listUsers{}),
		s.AddQuery("count", countUsers{}),
		s.AddMutation("createUser", createUser{}),
		s.AddField("User.followers", followers{}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func defaultConfig() Config {
	return Config{MaxDepth: 10, MaxSelections: 500, MaxBatch: 10, CacheSize: 16}
}

func newParser(t testing.TB, c Config) *Parser {
	t.Helper()
	p, err := New(fixtureSchema(t), c)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Selection constructors keep the test documents readable.

func f(name string, children ...wireSelection) wireSelection {
	return wireSelection{Name: name, Selections: children}
}

func fid(id uint16, children ...wireSelection) wireSelection {
	return wireSelection{ID: &id, Selections: children}
}

func spread(name string) wireSelection {
	return wireSelection{Fragment: name}
}

func doc(sels ...wireSelection) wireDocument {
	return wireDocument{Selections: sels}
}

// Buffers are built with flatbuffers.Builder directly, independent of package wire.

func buildDocument(d wireDocument) []byte {
	b := flatbuffers.NewBuilder(0)
	sels := selectionVector(b, d.Selections)
	frags := make([]flatbuffers.UOffsetT, len(d.Fragments))
	for i, fr := range d.Fragments {
		name := createString(b, fr.Name)
		children := selectionVector(b, fr.Selections)
		b.StartObject(2)
		slot(b, 0, name)
		slot(b, 1, children)
		frags[i] = b.EndObject()
	}
	var fragVec flatbuffers.UOffsetT
	if d.Fragments != nil {
		fragVec = offsetVector(b, frags)
	}
	b.StartObject(3)
	if d.Mutation {
		b.PrependBoolSlot(0, true, false)
	}
	slot(b, 1, sels)
	slot(b, 2, fragVec)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}

func selectionVector(b *flatbuffers.Builder, sels []wireSelection) flatbuffers.UOffsetT {
	if sels == nil {
		return 0
	}
	offs := make([]flatbuffers.UOffsetT, len(sels))
	for i := range sels {
		offs[i] = selection(b, &sels[i])
	}
	return offsetVector(b, offs)
}

func selection(b *flatbuffers.Builder, s *wireSelection) flatbuffers.UOffsetT {
	var strs [5]flatbuffers.UOffsetT
	for i, str := range [...]string{s.Name, s.Fragment, s.Arguments, s.Include, s.Skip} {
		strs[i] = createString(b, str)
	}
	children := selectionVector(b, s.Selections)
	b.StartObject(7)
	if s.ID != nil {
		b.PrependUint16(*s.ID)
		b.Slot(0)
	}
	for i, off := range strs {
		slot(b, i+1, off)
	}
	slot(b, 6, children)
	return b.EndObject()
}

func buildRequest(ops ...wireOperation) []byte {
	b := flatbuffers.NewBuilder(0)
	offs := make([]flatbuffers.UOffsetT, len(ops))
	for i, op := range ops {
		docBytes := createBytes(b, op.Document)
		vars := make([]flatbuffers.UOffsetT, len(op.Variables))
		for j, v := range op.Variables {
			name := createString(b, v.Name)
			input := createBytes(b, v.Input)
			b.StartObject(3)
			slot(b, 0, name)
			slot(b, 1, input)
			if v.Bool {
				b.PrependBoolSlot(2, true, false)
			}
			vars[j] = b.EndObject()
		}
		var varVec flatbuffers.UOffsetT
		if op.Variables != nil {
			varVec = offsetVector(b, vars)
		}
		sig := createBytes(b, op.Signature)
		b.StartObject(3)
		slot(b, 0, docBytes)
		slot(b, 1, varVec)
		slot(b, 2, sig)
		offs[i] = b.EndObject()
	}
	list := offsetVector(b, offs)
	b.StartObject(1)
	slot(b, 0, list)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}

// userInput builds a UserInput table, the variable input of user and createUser.
func userInput(id int32) []byte {
	b := flatbuffers.NewBuilder(0)
	b.StartObject(1)
	b.PrependInt32Slot(0, id, 0)
	b.Finish(b.EndObject())
	return b.FinishedBytes()
}

func createString(b *flatbuffers.Builder, s string) flatbuffers.UOffsetT {
	if s == "" {
		return 0
	}
	return b.CreateString(s)
}

func createBytes(b *flatbuffers.Builder, data []byte) flatbuffers.UOffsetT {
	if data == nil {
		return 0
	}
	return b.CreateByteVector(data)
}

func offsetVector(b *flatbuffers.Builder, offs []flatbuffers.UOffsetT) flatbuffers.UOffsetT {
	b.StartVector(flatbuffers.SizeUOffsetT, len(offs), flatbuffers.SizeUOffsetT)
	for i := len(offs) - 1; i >= 0; i-- {
		b.PrependUOffsetT(offs[i])
	}
	return b.EndVector(len(offs))
}

// slot writes an offset slot; 0 means absent, so it is skipped.
func slot(b *flatbuffers.Builder, id int, off flatbuffers.UOffsetT) {
	if off != 0 {
		b.PrependUOffsetTSlot(id, off, 0)
	}
}

// parseOne parses a one-operation request and fails on a request-level error.
func parseOne(t testing.TB, p *Parser, d wireDocument, vars ...wireVariable) (*Operation, *Error) {
	t.Helper()
	results, err := p.Parse(buildRequest(wireOperation{Document: buildDocument(d), Variables: vars}))
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	return results[0].Operation, results[0].Err
}

// render prints an operation as "root{child sub{leaf}} other", for compact asserts.
func render(op *Operation) string {
	parts := make([]string, len(op.Fields))
	for i, fl := range op.Fields {
		parts[i] = fl.Op.Name + renderSelection(fl.Selection)
	}
	return strings.Join(parts, " ")
}

func renderSelection(sel []wire.Selection) string {
	if sel == nil {
		return ""
	}
	parts := make([]string, len(sel))
	for i, s := range sel {
		parts[i] = s.Field.Name + renderSelection(s.Children)
	}
	return "{" + strings.Join(parts, " ") + "}"
}

func TestHelpers(t *testing.T) {
	plan, err := reflection.New().Analyze(reflect.TypeFor[wireDocument]())
	if err != nil {
		t.Fatal(err)
	}
	want := wireDocument{
		Mutation:   true,
		Selections: []wireSelection{fid(0, f("name")), spread("F")},
		Fragments:  []wireFragment{{Name: "F", Selections: []wireSelection{f("id")}}},
	}
	v, err := wire.Decode(buildDocument(want), plan)
	if err != nil {
		t.Fatal(err)
	}
	if got := v.Interface().(wireDocument); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
