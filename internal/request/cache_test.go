package request

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestCache(t *testing.T) {
	docBytes := func(name string) []byte { return buildDocument(doc(f(name, f("id")))) }

	t.Run("hit reuses the validated document", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		b := docBytes("user")
		first, e := p.document(b)
		if e != nil {
			t.Fatal(e)
		}
		second, e := p.document(b)
		if e != nil {
			t.Fatal(e)
		}
		if first != second {
			t.Fatal("second parse validated the document again")
		}
	})

	t.Run("least recently used evicted", func(t *testing.T) {
		c := defaultConfig()
		c.CacheSize = 2
		p := newParser(t, c)
		a, _ := p.document(docBytes("user"))
		b, _ := p.document(docBytes("users"))
		p.document(docBytes("user")) // a is now the most recent
		p.document(buildDocument(doc(f("count"))))
		if again, _ := p.document(docBytes("user")); again != a {
			t.Fatal("recently used document was evicted")
		}
		if again, _ := p.document(docBytes("users")); again == b {
			t.Fatal("least recently used document was kept")
		}
		if n := p.cache.order.Len(); n != 2 {
			t.Fatalf("cache holds %d documents, want 2", n)
		}
	})

	t.Run("invalid document not stored", func(t *testing.T) {
		p := newParser(t, defaultConfig())
		if _, e := p.document(docBytes("nope")); e == nil {
			t.Fatal("want an error")
		}
		if n := p.cache.order.Len(); n != 0 {
			t.Fatalf("cache holds %d documents, want 0", n)
		}
	})
}

func TestParseConcurrent(t *testing.T) {
	c := defaultConfig()
	c.CacheSize = 3 // smaller than the document set, so goroutines also evict
	p := newParser(t, c)
	names := []string{"user", "users", "count", "user", "users"}
	bodies := make([][]byte, len(names))
	want := make([]string, len(names))
	for i, name := range names {
		sel := f(name, f("id"), f("name"))
		want[i] = name + "{id name}"
		if name == "count" {
			sel, want[i] = f(name), name
		}
		bodies[i] = buildRequest(wireOperation{Document: buildDocument(doc(sel))})
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				k := (g + i) % len(bodies)
				results, err := p.Parse(bodies[k])
				if err != nil || results[0].Err != nil {
					errs <- fmt.Errorf("%v %v", err, results)
					return
				}
				if got := render(results[0].Operation); got != want[k] {
					errs <- fmt.Errorf("got %s, want %s", got, want[k])
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestSignature(t *testing.T) {
	key := []byte("secret")
	d := buildDocument(doc(f("count")))
	sign := func(k, b []byte) []byte {
		m := hmac.New(sha256.New, k)
		m.Write(b)
		return m.Sum(nil)
	}
	parse := func(p *Parser, sig []byte) *Error {
		results, err := p.Parse(buildRequest(wireOperation{Document: d, Signature: sig}))
		if err != nil {
			t.Fatal(err)
		}
		return results[0].Err
	}

	c := defaultConfig()
	c.HMACKey = key
	p := newParser(t, c)
	if e := parse(p, sign(key, d)); e != nil {
		t.Fatalf("valid signature: %v", e)
	}
	// The document is cached now: an unsigned or wrongly signed copy must still fail.
	for name, sig := range map[string][]byte{
		"absent":    nil,
		"wrong key": sign([]byte("other"), d),
		"truncated": sign(key, d)[:16],
	} {
		if e := parse(p, sig); e == nil || !strings.Contains(e.Detail, "signature") {
			t.Fatalf("%s: got %v, want a signature error", name, e)
		}
	}

	if e := parse(newParser(t, defaultConfig()), []byte("ignored")); e != nil {
		t.Fatalf("no key: %v", e)
	}
}
