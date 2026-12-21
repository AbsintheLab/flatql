package fuzz

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var fuzzFunc = regexp.MustCompile(`(?m)^func Fuzz[A-Z_0-9]`)

// TestLayout keeps the test layout of D-16: fuzz targets live in tests/fuzz only.
func TestLayout(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root not found: %v", err)
	}
	here := filepath.Join(root, "tests", "fuzz")
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); path == here || name == ".git" || name == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if fuzzFunc.Match(src) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			t.Errorf("%s: fuzz target outside tests/fuzz (D-16)", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
