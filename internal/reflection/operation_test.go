package reflection

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type failure struct{ Err error }

func (f failure) Failed() error { return f.Err }

type GetUserInput struct{ ID int64 }

type GetUserOutput struct {
	failure
	Data User
}

type GetUser struct{}

func (GetUser) Perform(_ context.Context, in GetUserInput) GetUserOutput {
	return GetUserOutput{Data: User{Name: "u" + string(rune('0'+in.ID))}}
}

type CountOutput struct{ Data *int64 }

type Count struct{}

func (Count) Perform(context.Context, struct{}) CountOutput { return CountOutput{} }

type PtrUseCase struct{}

func (*PtrUseCase) Perform(context.Context, GetUserInput) GetUserOutput { return GetUserOutput{} }

func TestAddOperation(t *testing.T) {
	s := New()
	if err := s.AddQuery("user", GetUser{}); err != nil {
		t.Fatal(err)
	}
	op := s.Queries["user"]
	if op == nil || op.Name != "user" || op.Input != reflect.TypeOf(GetUserInput{}) {
		t.Fatalf("op = %+v", op)
	}
	if op.InputPlan == nil || field(t, op.InputPlan, "id").Type.Kind != KindLong {
		t.Errorf("input plan = %+v, want GetUserInput with id", op.InputPlan)
	}
	if op.Data.Kind != KindTable || op.Data.Table.Name != "User" || op.DataOptional || !op.HasFailed {
		t.Errorf("data = %+v optional %v failed %v", op.Data, op.DataOptional, op.HasFailed)
	}
	out := op.Perform.Call([]reflect.Value{reflect.ValueOf(context.Background()), reflect.ValueOf(GetUserInput{ID: 7})})[0]
	if got := out.FieldByIndex(op.DataIndex).Interface().(User).Name; got != "u7" {
		t.Errorf("Perform through the plan returned %q, want u7", got)
	}

	if err := s.AddMutation("count", Count{}); err != nil {
		t.Fatal(err)
	}
	c := s.Mutations["count"]
	if c.InputPlan != nil || c.HasFailed || c.Data.Kind != KindLong || !c.DataOptional {
		t.Errorf("count = %+v, want no input plan, no Failed, optional long", c)
	}

	if err := s.AddQuery("ptr", &PtrUseCase{}); err != nil {
		t.Errorf("pointer receiver passed as pointer: %v", err)
	}
	if err := s.AddQuery("byPtr", &GetUser{}); err != nil {
		t.Errorf("value receiver passed as pointer: %v", err)
	}
}

type (
	NoArity     struct{}
	NoContext   struct{}
	TwoResults  struct{}
	Variadic    struct{}
	ScalarOut   struct{}
	NoData      struct{}
	ScalarIn    struct{}
	BadFailed   struct{}
	PtrFailed   struct{}
	MapData     struct{}
	BadInput    struct{}
	badFailOut  struct{ Data int64 }
	ptrFailOut  struct{ Data int64 }
	mapDataOut  struct{ Data map[string]int }
	noDataOut   struct{ Value int64 }
	BadArgInput struct{ M map[int]int }
)

func (badFailOut) Failed() string { return "" }
func (*ptrFailOut) Failed() error { return nil }

func (NoArity) Perform(GetUserInput) GetUserOutput        { return GetUserOutput{} }
func (NoContext) Perform(int, GetUserInput) GetUserOutput { return GetUserOutput{} }
func (TwoResults) Perform(context.Context, GetUserInput) (GetUserOutput, error) {
	return GetUserOutput{}, nil
}
func (Variadic) Perform(context.Context, ...GetUserInput) GetUserOutput { return GetUserOutput{} }
func (ScalarOut) Perform(context.Context, GetUserInput) int             { return 0 }
func (NoData) Perform(context.Context, GetUserInput) noDataOut          { return noDataOut{} }
func (ScalarIn) Perform(context.Context, int) GetUserOutput             { return GetUserOutput{} }
func (BadFailed) Perform(context.Context, GetUserInput) badFailOut      { return badFailOut{} }
func (PtrFailed) Perform(context.Context, GetUserInput) ptrFailOut      { return ptrFailOut{} }
func (MapData) Perform(context.Context, GetUserInput) mapDataOut        { return mapDataOut{} }
func (BadInput) Perform(context.Context, BadArgInput) GetUserOutput     { return GetUserOutput{} }

func TestAddOperationErrors(t *testing.T) {
	cases := []struct {
		name string
		uc   any
		want string
	}{
		{"nil", nil, "nil"},
		{"typed nil", (*GetUser)(nil), "nil"},
		{"no Perform", struct{}{}, "Perform(context.Context, I) O"},
		{"no arity", NoArity{}, "Perform(context.Context, I) O"},
		{"no context", NoContext{}, "Perform(context.Context, I) O"},
		{"two results", TwoResults{}, "Perform(context.Context, I) O"},
		{"variadic", Variadic{}, "Perform(context.Context, I) O"},
		{"pointer receiver", PtrUseCase{}, "pass a pointer"},
		{"scalar output", ScalarOut{}, "Data"},
		{"no Data", NoData{}, "Data"},
		{"scalar input", ScalarIn{}, "must be a struct"},
		{"Failed wrong signature", BadFailed{}, "Failed"},
		{"Failed on pointer", PtrFailed{}, "Failed"},
		{"unsupported Data", MapData{}, "map"},
		{"unsupported input", BadInput{}, "BadArgInput.M"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New()
			err := s.AddQuery("op", c.uc)
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), `"op"`) {
				t.Fatalf("error = %v, want it to name the operation and mention %q", err, c.want)
			}
			if len(s.Queries) != 0 || len(s.plans) != 0 || len(s.names) != 0 {
				t.Errorf("failed registration left state: %d queries, %d plans", len(s.Queries), len(s.plans))
			}
		})
	}
}

func TestOperationNames(t *testing.T) {
	s := New()
	if err := s.AddQuery("user", GetUser{}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddQuery("user", GetUser{}); err == nil {
		t.Error("duplicate query: want error")
	}
	if err := s.AddMutation("user", GetUser{}); err != nil {
		t.Errorf("a mutation may share a query name: %v", err)
	}
	if err := s.AddMutation("user", GetUser{}); err == nil {
		t.Error("duplicate mutation: want error")
	}
	for _, n := range []string{"", "9a", "a-b", "a.b"} {
		if err := s.AddQuery(n, GetUser{}); err == nil {
			t.Errorf("query name %q: want error", n)
		}
	}
}

type (
	DraftsOutput struct {
		failure
		Data [][]Post
	}
	ScoreOutput struct{ Data []*int64 }
	Drafts      struct{}
	Score       struct{}
)

func (Drafts) Perform(context.Context, []User) DraftsOutput { return DraftsOutput{} }
func (Score) Perform(context.Context, []User) ScoreOutput   { return ScoreOutput{} }

func TestAddField(t *testing.T) {
	s := New() // the parent is analyzed from []User, before any query names it
	if err := s.AddField("User.drafts", Drafts{}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddField("User.score", Score{}); err != nil {
		t.Fatal(err)
	}
	u, _ := s.Analyze(reflect.TypeOf(User{}))

	drafts := field(t, u, "drafts")
	if drafts.ID != 3 || drafts.Index != nil || drafts.Resolver == nil || !drafts.Resolver.HasFailed {
		t.Errorf("drafts = %+v, want resolver at slot 3", drafts)
	}
	if drafts.Type.Kind != KindVector || drafts.Type.Elem.Table.Name != "Post" {
		t.Errorf("drafts type = %+v, want vector of Post", drafts.Type)
	}
	score := field(t, u, "score")
	if score.ID != 4 || score.Type.Kind != KindLong || !score.Optional {
		t.Errorf("score = %+v, want optional long at slot 4", score)
	}
	if drafts.Resolver.InputPlan != nil || drafts.Resolver.Input != reflect.TypeOf([]User{}) {
		t.Errorf("resolver input = %v plan %v, want []User and no plan", drafts.Resolver.Input, drafts.Resolver.InputPlan)
	}
}

type (
	PostsByUser  struct{}
	PtrParents   struct{}
	SingleParent struct{}
	NotSliceData struct{}
	MapElemData  struct{}
	FullParent   struct {
		A string `flatql:",id=32764"`
	}
	FullField   struct{}
	notSliceOut struct{ Data Post }
	mapElemOut  struct{ Data []map[int]int }
)

func (PostsByUser) Perform(context.Context, []Post) DraftsOutput     { return DraftsOutput{} }
func (PtrParents) Perform(context.Context, []*User) DraftsOutput     { return DraftsOutput{} }
func (SingleParent) Perform(context.Context, User) DraftsOutput      { return DraftsOutput{} }
func (NotSliceData) Perform(context.Context, []User) notSliceOut     { return notSliceOut{} }
func (MapElemData) Perform(context.Context, []User) mapElemOut       { return mapElemOut{} }
func (FullField) Perform(context.Context, []FullParent) DraftsOutput { return DraftsOutput{} }

func TestAddFieldErrors(t *testing.T) {
	cases := []struct {
		path string
		uc   any
		want string
	}{
		{"User", Drafts{}, "Type.field"},
		{"User.drafts.x", Drafts{}, "Type.field"},
		{".drafts", Drafts{}, "Type.field"},
		{"User.9x", Drafts{}, "Type.field"},
		{"User.drafts", PostsByUser{}, "[]User"},
		{"User.drafts", PtrParents{}, "[]User"},
		{"User.drafts", SingleParent{}, "[]User"},
		{"User.drafts", NotSliceData{}, "slice"},
		{"User.drafts", MapElemData{}, "map"},
		{"User.posts", Drafts{}, "already"},
		{"User.drafts", nil, "nil"},
		{"FullParent.more", FullField{}, "32764"},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s/%T", c.path, c.uc), func(t *testing.T) {
			s := New()
			err := s.AddField(c.path, c.uc)
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.path) {
				t.Fatalf("error = %v, want it to name %q and mention %q", err, c.path, c.want)
			}
		})
	}

	s := New()
	if err := s.AddField("User.drafts", Drafts{}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddField("User.drafts", Drafts{}); err == nil {
		t.Error("duplicate resolver field: want error")
	}
	u, _ := s.Analyze(reflect.TypeOf(User{}))
	if n := len(u.Fields); n != 4 {
		t.Errorf("User fields = %d, want 4 (failed registration must not add a field)", n)
	}
	if err := s.AddField("User.bad", MapElemData{}); err == nil {
		t.Error("map element: want error")
	}
	if n := len(u.Fields); n != 4 {
		t.Errorf("User fields = %d after a failed AddField, want 4", n)
	}
}

func TestOperationIDs(t *testing.T) {
	s := New()
	for _, n := range []string{"a", "b", "c"} {
		if err := s.AddQuery(n, GetUser{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddQuery("bad name", GetUser{}); err == nil {
		t.Fatal("want error") // a failed registration takes no ID
	}
	if err := s.AddQuery("d", GetUser{}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMutation("m", GetUser{}); err != nil {
		t.Fatal(err)
	}
	want := map[string]uint16{"a": 0, "b": 1, "c": 2, "d": 3}
	for n, id := range want {
		if got := s.Queries[n].ID; got != id {
			t.Errorf("query %s id = %d, want %d", n, got, id)
		}
	}
	if got := s.Mutations["m"].ID; got != 0 {
		t.Errorf("mutation id = %d, want 0 (independent from queries)", got)
	}
}

// funcPerform is a named function type that also has Perform: Perform must win.
type funcPerform func(context.Context, GetUserInput) (User, error)

func (funcPerform) Perform(context.Context, GetUserInput) GetUserOutput { return GetUserOutput{} }

func TestFuncOperation(t *testing.T) {
	s := New()
	getUser := func(_ context.Context, in GetUserInput) (User, error) {
		return User{Name: fmt.Sprint("u", in.ID)}, nil
	}
	if err := s.AddQuery("user", getUser); err != nil {
		t.Fatal(err)
	}
	op := s.Queries["user"]
	if !op.Func || op.HasFailed || op.Input != reflect.TypeOf(GetUserInput{}) || op.Data.Table.Name != "User" || op.InputPlan == nil {
		t.Fatalf("op = %+v", op)
	}
	res := op.Perform.Call([]reflect.Value{reflect.ValueOf(context.Background()), reflect.ValueOf(GetUserInput{ID: 7})})
	if got := res[0].Interface().(User).Name; got != "u7" || !res[1].IsNil() {
		t.Errorf("function through the plan returned %q, %v", got, res[1])
	}
	if err := s.AddMutation("count", func(context.Context, struct{}) (*int64, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if m := s.Mutations["count"]; !m.Func || m.InputPlan != nil || !m.DataOptional {
		t.Errorf("count = %+v", m)
	}

	t.Run("batched field", func(t *testing.T) {
		if err := s.AddField("User.drafts", func(context.Context, []User) ([][]Post, error) { return nil, nil }); err != nil {
			t.Fatal(err)
		}
		f := field(t, s.plans[reflect.TypeOf(User{})], "drafts")
		if f.Resolver == nil || !f.Resolver.Func || f.Type.Kind != KindVector {
			t.Fatalf("drafts = %+v", f)
		}
	})

	t.Run("Perform wins", func(t *testing.T) {
		s := New()
		if err := s.AddQuery("user", funcPerform(nil)); err != nil {
			t.Fatal(err)
		}
		if op := s.Queries["user"]; op.Func || !op.HasFailed {
			t.Fatalf("op = %+v, want the Perform form", op)
		}
	})
}

func TestFuncOperationErrors(t *testing.T) {
	var nilFunc func(context.Context, GetUserInput) (User, error)
	cases := map[string]any{
		"nil function":  nilFunc,
		"no context":    func(int, GetUserInput) (User, error) { return User{}, nil },
		"one parameter": func(context.Context) (User, error) { return User{}, nil },
		"one result":    func(context.Context, GetUserInput) User { return User{} },
		"no error":      func(context.Context, GetUserInput) (User, int) { return User{}, 0 },
		"variadic":      func(context.Context, ...GetUserInput) (User, error) { return User{}, nil },
		"unnamed input": func(context.Context, struct{ ID int64 }) (User, error) { return User{}, nil },
		"no Perform":    struct{}{},
	}
	for name, uc := range cases {
		t.Run(name, func(t *testing.T) {
			s := New()
			err := s.AddQuery("op", uc)
			if err == nil || !strings.Contains(err.Error(), `"op"`) {
				t.Fatalf("error = %v, want it to name the operation", err)
			}
			if !strings.Contains(err.Error(), performSignature) || !strings.Contains(err.Error(), funcSignature) {
				t.Errorf("error = %v, want both accepted forms", err)
			}
			if len(s.Queries) != 0 || len(s.plans) != 0 || len(s.names) != 0 {
				t.Errorf("failed registration left state: %d queries, %d plans", len(s.Queries), len(s.plans))
			}
		})
	}
}
