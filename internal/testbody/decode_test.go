package testbody_test

import (
	"testing"

	"github.com/AbsintheLab/flatql/internal/testbody"
)

func TestDecoderInputs(t *testing.T) {
	// Chain(3): v counts down from the root, and the innermost table has no next.
	node := testbody.Root(testbody.Chain(3))
	for want := int32(2); want >= 0; want-- {
		if node == nil {
			t.Fatalf("chain ends before v = %d", want)
		}
		if v := node.GetInt32Slot(testbody.Slot(0), 0); v != want {
			t.Fatalf("v = %d, want %d", v, want)
		}
		node = testbody.Child(node, 1)
	}
	if node != nil {
		t.Fatal("chain longer than 3")
	}

	holder := testbody.Root(testbody.Repeat(4))
	if n := testbody.Len(holder, 0); n != 4 {
		t.Fatalf("Repeat(4) holds %d items", n)
	}
	for i := range 4 {
		if id := testbody.Table(holder, 0, i).GetInt64Slot(testbody.Slot(0), 0); id != 1 {
			t.Fatalf("item %d: id %d", i, id)
		}
	}
}
