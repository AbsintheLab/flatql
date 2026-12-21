package request

import "testing"

// FuzzParse feeds arbitrary bodies to Parse. Seeds cover every request feature, so the
// fuzzer mutates real documents, variables and fragments, not only random bytes.
func FuzzParse(f *testing.F) {
	args := wireSelection{Name: "user", Arguments: "in", Selections: []wireSelection{
		{Name: "id", Include: "yes"},
		{Fragment: "U", Skip: "no"},
	}}
	full := wireDocument{
		Selections: []wireSelection{args, fid(2)},
		Fragments: []wireFragment{{Name: "U", Selections: []wireSelection{
			{Name: "friend", Selections: []wireSelection{{Name: "name"}}},
			{Name: "followers", Selections: []wireSelection{fid(0)}},
		}}},
	}
	vars := []wireVariable{{Name: "in", Input: userInput(5)}, {Name: "yes", Bool: true}, {Name: "no"}}
	mutation := wireDocument{Mutation: true, Selections: []wireSelection{{Name: "createUser", Selections: []wireSelection{{Name: "id"}}}}}

	f.Add(buildRequest(wireOperation{Document: buildDocument(full), Variables: vars}))
	f.Add(buildRequest(
		wireOperation{Document: buildDocument(mutation)},
		wireOperation{Document: buildDocument(doc(nested(5)))},
	))
	f.Add([]byte{})

	c := defaultConfig()
	c.CacheSize = 4
	p := newParser(f, c)
	f.Fuzz(func(t *testing.T, body []byte) {
		results, err := p.Parse(body)
		if err != nil && results != nil {
			t.Fatal("results returned with a request error")
		}
		for _, r := range results {
			if (r.Err == nil) == (r.Operation == nil) {
				t.Fatalf("result must hold exactly one of Operation and Err: %+v", r)
			}
		}
	})
}
