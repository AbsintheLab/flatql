package wire

import (
	"reflect"
	"testing"

	"github.com/AbsintheLab/flatql/internal/reflection"
)

// FuzzDecode feeds arbitrary bytes to the decoder: it may return errors, never panic.
func FuzzDecode(f *testing.F) {
	f.Add(inputBuffer())
	f.Add(chain(3))
	f.Add(shared(4))
	f.Add([]byte{})
	f.Add([]byte{4, 0, 0, 0, 0xfc, 0xff, 0xff, 0xff})

	s := reflection.New()
	plans := make([]*reflection.Plan, 0, 3)
	for _, v := range []any{Input{}, Node{}, Holder{}} {
		p, err := s.Analyze(reflect.TypeOf(v))
		if err != nil {
			f.Fatal(err)
		}
		plans = append(plans, p)
	}

	f.Fuzz(func(t *testing.T, buf []byte) {
		for _, p := range plans {
			// Errors are the expected outcome for bad input; a success must hold the plan's type.
			v, err := Decode(buf, p)
			if err == nil && v.Type() != p.Go {
				t.Fatalf("decoded %s, want %s", v.Type(), p.Go)
			}
		}
	})
}
