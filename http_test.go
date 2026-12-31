package flatql

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/valyala/fasthttp"

	"github.com/AbsintheLab/flatql/internal/testbody"
)

func TestServeHTTP(t *testing.T) {
	e := engine(t, Config{})
	body := testbody.Request(op("me", "name"), op("me", "id"))

	t.Run("POST", func(t *testing.T) {
		w := post(t, e, body)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/vnd.flatql+flatbuffers" {
			t.Fatalf("status %d content type %q", w.Code, w.Header().Get("Content-Type"))
		}
		if n := responses(t, w.Body.Bytes()); n != 2 {
			t.Fatalf("%d responses, want 2", n)
		}
	})

	t.Run("other methods", func(t *testing.T) {
		before := calls.Load()
		for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest(m, "/wire", strings.NewReader(string(body))))
			if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "POST" || w.Body.Len() != 0 {
				t.Fatalf("%s: status %d allow %q body %d", m, w.Code, w.Header().Get("Allow"), w.Body.Len())
			}
		}
		if calls.Load() != before {
			t.Fatal("a non-POST request executed a use case")
		}
	})

	t.Run("body over the limit", func(t *testing.T) {
		before := calls.Load()
		w := post(t, http.MaxBytesHandler(e, 8), body)
		if w.Code != http.StatusRequestEntityTooLarge || w.Body.Len() != 0 || calls.Load() != before {
			t.Fatalf("status %d body %d", w.Code, w.Body.Len())
		}
	})

	t.Run("body read fails", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/wire", failingReader{})
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest || w.Body.Len() != 0 {
			t.Fatalf("status %d body %d", w.Code, w.Body.Len())
		}
	})
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestServeHTTPCancelled(t *testing.T) {
	e := engine(t, Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := calls.Load()
	r := httptest.NewRequest(http.MethodPost, "/wire", strings.NewReader(string(testbody.Request(op("me", "name"))))).WithContext(ctx)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || w.Body.Len() != 0 || calls.Load() != before {
		t.Fatalf("status %d body %d", w.Code, w.Body.Len())
	}
}

func TestServeHTTPContext(t *testing.T) {
	e := engine(t, Config{DevMode: true})
	middleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, "from-middleware")))
	})
	w := post(t, middleware, testbody.Request(op("me", "name")), "Accept", "application/json")
	if !strings.Contains(w.Body.String(), `"name":"from-middleware"`) {
		t.Fatalf("body %s", w.Body)
	}
}

func TestHTTPStatus(t *testing.T) {
	e := engine(t, Config{})
	for _, tc := range []struct {
		name string
		body []byte
		want int
	}{
		{"success", testbody.Request(op("me", "name")), http.StatusOK},
		{"201 from HTTPStatus", testbody.Request(testbody.Operation{Mutation: true, Selections: op("create", "id").Selections}), http.StatusCreated},
		{"404 from NotFound", testbody.Request(op("missing", "name")), http.StatusNotFound},
		{"partial", testbody.Request(op("me", "name"), op("missing", "name")), http.StatusOK},
		{"mixed 4xx", testbody.Request(op("missing", "name"), op("forbidden", "name")), http.StatusBadRequest},
		{"mixed with 5xx", testbody.Request(op("missing", "name"), op("broken", "name")), http.StatusInternalServerError},
		{"malformed request", []byte("garbage"), http.StatusBadRequest},
		{"invalid operation", testbody.Request(op("nope", "name")), http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := post(t, e, tc.body)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
			if responses(t, w.Body.Bytes()) < 1 {
				t.Fatal("the envelope must be the body for every status")
			}
		})
	}
}

func TestStatusIsolated(t *testing.T) {
	// nullable returns []*User{nil}: encoding drops the only root, so the request failed.
	w := post(t, engine(t, Config{}), testbody.Request(op("nullable", "name")))
	if w.Code != http.StatusInternalServerError || responses(t, w.Body.Bytes()) != 1 {
		t.Fatalf("status %d", w.Code)
	}
}

func TestDevJSON(t *testing.T) {
	body := testbody.Request(testbody.Operation{Selections: []testbody.Selection{
		{Name: "me", Selections: []testbody.Selection{{Name: "name"}, {Name: "posts", Selections: []testbody.Selection{{Name: "title"}}}}},
	}})

	w := post(t, engine(t, Config{DevMode: true}), body, "Accept", "text/html, application/json;q=0.9")
	want := `{"responses":[{"data":{"me":{"name":"","posts":[{"title":"-post"}]}}}]}`
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" || w.Body.String() != want {
		t.Fatalf("status %d type %q body %s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}

	w = post(t, engine(t, Config{DevMode: true}), body)
	if w.Header().Get("Content-Type") != "application/vnd.flatql+flatbuffers" {
		t.Fatalf("dev mode without Accept: %q", w.Header().Get("Content-Type"))
	}

	w = post(t, engine(t, Config{}), body, "Accept", "application/json")
	if w.Header().Get("Content-Type") != "application/vnd.flatql+flatbuffers" || responses(t, w.Body.Bytes()) != 1 {
		t.Fatalf("Accept must be ignored outside dev mode: %q", w.Header().Get("Content-Type"))
	}
}

// fastRequest runs one request through FastHTTP, as fasthttp's server would.
func fastRequest(e *Engine, method string, body []byte, accept string, values map[string]string) *fasthttp.RequestCtx {
	var req fasthttp.Request
	req.Header.SetMethod(method)
	req.SetBody(body)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&req, nil, nil)
	for k, v := range values {
		ctx.SetUserValue(k, v)
	}
	e.FastHTTP(ctx)
	return ctx
}

func TestFastHTTP(t *testing.T) {
	e := engine(t, Config{DevMode: true})

	ctx := fastRequest(e, http.MethodPost, testbody.Request(op("me", "name")), "", nil)
	if ctx.Response.StatusCode() != 200 || string(ctx.Response.Header.ContentType()) != "application/vnd.flatql+flatbuffers" {
		t.Fatalf("status %d type %q", ctx.Response.StatusCode(), ctx.Response.Header.ContentType())
	}
	if n := responses(t, ctx.Response.Body()); n != 1 {
		t.Fatalf("%d responses", n)
	}

	before := calls.Load()
	ctx = fastRequest(e, http.MethodGet, testbody.Request(op("me", "name")), "", nil)
	if ctx.Response.StatusCode() != 405 || string(ctx.Response.Header.Peek("Allow")) != "POST" || calls.Load() != before {
		t.Fatalf("GET: status %d allow %q", ctx.Response.StatusCode(), ctx.Response.Header.Peek("Allow"))
	}

	// User values set by middleware (Fiber's Locals) reach the use case through the context.
	ctx = fastRequest(e, http.MethodPost, testbody.Request(op("me", "name")), "application/json", map[string]string{"tenant": "acme"})
	if body := string(ctx.Response.Body()); !strings.Contains(body, `"name":"acme"`) || string(ctx.Response.Header.ContentType()) != "application/json" {
		t.Fatalf("body %s", body)
	}

	ctx = fastRequest(e, http.MethodPost, testbody.Request(op("missing", "name")), "", nil)
	if ctx.Response.StatusCode() != 404 {
		t.Fatalf("missing: status %d", ctx.Response.StatusCode())
	}
}

func TestConcurrentFirstRequest(t *testing.T) {
	e := engine(t, Config{})
	body := testbody.Request(op("me", "name"))
	var wg sync.WaitGroup
	for range 8 {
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
		// Registration races the first requests: it either lands before the freeze or
		// fails, never both.
		for i := range 50 {
			err := e.Query("late"+string(rune('a'+i%26))+string(rune('a'+i/26)), me{})
			if err != nil && !strings.Contains(err.Error(), "already serving") {
				t.Errorf("unexpected error %v", err)
			}
		}
	})
	wg.Wait()
}

// TestConcurrentRequests checks that the pooled request state never leaks between
// requests: failing, single and batched-field requests run at once.
func TestConcurrentRequests(t *testing.T) {
	e := Default()
	if err := testbody.Register(e); err != nil {
		t.Fatal(err)
	}
	post := func(body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body)))
		return w
	}
	users := post(testbody.UsersRequest()).Body.Bytes()

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				id := int32((g*31+i)%testbody.BenchUsers + 1)
				data, err := testbody.Data(post(testbody.UserRequest(id, "id", "name")).Body.Bytes())
				if err != nil {
					t.Error(err)
					return
				}
				u := testbody.Child(data, 0)
				if got := u.GetInt32Slot(testbody.Slot(0), 0); got != id || testbody.String(u, 1) != fmt.Sprintf("user %d", id) {
					t.Errorf("asked user %d, got %d %q", id, got, testbody.String(u, 1))
				}
				if w := post(testbody.UserRequest(id, "nope")); w.Code != http.StatusBadRequest {
					t.Errorf("unknown field: status %d", w.Code)
				}
				if i%20 == 0 && !bytes.Equal(post(testbody.UsersRequest()).Body.Bytes(), users) {
					t.Error("users answer changed")
				}
			}
		})
	}
	wg.Wait()
}
