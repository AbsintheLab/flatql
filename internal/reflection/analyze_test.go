package reflection

import (
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func analyze(t *testing.T, v any) *Plan {
	t.Helper()
	p, err := New().Analyze(reflect.TypeOf(v))
	if err != nil {
		t.Fatalf("Analyze(%T): %v", v, err)
	}
	return p
}

func field(t *testing.T, p *Plan, name string) Field {
	t.Helper()
	for _, f := range p.Fields {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("%s has no field %q", p.Name, name)
	return Field{}
}

type Scalars struct {
	Bool    bool
	Int8    int8
	Int16   int16
	Int32   int32
	Int64   int64
	Uint8   uint8
	Uint16  uint16
	Uint32  uint32
	Uint64  uint64
	Float32 float32
	Float64 float64
	Int     int
	Uint    uint
	String  string
	Bytes   []byte
}

func TestAnalyzeScalars(t *testing.T) {
	p := analyze(t, Scalars{})
	if p.Name != "Scalars" || len(p.Fields) != 15 {
		t.Fatalf("plan = %s with %d fields, want Scalars with 15", p.Name, len(p.Fields))
	}
	want := map[string]Kind{
		"bool": KindBool, "int8": KindByte, "int16": KindShort, "int32": KindInt,
		"int64": KindLong, "uint8": KindUByte, "uint16": KindUShort, "uint32": KindUInt,
		"uint64": KindULong, "float32": KindFloat, "float64": KindDouble,
		"int": KindLong, "uint": KindULong, "string": KindString,
	}
	for name, kind := range want {
		f := field(t, p, name)
		if f.Type.Kind != kind || f.Optional {
			t.Errorf("%s: kind %d optional %v, want kind %d required", name, f.Type.Kind, f.Optional, kind)
		}
	}
	b := field(t, p, "bytes")
	if b.Type.Kind != KindVector || b.Type.Elem.Kind != KindUByte {
		t.Errorf("bytes: got %+v, want vector of ubyte", b.Type)
	}
}

// Hash has text methods on the pointer for decoding, like uuid.UUID.
type Hash [16]byte

func (h Hash) MarshalText() ([]byte, error) { return []byte(hex.EncodeToString(h[:])), nil }
func (h *Hash) UnmarshalText(b []byte) error {
	_, err := hex.Decode(h[:], b)
	return err
}

type TextTypes struct {
	At   time.Time
	Hash Hash
}

func TestAnalyzeTextTypes(t *testing.T) {
	p := analyze(t, TextTypes{})
	for _, name := range []string{"at", "hash"} {
		f := field(t, p, name)
		if f.Type.Kind != KindString || !f.Type.Text {
			t.Errorf("%s: got %+v, want text string", name, f.Type)
		}
	}
}

type Item struct{ ID int64 }

type Vectors struct {
	Names  []string
	Fixed  [4]int32
	Items  []Item
	Ptrs   []*Item
	Hashes []Hash
}

func TestAnalyzeVectors(t *testing.T) {
	p := analyze(t, Vectors{})

	names := field(t, p, "names").Type
	if names.Kind != KindVector || names.Elem.Kind != KindString || names.FixedLen != 0 {
		t.Errorf("names: got %+v", names)
	}
	fixed := field(t, p, "fixed").Type
	if fixed.Kind != KindVector || fixed.Elem.Kind != KindInt || fixed.FixedLen != 4 {
		t.Errorf("fixed: got %+v", fixed)
	}
	items := field(t, p, "items").Type
	if items.Kind != KindVector || items.Elem.Kind != KindTable || items.Nullable {
		t.Errorf("items: got %+v", items)
	}
	ptrs := field(t, p, "ptrs").Type
	if ptrs.Kind != KindVector || ptrs.Elem.Kind != KindTable || !ptrs.Nullable {
		t.Errorf("ptrs: got %+v", ptrs)
	}
	if items.Elem.Table != ptrs.Elem.Table {
		t.Error("[]Item and []*Item must share the Item plan")
	}
	hashes := field(t, p, "hashes").Type
	if hashes.Kind != KindVector || hashes.Elem.Kind != KindString || !hashes.Elem.Text {
		t.Errorf("hashes: got %+v", hashes)
	}
}

type Optionals struct {
	Age   *int32
	Item  *Item
	Names *[]string
	Plain int32
}

func TestAnalyzeOptional(t *testing.T) {
	p := analyze(t, Optionals{})
	for name, kind := range map[string]Kind{"age": KindInt, "item": KindTable, "names": KindVector} {
		f := field(t, p, name)
		if !f.Optional || f.Type.Kind != kind {
			t.Errorf("%s: optional %v kind %d, want optional kind %d", name, f.Optional, f.Type.Kind, kind)
		}
	}
	if field(t, p, "plain").Optional {
		t.Error("plain: want required")
	}
}

type Order struct {
	ID    int64
	Owner Item
}

func TestAnalyzeNestedTable(t *testing.T) {
	p := analyze(t, Order{})
	owner := field(t, p, "owner").Type
	if owner.Kind != KindTable || owner.Table == nil || owner.Table.Name != "Item" {
		t.Fatalf("owner: got %+v", owner)
	}
	if field(t, owner.Table, "id").Type.Kind != KindLong {
		t.Error("Item.id: want long")
	}
}

type Upload struct{ Avatar File }

func TestAnalyzeFile(t *testing.T) {
	p := analyze(t, Upload{})
	f := field(t, p, "avatar").Type
	if f.Kind != KindTable || f.Table.Name != "File" {
		t.Fatalf("avatar: got %+v", f)
	}
	want := []struct {
		name string
		id   uint16
		kind Kind
	}{{"name", 0, KindString}, {"contentType", 1, KindString}, {"data", 2, KindVector}}
	for _, w := range want {
		got := field(t, f.Table, w.name)
		if got.ID != w.id || got.Type.Kind != w.kind {
			t.Errorf("File.%s: id %d kind %d, want id %d kind %d", w.name, got.ID, got.Type.Kind, w.id, w.kind)
		}
	}
}

type (
	WithMap        struct{ Meta map[string]string }
	WithAny        struct{ Value any }
	WithFunc       struct{ Fn func() }
	WithChan       struct{ C chan int }
	WithComplex64  struct{ C complex64 }
	WithComplex    struct{ C complex128 }
	WithUintptr    struct{ P uintptr }
	WithMatrix     struct{ Rows [][]int }
	WithPtrPtr     struct{ P **int }
	WithAnonymous  struct{ Point struct{ X int } }
	Generic[T any] struct{ Value T }
	WithGeneric    struct{ G Generic[int] }
	Embedded       struct{ Item }
)

func TestAnalyzeRejects(t *testing.T) {
	cases := []struct {
		v    any
		want []string
	}{
		{WithMap{}, []string{"WithMap.Meta", "map"}},
		{WithAny{}, []string{"WithAny.Value", "interface"}},
		{WithFunc{}, []string{"WithFunc.Fn", "func"}},
		{WithChan{}, []string{"WithChan.C", "chan"}},
		{WithComplex64{}, []string{"WithComplex64.C", "complex64"}},
		{WithComplex{}, []string{"WithComplex.C", "complex128"}},
		{WithUintptr{}, []string{"WithUintptr.P", "uintptr"}},
		{WithMatrix{}, []string{"WithMatrix.Rows", "vectors of vectors"}},
		{WithPtrPtr{}, []string{"WithPtrPtr.P", "pointer to pointer"}},
		{Embedded{}, []string{"Embedded.Item", "embedded"}},
		{WithAnonymous{}, []string{"WithAnonymous.Point", "named, non-generic"}},
		{WithGeneric{}, []string{"WithGeneric.G", "named, non-generic"}},
	}
	for _, c := range cases {
		_, err := New().Analyze(reflect.TypeOf(c.v))
		if err == nil {
			t.Errorf("%T: want error", c.v)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%T: error %q does not mention %q", c.v, err, w)
			}
		}
	}
}

func TestAnalyzeRejectsUnsafePointer(t *testing.T) {
	type WithUnsafe struct{ P unsafe.Pointer }
	_, err := New().Analyze(reflect.TypeOf(WithUnsafe{}))
	if err == nil || !strings.Contains(err.Error(), "WithUnsafe.P") || !strings.Contains(err.Error(), "unsafe.Pointer") {
		t.Errorf("error = %v, want path and unsafe.Pointer", err)
	}
}

func TestAnalyzeRejectsNonStruct(t *testing.T) {
	s := New()
	if _, err := s.Analyze(nil); err == nil {
		t.Error("nil type: want error")
	}
	if _, err := s.Analyze(reflect.TypeOf(1)); err == nil {
		t.Error("int: want error")
	}
}

type User struct {
	Name  string
	Posts []Post
	Best  *Post
}

type Post struct {
	Title  string
	Author User
}

func TestAnalyzeRecursive(t *testing.T) {
	s := New()
	u, err := s.Analyze(reflect.TypeOf(User{}))
	if err != nil {
		t.Fatal(err)
	}
	post := field(t, u, "posts").Type.Elem.Table
	if field(t, post, "author").Type.Table != u {
		t.Error("Post.author must point back to the User plan")
	}
	if field(t, u, "best").Type.Table != post {
		t.Error("User.best must reuse the Post plan")
	}
	if len(s.plans) != 2 {
		t.Errorf("plans = %d, want 2", len(s.plans))
	}
}

func TestAnalyzeCached(t *testing.T) {
	s := New()
	a, _ := s.Analyze(reflect.TypeOf(User{}))
	b, _ := s.Analyze(reflect.TypeOf(User{}))
	p, _ := s.Analyze(reflect.TypeOf(Post{}))
	if a != b || field(t, a, "posts").Type.Elem.Table != p {
		t.Error("analyzing the same type again must return the cached plan")
	}
}

func TestAnalyzeNameCollision(t *testing.T) {
	type User struct{ ID int64 }
	s := New()
	if _, err := s.Analyze(reflect.TypeOf(User{})); err != nil {
		t.Fatal(err)
	}
	type Holder struct{ Other Post } // Post reaches the package-level User
	_, err := s.Analyze(reflect.TypeOf(Holder{}))
	if err == nil || !strings.Contains(err.Error(), "type name User") || !strings.Contains(err.Error(), "flatql/internal/reflection") {
		t.Errorf("error = %v, want a User name collision naming the package paths", err)
	}
}

type Excluded struct {
	Name     string
	Password string `flatql:"-"`
	secret   string
	Age      int32
}

func TestAnalyzeExclusion(t *testing.T) {
	p := analyze(t, Excluded{secret: ""})
	if len(p.Fields) != 2 || p.Fields[0].Name != "name" || p.Fields[1].Name != "age" {
		t.Fatalf("fields = %+v, want name and age", p.Fields)
	}
	if p.Fields[1].ID != 1 {
		t.Errorf("age id = %d, want 1 (excluded fields take no position)", p.Fields[1].ID)
	}
}

type (
	DupNames struct {
		UserID string
		Other  string `flatql:"userID"`
	}
	BadName struct {
		X string `flatql:"9x"`
	}
)

func TestAnalyzeDuplicateNames(t *testing.T) {
	_, err := New().Analyze(reflect.TypeOf(DupNames{}))
	if err == nil || !strings.Contains(err.Error(), "DupNames.Other") || !strings.Contains(err.Error(), "DupNames.UserID") {
		t.Errorf("error = %v, want both fields named", err)
	}
	_, err = New().Analyze(reflect.TypeOf(BadName{}))
	if err == nil || !strings.Contains(err.Error(), "BadName.X") {
		t.Errorf("error = %v, want invalid name on BadName.X", err)
	}
}

type Slots struct {
	A string
	B string `flatql:",id=10"`
	C string
	D string `flatql:"dee,id=3"`
}

func TestSlotIDs(t *testing.T) {
	p := analyze(t, Slots{})
	want := map[string]uint16{"a": 0, "b": 10, "c": 2, "dee": 3}
	for name, id := range want {
		if got := field(t, p, name).ID; got != id {
			t.Errorf("%s id = %d, want %d", name, got, id)
		}
	}
}

type (
	SlotConflict struct {
		A string
		B string `flatql:",id=0"`
	}
	SlotNegative struct {
		A string `flatql:",id=-1"`
	}
	SlotTooBig struct {
		A string `flatql:",id=32765"`
	}
	SlotNotInt struct {
		A string `flatql:",id=x"`
	}
	SlotUnknown struct {
		A string `flatql:",parallel"`
	}
	SlotMax struct {
		A string `flatql:",id=32764"`
	}
)

func TestSlotIDErrors(t *testing.T) {
	_, err := New().Analyze(reflect.TypeOf(SlotConflict{}))
	if err == nil || !strings.Contains(err.Error(), "SlotConflict.B") || !strings.Contains(err.Error(), "SlotConflict.A") {
		t.Errorf("conflict: error = %v, want both fields named", err)
	}
	for _, v := range []any{SlotNegative{}, SlotTooBig{}, SlotNotInt{}, SlotUnknown{}} {
		_, err := New().Analyze(reflect.TypeOf(v))
		if err == nil || !strings.Contains(err.Error(), ".A") {
			t.Errorf("%T: error = %v, want error naming the field", v, err)
		}
	}
	if _, err := New().Analyze(reflect.TypeOf(SlotMax{})); err != nil {
		t.Errorf("id=32764 must be accepted: %v", err)
	}
}

type (
	GoodChild  struct{ X int }
	BadChild   struct{ M map[int]int }
	BrokenRoot struct {
		Good GoodChild
		Bad  BadChild
	}
)

func TestFailedAnalysisLeavesNoState(t *testing.T) {
	s := New()
	if _, err := s.Analyze(reflect.TypeOf(BrokenRoot{})); err == nil {
		t.Fatal("want error")
	}
	if len(s.plans) != 0 || len(s.names) != 0 {
		t.Errorf("plans = %d names = %d, want both empty", len(s.plans), len(s.names))
	}
	if _, err := s.Analyze(reflect.TypeOf(GoodChild{})); err != nil {
		t.Errorf("GoodChild after rollback: %v", err)
	}
}
