package wire

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

type requestTable struct{ Operations []Operation }

// TestDecodeRequest compares DecodeRequest with the generic decoder on valid and
// corrupted bodies: same acceptance, same values.
func TestDecodeRequest(t *testing.T) {
	p, err := reflection.New().Analyze(reflect.TypeFor[requestTable]())
	if err != nil {
		t.Fatal(err)
	}
	op := testbody.Operation{
		Selections: []testbody.Selection{{Name: "user", Arguments: "in"}},
		Variables:  []testbody.Variable{{Name: "in", Input: testbody.UserInputTable(7)}, {Name: "yes", Bool: true}},
	}
	bodies := [][]byte{testbody.UsersRequest(), testbody.UserRequest(7, "id", "name"), testbody.Request(op, op), testbody.Request()}

	accepted, rejected := 0, 0
	check := func(b []byte) {
		t.Helper()
		var got []Operation
		gotErr := DecodeRequest(b, func(ops []Operation) {
			got = slices.Clone(ops)
			for i := range got {
				got[i].Variables = slices.Clone(got[i].Variables)
			}
		})
		v, wantErr := Decode(b, p)
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("%x: got error %v, generic decoder %v", b, gotErr, wantErr)
		}
		if gotErr != nil {
			rejected++
			return
		}
		accepted++
		want := v.Interface().(requestTable).Operations
		if len(got) != len(want) {
			t.Fatalf("%x: %d operations, want %d", b, len(got), len(want))
		}
		for i := range got {
			if !sameOperation(got[i], want[i]) {
				t.Fatalf("%x: got %+v, want %+v", b, got[i], want[i])
			}
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	for _, body := range bodies {
		check(body)
		for n := range body {
			check(body[:n])
		}
		for range 20_000 {
			b := append([]byte(nil), body...)
			for range 1 + r.IntN(3) {
				b[r.IntN(len(b))] = byte(r.IntN(256) >> r.IntN(8))
			}
			check(b)
		}
	}
	if accepted < 1000 || rejected < 1000 {
		t.Fatalf("weak corpus: %d accepted, %d rejected", accepted, rejected)
	}
}

// sameOperation treats nil and empty bytes as equal.
func sameOperation(a, b Operation) bool {
	if string(a.Document) != string(b.Document) || string(a.Signature) != string(b.Signature) || len(a.Variables) != len(b.Variables) {
		return false
	}
	for i, v := range a.Variables {
		w := b.Variables[i]
		if v.Name != w.Name || v.Bool != w.Bool || string(v.Input) != string(w.Input) {
			return false
		}
	}
	return true
}
