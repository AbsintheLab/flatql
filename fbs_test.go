package flatql

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/AbsintheLab/flatql/internal/testbody"
)

func TestFBS(t *testing.T) {
	t.Run("registration after FBS", func(t *testing.T) {
		e := New(Config{})
		if err := e.Query("me", me{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(e.FBS(), "  me: api.User (id: 0);\n") {
			t.Fatalf("FBS:\n%s", e.FBS())
		}
		// FBS does not freeze the schema: registration still works.
		if err := e.Mutation("create", create{}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(e.FBS(), "  create: api.User (id: 0);\n") {
			t.Fatalf("FBS after registration:\n%s", e.FBS())
		}
	})

	t.Run("concurrent", func(t *testing.T) {
		e := engine(t, Config{})
		body := testbody.Request(op("me", "name"))
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				for range 20 {
					if !strings.HasSuffix(e.FBS(), "root_type flatql.Batch;\n") {
						t.Error("truncated FBS")
						return
					}
				}
			})
			wg.Go(func() {
				for range 20 {
					if w := post(t, e, body); w.Code != 200 {
						t.Errorf("status %d", w.Code)
						return
					}
				}
			})
		}
		wg.Go(func() {
			for i := range 20 {
				// Either registered before the first request or refused after it.
				if err := e.Field(fmt.Sprintf("User.late%d", i), posts{}); err != nil && !strings.Contains(err.Error(), "already serving") {
					t.Errorf("unexpected error %v", err)
				}
			}
		})
		wg.Wait()
	})
}

type schemaOut struct{ Data string }

// schemaQuery is the D-15 replacement for introspection: a query of the user's own.
type schemaQuery struct{ e *Engine }

func (q schemaQuery) Perform(context.Context, struct{}) schemaOut {
	return schemaOut{Data: q.e.FBS()}
}

func TestFBSQuery(t *testing.T) {
	e := New(Config{DevMode: true})
	if err := e.Query("schema", schemaQuery{e}); err != nil {
		t.Fatal(err)
	}
	w := post(t, e, testbody.Request(op("schema")), "Accept", "application/json")
	var got struct {
		Responses []struct {
			Data struct{ Schema string } `json:"data"`
		} `json:"responses"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		t.Fatalf("status %d body %s: %v", w.Code, w.Body, err)
	}
	if len(got.Responses) != 1 || got.Responses[0].Data.Schema != e.FBS() {
		t.Fatalf("body %s", w.Body)
	}
	if !strings.Contains(e.FBS(), "  schema: string (id: 0);\n") {
		t.Fatalf("FBS:\n%s", e.FBS())
	}
}
