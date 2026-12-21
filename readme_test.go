package flatql_test

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeExample keeps the README's quick start equal to examples/hello/main.go,
// which go vet builds, so the documented code always compiles.
func TestReadmeExample(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("examples/hello/main.go")
	if err != nil {
		t.Fatal(err)
	}
	const marker = "A whole API in one file:\n\n```go\n"
	_, block, ok := strings.Cut(string(readme), marker)
	if !ok {
		t.Fatalf("README has no %q block", strings.TrimSpace(marker))
	}
	block, _, ok = strings.Cut(block, "```")
	if !ok {
		t.Fatal("README quick start block is not closed")
	}
	if block != string(want) {
		t.Fatalf("README quick start differs from examples/hello/main.go:\n%s", block)
	}
}
