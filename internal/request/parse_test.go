package request

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseRequest(t *testing.T) {
	p := newParser(t, defaultConfig())
	valid := wireOperation{Document: buildDocument(doc(f("users", f("id"))))}

	t.Run("one result per operation in order", func(t *testing.T) {
		count := wireOperation{Document: buildDocument(doc(f("count")))}
		results, err := p.Parse(buildRequest(valid, count, valid))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range results {
			if r.Err != nil {
				t.Fatal(r.Err)
			}
			got = append(got, render(r.Operation))
		}
		if want := []string{"users{id}", "count", "users{id}"}; !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("malformed body", func(t *testing.T) {
		body := buildRequest(valid)
		for _, b := range [][]byte{nil, {1, 2}, body[:len(body)-3]} {
			if results, err := p.Parse(b); err == nil || results != nil {
				t.Fatalf("Parse(%v) = %v, %v; want a request error", b, results, err)
			}
		}
	})

	t.Run("no operations", func(t *testing.T) {
		if _, err := p.Parse(buildRequest()); err == nil {
			t.Fatal("want a request error")
		}
	})

	t.Run("batch limit", func(t *testing.T) {
		ops := slices.Repeat([]wireOperation{valid}, 10)
		if _, err := p.Parse(buildRequest(ops...)); err != nil {
			t.Fatalf("10 operations: %v", err)
		}
		ops = append(ops, valid)
		if _, err := p.Parse(buildRequest(ops...)); err == nil || !strings.Contains(err.Error(), "10") {
			t.Fatalf("11 operations: got %v, want a request error naming the limit", err)
		}
	})

	t.Run("one invalid operation", func(t *testing.T) {
		bad := wireOperation{Document: buildDocument(doc(f("nope")))}
		results, err := p.Parse(buildRequest(valid, bad, valid))
		if err != nil {
			t.Fatal(err)
		}
		if results[1].Err == nil || results[1].Operation != nil {
			t.Fatalf("operation 1: %+v, want an error", results[1])
		}
		for _, i := range []int{0, 2} {
			if results[i].Err != nil || render(results[i].Operation) != "users{id}" {
				t.Fatalf("operation %d: %+v", i, results[i])
			}
		}
	})

	t.Run("malformed document", func(t *testing.T) {
		for _, d := range [][]byte{nil, {0, 0}, []byte("not a flatbuffer")} {
			results, err := p.Parse(buildRequest(wireOperation{Document: d}))
			if err != nil {
				t.Fatal(err)
			}
			if results[0].Err == nil {
				t.Fatalf("document %v: want an operation error", d)
			}
		}
	})

	t.Run("no selections", func(t *testing.T) {
		if _, e := parseOne(t, p, doc()); e == nil {
			t.Fatal("want an operation error")
		}
	})

	t.Run("error carries the path", func(t *testing.T) {
		_, e := parseOne(t, p, doc(f("user", f("best", f("nope")))))
		var target *Error
		if !errors.As(e, &target) {
			t.Fatalf("got %T, want *Error", e)
		}
		if want := []string{"user", "best"}; !slices.Equal(e.Path, want) {
			t.Fatalf("path %v, want %v", e.Path, want)
		}
		if !strings.Contains(e.Error(), "user.best: ") {
			t.Fatalf("message %q does not lead with the path", e.Error())
		}
	})
}

func TestOperationType(t *testing.T) {
	p := newParser(t, defaultConfig())

	op, e := parseOne(t, p, doc(f("count"), f("user", f("id"))))
	if e != nil {
		t.Fatal(e)
	}
	if op.Mutation || render(op) != "count user{id}" {
		t.Fatalf("query: mutation=%v %s", op.Mutation, render(op))
	}

	m := wireDocument{Mutation: true, Selections: []wireSelection{f("createUser", f("id"))}}
	op, e = parseOne(t, p, m)
	if e != nil {
		t.Fatal(e)
	}
	if !op.Mutation || render(op) != "createUser{id}" {
		t.Fatalf("mutation: mutation=%v %s", op.Mutation, render(op))
	}

	// Queries and mutations resolve against their own root only.
	if _, e := parseOne(t, p, doc(f("createUser", f("id")))); e == nil {
		t.Fatal("mutation selected in a query: want an error")
	}
	m.Selections = []wireSelection{f("count")}
	if _, e := parseOne(t, p, m); e == nil {
		t.Fatal("query selected in a mutation: want an error")
	}
}

func TestReferences(t *testing.T) {
	t.Run("by id and by name", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		// user is query 0; best is User slot 2, title is Post slot 0; followers is slot 6.
		op, e := parseOne(t, p, doc(fid(0, fid(2, fid(0)), f("followers", fid(1)))))
		if e != nil {
			t.Fatal(e)
		}
		if got := render(op); got != "user{best{title} followers{name}}" {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("exactly one reference", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		both := fid(0)
		both.Name = "user"
		withSpread := f("user", f("id"))
		withSpread.Fragment = "F"
		for _, s := range []wireSelection{{}, both, withSpread} {
			_, e := parseOne(t, p, doc(s))
			if e == nil || !strings.Contains(e.Detail, "exactly one") {
				t.Fatalf("%+v: got %v", s, e)
			}
		}
	})

	t.Run("refs mode", func(t *testing.T) {
		c := defaultConfig()
		c.Refs = RefsIDs
		p := newParser(t, c)
		if _, e := parseOne(t, p, doc(fid(2))); e != nil {
			t.Fatalf("RefsIDs with an id: %v", e)
		}
		if _, e := parseOne(t, p, doc(f("count"))); e == nil {
			t.Fatal("RefsIDs with a name: want an error")
		}

		c.Refs = RefsNames
		p = newParser(t, c)
		if _, e := parseOne(t, p, doc(f("count"))); e != nil {
			t.Fatalf("RefsNames with a name: %v", e)
		}
		if _, e := parseOne(t, p, doc(fid(2))); e == nil {
			t.Fatal("RefsNames with an id: want an error")
		}
	})

	t.Run("unknown reference", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		for _, tc := range []struct {
			doc  wireDocument
			ref  string
			path []string
		}{
			{doc(f("usr")), "usr", nil},
			{doc(fid(99)), "#99", nil},
			{doc(f("user", f("nam"))), "nam", []string{"user"}},
			{doc(f("user", fid(40))), "#40", []string{"user"}},
		} {
			_, e := parseOne(t, p, tc.doc)
			if e == nil || !strings.Contains(e.Detail, tc.ref) || !slices.Equal(e.Path, tc.path) {
				t.Fatalf("%s: got %v", tc.ref, e)
			}
			// No suggestions: the detail must not name the real field.
			for _, real := range []string{"user", "name"} {
				if real != tc.ref && strings.Contains(e.Detail, `"`+real+`"`) {
					t.Fatalf("%s: detail %q suggests %s", tc.ref, e.Detail, real)
				}
			}
		}
	})
}

func TestSelectionShape(t *testing.T) {
	p := newParser(t, defaultConfig())
	for _, tc := range []struct {
		name string
		doc  wireDocument
		ok   bool
	}{
		{"leaf root", doc(f("count")), true},
		{"leaf root with children", doc(f("count", f("id"))), false},
		{"table root without children", doc(f("user")), false},
		{"vector of tables without children", doc(f("users")), false},
		{"scalar with children", doc(f("user", f("id", f("x")))), false},
		{"string with children", doc(f("user", f("name", f("x")))), false},
		{"vector of strings with children", doc(f("user", f("best", f("tags", f("x"))))), false},
		{"vector of scalars", doc(f("user", f("scores"))), true},
		{"nested table without children", doc(f("user", f("best"))), false},
		{"vector of tables without children", doc(f("user", f("posts"))), false},
		{"optional table without children", doc(f("user", f("friend"))), false},
		{"resolver without children", doc(f("user", f("followers"))), false},
		{"composite with children", doc(f("user", f("friend", f("id")), f("followers", f("id")))), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := parseOne(t, p, tc.doc)
			if (e == nil) != tc.ok {
				t.Fatalf("got %v, want ok=%v", e, tc.ok)
			}
		})
	}
}

func TestArguments(t *testing.T) {
	p := newParser(t, defaultConfig())

	t.Run("allowed on root fields with input", func(t *testing.T) {
		s := f("user", f("id"))
		s.Arguments = "in"
		op, e := parseOne(t, p, doc(s), wireVariable{Name: "in", Input: userInput(7)})
		if e != nil {
			t.Fatal(e)
		}
		if got := op.Fields[0].Input.Interface(); got != (UserInput{ID: 7}) {
			t.Fatalf("input %+v", got)
		}
	})

	for _, tc := range []struct {
		name string
		doc  wireDocument
	}{
		{"non-root field", doc(f("user", wireSelection{Name: "id", Arguments: "in"}))},
		{"fragment spread", wireDocument{
			Selections: []wireSelection{{Fragment: "F", Arguments: "in"}},
			Fragments:  []wireFragment{{Name: "F", Selections: []wireSelection{f("count")}}},
		}},
		{"root without input", doc(wireSelection{Name: "count", Arguments: "in"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := parseOne(t, p, tc.doc, wireVariable{Name: "in", Input: userInput(7)})
			if e == nil || !strings.Contains(e.Detail, "arguments") {
				t.Fatalf("got %v, want an arguments error", e)
			}
		})
	}
}

func TestVariables(t *testing.T) {
	p := newParser(t, defaultConfig())
	withArgs := func(name string) wireSelection {
		s := f("user", f("id"))
		s.Arguments = name
		return s
	}

	t.Run("zero input without arguments", func(t *testing.T) {
		op, e := parseOne(t, p, doc(f("user", f("id")), f("users", f("id"))))
		if e != nil {
			t.Fatal(e)
		}
		if got := op.Fields[0].Input.Interface(); got != (UserInput{}) {
			t.Fatalf("user input %+v", got)
		}
		if got := op.Fields[1].Input.Type(); got != reflect.TypeFor[struct{}]() {
			t.Fatalf("users input type %v", got)
		}
	})

	t.Run("missing variable", func(t *testing.T) {
		_, e := parseOne(t, p, doc(withArgs("in")))
		if e == nil || !strings.Contains(e.Detail, `"in"`) {
			t.Fatalf("got %v, want an error naming the variable", e)
		}
	})

	t.Run("duplicate variable", func(t *testing.T) {
		v := wireVariable{Name: "in", Input: userInput(1)}
		_, e := parseOne(t, p, doc(withArgs("in")), v, v)
		if e == nil || !strings.Contains(e.Detail, `"in"`) {
			t.Fatalf("got %v, want an error naming the variable", e)
		}
	})

	t.Run("input fails to decode", func(t *testing.T) {
		bad := []byte{1, 2, 3}
		_, e := parseOne(t, p, doc(withArgs("in")), wireVariable{Name: "in", Input: bad})
		if e == nil || !slices.Equal(e.Path, []string{"user"}) {
			t.Fatalf("got %v, want an error on user", e)
		}
	})

	t.Run("unused variable ignored", func(t *testing.T) {
		_, e := parseOne(t, p, doc(f("count")), wireVariable{Name: "x", Input: []byte{1}})
		if e != nil {
			t.Fatal(e)
		}
	})

	t.Run("new variables on a cached document", func(t *testing.T) {
		d := doc(withArgs("in"))
		for _, id := range []int32{1, 2} {
			op, e := parseOne(t, p, d, wireVariable{Name: "in", Input: userInput(id)})
			if e != nil {
				t.Fatal(e)
			}
			if got := op.Fields[0].Input.Interface(); got != (UserInput{ID: id}) {
				t.Fatalf("input %+v, want id %d", got, id)
			}
		}
	})
}

func TestFragments(t *testing.T) {
	p := newParser(t, defaultConfig())
	frag := func(name string, sels ...wireSelection) wireFragment {
		return wireFragment{Name: name, Selections: sels}
	}

	t.Run("expanded against the spread type", func(t *testing.T) {
		d := wireDocument{
			Selections: []wireSelection{spread("Root"), f("user", f("best", spread("P")), spread("U"))},
			Fragments: []wireFragment{
				frag("Root", f("count")),
				frag("U", f("id"), f("friend", spread("U2"))),
				frag("U2", f("name")),
				// slot 0 is title on Post and id on User: the spread location decides.
				frag("P", fid(0)),
			},
		}
		op, e := parseOne(t, p, d)
		if e != nil {
			t.Fatal(e)
		}
		if got := render(op); got != "count user{best{title} id friend{name}}" {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("unused fragment ignored", func(t *testing.T) {
		d := wireDocument{
			Selections: []wireSelection{f("count")},
			Fragments:  []wireFragment{frag("Bad", f("nope"))},
		}
		if _, e := parseOne(t, p, d); e != nil {
			t.Fatal(e)
		}
	})

	for _, tc := range []struct {
		name  string
		doc   wireDocument
		named string
	}{
		{"unknown", doc(f("user", spread("X"))), `"X"`},
		{"duplicate", wireDocument{
			Selections: []wireSelection{f("count")},
			Fragments:  []wireFragment{frag("A", f("count")), frag("A", f("count"))},
		}, `"A"`},
		{"cycle", wireDocument{
			Selections: []wireSelection{f("user", spread("A"))},
			Fragments:  []wireFragment{frag("A", f("id"), spread("B")), frag("B", spread("A"))},
		}, `"A"`},
		{"self cycle", wireDocument{
			Selections: []wireSelection{f("user", spread("A"))},
			Fragments:  []wireFragment{frag("A", f("friend", spread("A")))},
		}, `"A"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, e := parseOne(t, p, tc.doc)
			if e == nil || !strings.Contains(e.Detail, tc.named) {
				t.Fatalf("got %v, want an error naming %s", e, tc.named)
			}
		})
	}
}

func TestDirectives(t *testing.T) {
	p := newParser(t, defaultConfig())
	yes := wireVariable{Name: "yes", Bool: true}
	no := wireVariable{Name: "no"}
	include := func(s wireSelection, v string) wireSelection { s.Include = v; return s }
	skip := func(s wireSelection, v string) wireSelection { s.Skip = v; return s }

	for _, tc := range []struct {
		name string
		doc  wireDocument
		want string
	}{
		{"include true", doc(f("user", include(f("id"), "yes"), f("name"))), "user{id name}"},
		{"include false", doc(f("user", include(f("id"), "no"), f("name"))), "user{name}"},
		{"skip true", doc(f("user", skip(f("id"), "yes"), f("name"))), "user{name}"},
		{"skip false", doc(f("user", skip(f("id"), "no"), f("name"))), "user{id name}"},
		{"both kept", doc(f("user", skip(include(f("id"), "yes"), "no"))), "user{id}"},
		{"both dropped by skip", doc(f("user", skip(include(f("id"), "yes"), "yes"), f("name"))), "user{name}"},
		{"root dropped", doc(include(f("count"), "no"), f("users", f("id"))), "users{id}"},
		{"spread dropped", wireDocument{
			Selections: []wireSelection{f("user", f("name"), include(spread("F"), "no"))},
			Fragments:  []wireFragment{{Name: "F", Selections: []wireSelection{f("id")}}},
		}, "user{name}"},
		{"spread condition reaches nested fields", wireDocument{
			Selections: []wireSelection{f("user", f("name"), skip(spread("F"), "yes"))},
			Fragments:  []wireFragment{{Name: "F", Selections: []wireSelection{f("friend", f("id"))}}},
		}, "user{name}"},
		{"all children dropped", doc(f("user", include(f("id"), "no"))), "user{}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, e := parseOne(t, p, tc.doc, yes, no)
			if e != nil {
				t.Fatal(e)
			}
			if got := render(op); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}

	t.Run("all children dropped keeps an empty selection", func(t *testing.T) {
		op, e := parseOne(t, p, doc(f("user", include(f("id"), "no"))), no)
		if e != nil {
			t.Fatal(e)
		}
		if sel := op.Fields[0].Selection; sel == nil || len(sel) != 0 {
			t.Fatalf("selection %#v, want empty and non-nil", sel)
		}
	})

	t.Run("missing directive variable", func(t *testing.T) {
		// Reported even when an enclosing condition already drops the selection.
		d := doc(f("user", include(f("friend", include(f("id"), "missing")), "no"), f("name")))
		_, e := parseOne(t, p, d, no)
		if e == nil || !strings.Contains(e.Detail, `"missing"`) {
			t.Fatalf("got %v, want an error naming the variable", e)
		}
	})
}

func TestMerge(t *testing.T) {
	p := newParser(t, defaultConfig())

	t.Run("duplicates merged recursively", func(t *testing.T) {
		d := wireDocument{
			Selections: []wireSelection{
				f("user", f("id"), f("best", f("title"))),
				f("count"),
				f("user", f("best", f("tags")), spread("F"), f("id")),
			},
			Fragments: []wireFragment{{Name: "F", Selections: []wireSelection{f("name"), f("best", f("title"))}}},
		}
		op, e := parseOne(t, p, d)
		if e != nil {
			t.Fatal(e)
		}
		if got := render(op); got != "user{id best{title tags} name} count" {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("root with the same arguments", func(t *testing.T) {
		a := f("user", f("id"))
		a.Arguments = "in"
		b := f("user", f("name"))
		b.Arguments = "in"
		op, e := parseOne(t, p, doc(a, b), wireVariable{Name: "in", Input: userInput(3)})
		if e != nil {
			t.Fatal(e)
		}
		if got := render(op); got != "user{id name}" {
			t.Fatalf("got %s", got)
		}
	})

	t.Run("root with different arguments", func(t *testing.T) {
		a := f("user", f("id"))
		a.Arguments = "a"
		b := f("user", f("id"))
		_, e := parseOne(t, p, doc(a, b), wireVariable{Name: "a", Input: userInput(3)})
		if e == nil || !slices.Equal(e.Path, []string{"user"}) {
			t.Fatalf("got %v, want an error on user", e)
		}
	})
}
