package request

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// nested selects friend n-1 times below user, ending in id: depth n+1.
func nested(n int) wireSelection {
	s := f("id")
	for range n - 1 {
		s = f("friend", s)
	}
	return f("user", s)
}

func TestLimits(t *testing.T) {
	t.Run("depth", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		if _, e := parseOne(t, p, doc(nested(9))); e != nil {
			t.Fatalf("depth 10: %v", e)
		}
		_, e := parseOne(t, p, doc(nested(10)))
		if e == nil || !strings.Contains(e.Detail, "10") {
			t.Fatalf("depth 11: got %v, want a depth error", e)
		}
	})

	t.Run("depth through fragments", func(t *testing.T) {
		c := defaultConfig()
		c.MaxDepth = 3
		p := newParser(t, c)
		d := wireDocument{
			Selections: []wireSelection{f("user", spread("A"))},
			Fragments: []wireFragment{
				{Name: "A", Selections: []wireSelection{f("friend", spread("B"))}},
				{Name: "B", Selections: []wireSelection{f("friend", f("id"))}},
			},
		}
		if _, e := parseOne(t, p, d); e == nil {
			t.Fatal("depth 4 through fragments: want an error")
		}
	})

	t.Run("30 levels accepted", func(t *testing.T) {
		c := defaultConfig()
		c.MaxDepth = 30
		p := newParser(t, c)
		if _, e := parseOne(t, p, doc(nested(29))); e != nil {
			t.Fatalf("depth 30: %v", e)
		}
	})

	t.Run("selection count", func(t *testing.T) {
		c := defaultConfig()
		c.MaxSelections = 4
		p := newParser(t, c)
		if _, e := parseOne(t, p, doc(f("user", f("id"), f("name"), f("friend", f("id"))))); e == nil || !strings.Contains(e.Detail, "4") {
			t.Fatalf("5 selections: got %v, want a count error", e)
		}
		// Counted before merging: the duplicate id still counts.
		_, e := parseOne(t, p, doc(f("user", f("id"), f("id"), f("id"), f("id"))))
		if e == nil || !strings.Contains(e.Detail, "4") {
			t.Fatalf("duplicates: got %v, want a count error", e)
		}
		if _, e := parseOne(t, p, doc(f("user", f("id"), f("name"), f("id")))); e != nil {
			t.Fatalf("4 selections: %v", e)
		}
	})

	t.Run("selection count includes skipped selections", func(t *testing.T) {
		c := defaultConfig()
		c.MaxSelections = 2
		p := newParser(t, c)
		s := f("id")
		s.Skip = "yes"
		if _, e := parseOne(t, p, doc(f("user", s, f("name"))), wireVariable{Name: "yes", Bool: true}); e == nil {
			t.Fatal("want a count error")
		}
	})

	for _, tc := range []struct {
		name string
		leaf []wireSelection
	}{
		{"fragment bomb", []wireSelection{f("id")}},
		{"empty fragment chain", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// F0 spreads F1 twice, F1 spreads F2 twice, ... 2^30 expansions without a limit.
			frags := make([]wireFragment, 31)
			for i := range 30 {
				next := fmt.Sprintf("F%d", i+1)
				frags[i] = wireFragment{Name: fmt.Sprintf("F%d", i), Selections: []wireSelection{spread(next), spread(next)}}
			}
			frags[30] = wireFragment{Name: "F30", Selections: tc.leaf}
			d := wireDocument{Selections: []wireSelection{f("user", spread("F0"))}, Fragments: frags}

			p := newParser(t, defaultConfig())
			start := time.Now()
			_, e := parseOne(t, p, d)
			if e == nil {
				t.Fatal("want a count error")
			}
			if took := time.Since(start); took > time.Second {
				t.Fatalf("took %v: the expansion did not stop at the limit", took)
			}
		})
	}
}
