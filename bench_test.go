package flatql_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"

	"github.com/AbsintheLab/flatql"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

// The benchmarks run the fixture of internal/testbody behind flatQL and behind a
// hand-written JSON endpoint.

const (
	benchUserID   = 7
	contentFlatQL = "application/vnd.flatql+flatbuffers"
)

func jsonHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /user", func(w http.ResponseWriter, r *http.Request) {
		var in testbody.UserInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, testbody.UserResponse(testbody.GetUser{}.Perform(r.Context(), in).Data))
	})
	mux.HandleFunc("POST /users", func(w http.ResponseWriter, r *http.Request) {
		users := testbody.ListUsers{}.Perform(r.Context(), struct{}{}).Data
		posts := testbody.UserPosts{}.Perform(r.Context(), users).Data
		writeJSON(w, testbody.UsersResponse(users, posts))
	})
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	// A write error means the client is gone; the status is already sent.
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return
	}
}

type bench struct {
	engine, cold        *flatql.Engine
	typed               *flatql.Engine // engine registered through flatql.Func
	json                http.Handler
	flatUser, flatUsers []byte
	coldA, coldB        []byte // the user request, fields in two orders
	jsonUser, jsonUsers []byte
}

func newBench(tb testing.TB) *bench {
	tb.Helper()
	register := func(c flatql.Config) *flatql.Engine {
		e := flatql.New(c)
		if err := testbody.Register(e); err != nil {
			tb.Fatal(err)
		}
		return e
	}

	typed := flatql.Default()
	if err := registerFuncs(typed); err != nil {
		tb.Fatal(err)
	}

	return &bench{
		typed:  typed,
		engine: register(flatql.Config{}),
		// A cache of one entry and two alternating documents: every request misses.
		cold:      register(flatql.Config{PlanCacheSize: 1}),
		json:      jsonHandler(),
		flatUser:  testbody.UserRequest(benchUserID, "id", "name", "email"),
		flatUsers: testbody.UsersRequest(),
		coldA:     testbody.UserRequest(benchUserID, "id", "name", "email"),
		coldB:     testbody.UserRequest(benchUserID, "email", "name", "id"),
		jsonUser:  fmt.Appendf(nil, `{"id":%d}`, benchUserID),
		jsonUsers: []byte(`{}`),
	}
}

func serve(tb testing.TB, h http.Handler, path string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		tb.Fatalf("%s: status %d", path, w.Code)
	}
	return w
}

// Slot IDs follow the fixture: Query.user 0, Query.users 1; User.id 0, name 1,
// email 2, posts 5 (after the 5 struct fields); Post.title 1.

// fbData returns the data table of the only response in buf.
func fbData(tb testing.TB, buf []byte) *flatbuffers.Table {
	tb.Helper()
	data, err := testbody.Data(buf)
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

// fbUser maps a User table as JSON would decode it: numbers as float64.
func fbUser(u *flatbuffers.Table, fields ...string) map[string]any {
	m := map[string]any{}
	for _, f := range fields {
		switch f {
		case "id":
			m[f] = float64(u.GetInt32Slot(testbody.Slot(0), 0))
		case "name":
			m[f] = testbody.String(u, 1)
		case "email":
			m[f] = testbody.String(u, 2)
		case "posts":
			var posts []any
			for i := range testbody.Len(u, 5) {
				posts = append(posts, map[string]any{"title": testbody.String(testbody.Table(u, 5, i), 1)})
			}
			m[f] = posts
		}
	}
	return m
}

func decodeJSON(tb testing.TB, body []byte) map[string]any {
	tb.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		tb.Fatal(err)
	}
	return m
}

func TestBenchScenarios(t *testing.T) {
	f := newBench(t)

	t.Run("user", func(t *testing.T) {
		want := decodeJSON(t, serve(t, f.json, "/user", f.jsonUser).Body.Bytes())
		for name, body := range map[string][]byte{"warm": f.flatUser, "cold A": f.coldA, "cold B": f.coldB} {
			e := f.engine
			if name != "warm" {
				e = f.cold
			}
			w := serve(t, e, "/wire", body)
			if ct := w.Header().Get("Content-Type"); ct != contentFlatQL {
				t.Fatalf("%s: content type %q", name, ct)
			}
			got := map[string]any{"user": fbUser(testbody.Child(fbData(t, w.Body.Bytes()), 0), "id", "name", "email")}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s: flatQL %v, JSON %v", name, got, want)
			}
		}
		if want["user"].(map[string]any)["name"] != fmt.Sprintf("user %d", benchUserID) {
			t.Fatalf("wrong user %v", want)
		}
	})

	t.Run("users", func(t *testing.T) {
		want := decodeJSON(t, serve(t, f.json, "/users", f.jsonUsers).Body.Bytes())
		data := fbData(t, serve(t, f.engine, "/wire", f.flatUsers).Body.Bytes())
		var users []any
		for i := range testbody.Len(data, 1) {
			users = append(users, fbUser(testbody.Table(data, 1, i), "id", "name", "posts"))
		}
		got := map[string]any{"users": users}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("flatQL and JSON differ:\nflatQL %v\nJSON   %v", got, want)
		}
		if len(users) != testbody.BenchUsers || len(users[0].(map[string]any)["posts"].([]any)) != testbody.PostsPerUser {
			t.Fatalf("%d users", len(users))
		}
	})
}

// BenchmarkServe measures a whole request through ServeHTTP on both sides. httptest
// adds the same overhead to each.
func BenchmarkServe(b *testing.B) {
	f := newBench(b)
	run := func(h http.Handler, path string, bodies ...[]byte) func(*testing.B) {
		return func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				serve(b, h, path, bodies[i%len(bodies)])
				i++
			}
		}
	}
	b.Run("flatql/user", run(f.engine, "/wire", f.flatUser))
	b.Run("func/user", run(f.typed, "/wire", f.flatUser))
	b.Run("json/user", run(f.json, "/user", f.jsonUser))
	b.Run("flatql/users", run(f.engine, "/wire", f.flatUsers))
	b.Run("func/users", run(f.typed, "/wire", f.flatUsers))
	b.Run("json/users", run(f.json, "/users", f.jsonUsers))
	// Alternating documents through a one-entry cache: parsing and validation every time.
	b.Run("flatql/user-cold", run(f.cold, "/wire", f.coldA, f.coldB))
}

// BenchmarkRoundTrip measures a request as its client sees it: over loopback HTTP with
// keep-alive, until every selected field was read from the answer. The JSON client
// unmarshals into the DTO; the flatQL client reads the fields from the buffer.
func BenchmarkRoundTrip(b *testing.B) {
	f := newBench(b)
	run := func(h http.Handler, path string, body []byte, read func([]byte) error) func(*testing.B) {
		return func(b *testing.B) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			b.ReportAllocs()
			for b.Loop() {
				resp, err := srv.Client().Post(srv.URL+path, "", bytes.NewReader(body))
				if err != nil {
					b.Fatal(err)
				}
				out, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != http.StatusOK {
					b.Fatal(resp.StatusCode, err)
				}
				if err := read(out); err != nil {
					b.Fatal(err)
				}
			}
		}
	}

	readUser := func(out []byte) error {
		data, err := testbody.Data(out)
		if err != nil {
			return err
		}
		u := testbody.Child(data, 0)
		benchSink = testbody.UserDTO{ID: u.GetInt32Slot(testbody.Slot(0), 0), Name: testbody.String(u, 1), Email: testbody.String(u, 2)}
		return nil
	}
	readUsers := func(out []byte) error {
		data, err := testbody.Data(out)
		if err != nil {
			return err
		}
		users := make([]testbody.UserPostsDTO, testbody.Len(data, 1))
		for i := range users {
			u := testbody.Table(data, 1, i)
			posts := make([]testbody.PostDTO, testbody.Len(u, 5))
			for j := range posts {
				posts[j].Title = testbody.String(testbody.Table(u, 5, j), 1)
			}
			users[i] = testbody.UserPostsDTO{ID: u.GetInt32Slot(testbody.Slot(0), 0), Name: testbody.String(u, 1), Posts: posts}
		}
		benchSink = users
		return nil
	}
	jsonUser := func(out []byte) error {
		var v struct{ User testbody.UserDTO }
		err := json.Unmarshal(out, &v)
		benchSink = v.User
		return err
	}
	jsonUsers := func(out []byte) error {
		var v struct{ Users []testbody.UserPostsDTO }
		err := json.Unmarshal(out, &v)
		benchSink = v.Users
		return err
	}
	b.Run("flatql/user", run(f.engine, "/wire", f.flatUser, readUser))
	b.Run("json/user", run(f.json, "/user", f.jsonUser, jsonUser))
	b.Run("flatql/users", run(f.engine, "/wire", f.flatUsers, readUsers))
	b.Run("json/users", run(f.json, "/users", f.jsonUsers, jsonUsers))
}

var benchSink any // keeps the clients' reads from being optimized away
