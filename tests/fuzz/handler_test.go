package fuzz

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AbsintheLab/flatql"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

// FuzzServeHTTP posts arbitrary bodies to an engine. Whatever the body, the handler
// must not panic and must answer a FlatBuffers Batch with at least one response: a
// client always gets the envelope it can read (FR-20, NFR-08).
func FuzzServeHTTP(f *testing.F) {
	f.Add(testbody.UserRequest(7, "id", "name", "email"))
	f.Add(testbody.UsersRequest())
	f.Add(testbody.Request(testbody.Operation{ // a variable whose input is not a table
		Selections: []testbody.Selection{{Name: "user", Arguments: "in", Selections: []testbody.Selection{{Name: "id"}}}},
		Variables:  []testbody.Variable{{Name: "in", Input: []byte{1, 2, 3}}},
	}))
	f.Add([]byte{})

	e := flatql.New(flatql.Config{})
	if err := testbody.Register(e); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)))
		if ct := w.Header().Get("Content-Type"); ct != "application/vnd.flatql+flatbuffers" {
			t.Fatalf("status %d, Content-Type %q", w.Code, ct)
		}
		out := w.Body.Bytes()
		if len(out) < 4 {
			t.Fatalf("status %d, body of %d bytes", w.Code, len(out))
		}
		if n := testbody.Len(testbody.Root(out), 0); n < 1 {
			t.Fatalf("status %d, Batch with %d responses", w.Code, n)
		}
	})
}
