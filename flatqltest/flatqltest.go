// Package flatqltest helps test applications built on flatql.
package flatqltest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/AbsintheLab/flatql"
	"github.com/AbsintheLab/flatql/internal/fbs"
)

// AssertCompatible fails t when the engine's schema would break clients built
// against the lock file at lockPath: a field removed or renamed, a changed ID or a
// changed type. The lock is the engine's FBS text. A missing lock is created, and new
// fields rewrite it, so commit it with the code. Delete it to accept an intended break.
func AssertCompatible(t testing.TB, e *flatql.Engine, lockPath string) {
	t.Helper()
	current := e.FBS()
	old, err := os.ReadFile(lockPath)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
			t.Fatalf("flatqltest: %s: %v", lockPath, err)
		}
		writeLock(t, lockPath, current)
		t.Logf("flatqltest: created %s", lockPath)
		return
	}
	if err != nil {
		t.Fatalf("flatqltest: %s: %v", lockPath, err)
	}
	if string(old) == current {
		return
	}

	locked, err := fbs.Parse(string(old))
	if err != nil {
		t.Fatalf("flatqltest: %s: %v", lockPath, err)
	}
	now, err := fbs.Parse(current)
	if err != nil {
		t.Fatalf("flatqltest: the engine's schema: %v", err) // Write and Parse disagree: a flatQL bug
	}
	broken, added := fbs.Compare(locked, now)
	if len(broken) > 0 {
		for _, b := range broken {
			t.Errorf("flatqltest: %s: %s", lockPath, b)
		}
		t.Logf("flatqltest: delete %s to accept an intended break", lockPath)
		return
	}
	for _, a := range added {
		t.Logf("flatqltest: new field %s", a)
	}
	writeLock(t, lockPath, current)
}

func writeLock(t testing.TB, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("flatqltest: %s: %v", path, err)
	}
}
