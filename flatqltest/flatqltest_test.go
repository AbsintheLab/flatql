package flatqltest_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AbsintheLab/flatql"
	"github.com/AbsintheLab/flatql/flatqltest"
)

type User struct {
	ID   int32
	Name string
}

type userOut struct{ Data User }
type getUser struct{}

func (getUser) Perform(context.Context, struct{}) userOut { return userOut{} }

func engine(t *testing.T, names ...string) *flatql.Engine {
	t.Helper()
	e := flatql.New(flatql.Config{})
	for _, n := range names {
		if err := e.Query(n, getUser{}); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// fakeTB records what AssertCompatible reports. Its embedded TB is nil, so a call to
// any method not overridden here panics and shows up.
type fakeTB struct {
	testing.TB
	errors, logs []string
	fatal        string
}

func (f *fakeTB) Helper() {}
func (f *fakeTB) Errorf(format string, a ...any) {
	f.errors = append(f.errors, fmt.Sprintf(format, a...))
}
func (f *fakeTB) Logf(format string, a ...any) { f.logs = append(f.logs, fmt.Sprintf(format, a...)) }
func (f *fakeTB) Fatalf(format string, a ...any) {
	f.fatal = fmt.Sprintf(format, a...)
	runtime.Goexit() // as testing.T does
}

func assert(e *flatql.Engine, path string) *fakeTB {
	f := &fakeTB{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		flatqltest.AssertCompatible(f, e, path)
	}()
	<-done
	return f
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func contains(list []string, sub string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, sub) })
}

func TestAssertCompatible(t *testing.T) {
	e := engine(t, "user")
	current := e.FBS()

	t.Run("missing lock is created", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "testdata", "sub", "schema.lock")
		f := assert(e, path)
		if f.fatal != "" || f.errors != nil || !contains(f.logs, path) {
			t.Fatalf("%+v", f)
		}
		if read(t, path) != current {
			t.Fatal("lock is not the FBS text")
		}
	})

	t.Run("equal lock is left alone", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "schema.lock")
		write(t, path, current)
		past := time.Now().Add(-time.Hour).Truncate(time.Second)
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
		f := assert(e, path)
		info, err := os.Stat(path)
		if err != nil || f.fatal != "" || f.errors != nil || !info.ModTime().Equal(past) {
			t.Fatalf("%+v, mtime %v: %v", f, info.ModTime(), err)
		}
	})

	t.Run("breaking changes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "schema.lock")
		// The lock knew a field that is gone, and name with another type.
		lock := strings.Replace(current, "table User {\n  id: int (id: 0);\n  name: string (id: 1);\n", "table User {\n  id: int (id: 0);\n  name: int (id: 1);\n  age: int (id: 2);\n", 1)
		write(t, path, lock)
		f := assert(e, path)
		if f.fatal != "" || len(f.errors) != 2 ||
			!contains(f.errors, "api.User.age: removed") || !contains(f.errors, "api.User.name: type int -> string") {
			t.Fatalf("%+v", f)
		}
		if read(t, path) != lock {
			t.Fatal("a failing check must not touch the lock")
		}
	})

	t.Run("additions rewrite the lock", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "schema.lock")
		write(t, path, strings.Replace(current, "table User {\n  id: int (id: 0);\n  name: string (id: 1);\n", "table User {\n  id: int (id: 0);\n", 1))
		f := assert(e, path)
		if f.fatal != "" || f.errors != nil || !contains(f.logs, "api.User.name") {
			t.Fatalf("%+v", f)
		}
		if read(t, path) != current {
			t.Fatal("lock not rewritten")
		}
	})

	t.Run("unparseable lock", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "schema.lock")
		write(t, path, "garbage\n")
		if f := assert(e, path); !strings.Contains(f.fatal, path) || !strings.Contains(f.fatal, "line 1") {
			t.Fatalf("%+v", f)
		}
	})

	t.Run("unreadable lock", func(t *testing.T) {
		path := t.TempDir() // a directory cannot be read as a file
		if f := assert(e, path); !strings.Contains(f.fatal, path) {
			t.Fatalf("%+v", f)
		}
	})

	t.Run("lock cannot be created", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		write(t, file, "")
		path := filepath.Join(file, "schema.lock") // parent is a regular file
		if f := assert(e, path); !strings.Contains(f.fatal, path) {
			t.Fatalf("%+v", f)
		}
	})

	t.Run("lock cannot be rewritten", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		path := filepath.Join(t.TempDir(), "schema.lock")
		write(t, path, strings.Replace(current, "table User {\n  id: int (id: 0);\n  name: string (id: 1);\n", "table User {\n  id: int (id: 0);\n", 1))
		if err := os.Chmod(path, 0o444); err != nil {
			t.Fatal(err)
		}
		if f := assert(e, path); !strings.Contains(f.fatal, path) {
			t.Fatalf("%+v", f)
		}
	})
}

func TestAssertCompatibleReorder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schema.lock")
	if f := assert(engine(t, "a", "b"), path); f.fatal != "" || f.errors != nil {
		t.Fatalf("creating the lock: %+v", f)
	}
	f := assert(engine(t, "b", "a"), path)
	if len(f.errors) != 2 || !contains(f.errors, "flatql.Query.a: id 0 -> 1") || !contains(f.errors, "flatql.Query.b: id 1 -> 0") {
		t.Fatalf("%+v", f)
	}
}

func TestAssertCompatibleReal(t *testing.T) {
	// The real testing.T path: a lock created and then matched.
	path := filepath.Join(t.TempDir(), "schema.lock")
	flatqltest.AssertCompatible(t, engine(t, "user"), path)
	flatqltest.AssertCompatible(t, engine(t, "user"), path)
}
