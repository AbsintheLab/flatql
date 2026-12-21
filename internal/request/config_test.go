package request

import (
	"strings"
	"testing"
)

func TestNew(t *testing.T) {
	t.Run("limits", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			edit func(*Config)
			want string
		}{
			{"depth zero", func(c *Config) { c.MaxDepth = 0 }, "MaxDepth"},
			{"depth above 30", func(c *Config) { c.MaxDepth = 31 }, "MaxDepth"},
			{"selections", func(c *Config) { c.MaxSelections = 0 }, "MaxSelections"},
			{"batch", func(c *Config) { c.MaxBatch = 0 }, "MaxBatch"},
			{"cache", func(c *Config) { c.CacheSize = 0 }, "CacheSize"},
			{"refs", func(c *Config) { c.Refs = RefsNames + 1 }, "Refs"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := defaultConfig()
				tc.edit(&c)
				_, err := New(fixtureSchema(t), c)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v, want an error naming %s", err, tc.want)
				}
			})
		}
	})

	t.Run("depth 30 accepted", func(t *testing.T) {
		c := defaultConfig()
		c.MaxDepth = 30
		if _, err := New(fixtureSchema(t), c); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("plans built once", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		req, docPlan := p.requestPlan, p.documentPlan
		if req == nil || docPlan == nil {
			t.Fatal("request plans not built by New")
		}
		if _, e := parseOne(t, p, doc(f("users", f("id")))); e != nil {
			t.Fatal(e)
		}
		if p.requestPlan != req || p.documentPlan != docPlan {
			t.Fatal("Parse replaced the request plans")
		}
	})

	t.Run("root index by id", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		for i, want := range []string{"user", "users", "count"} {
			if got := p.queryIDs[i].Name; got != want {
				t.Fatalf("query id %d is %s, want %s", i, got, want)
			}
		}
		if got := p.mutationIDs[0].Name; got != "createUser" {
			t.Fatalf("mutation id 0 is %s", got)
		}
	})
}
