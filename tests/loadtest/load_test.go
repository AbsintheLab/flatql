//go:build load

package loadtest

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/AbsintheLab/flatql"
	"github.com/AbsintheLab/flatql/internal/testbody"
)

var (
	duration = flag.Duration("duration", 10*time.Second, "time per run")
	clients  = flag.Int("clients", 32, "concurrent clients")
)

const contentFlatQL = "application/vnd.flatql+flatbuffers"

func TestLoad(t *testing.T) {
	e := flatql.New(flatql.Config{})
	if err := testbody.Register(e); err != nil {
		t.Fatal(err)
	}

	std := httptest.NewServer(e)
	defer std.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fast := &fasthttp.Server{Handler: e.FastHTTP}
	served := make(chan error, 1)
	go func() { served <- fast.Serve(ln) }()
	defer func() {
		if err := errors.Join(fast.Shutdown(), <-served); err != nil {
			t.Errorf("fasthttp server: %v", err)
		}
	}()

	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *clients}}
	defer client.CloseIdleConnections()

	servers := []struct{ name, url string }{
		{"nethttp", std.URL},
		{"fasthttp", "http://" + ln.Addr().String()},
	}
	scenarios := []struct {
		name string
		body []byte
	}{
		{"user", testbody.UserRequest(7, "id", "name", "email")},
		{"users", testbody.UsersRequest()},
	}
	t.Logf("%d clients, %v per run", *clients, *duration)
	for _, srv := range servers {
		for _, sc := range scenarios {
			t.Run(srv.name+"/"+sc.name, func(t *testing.T) {
				r := run(client, srv.url, sc.body)
				t.Logf("%d requests, %.0f req/s, p50 %v, p95 %v, p99 %v, %d errors",
					len(r.latencies), float64(len(r.latencies))/r.elapsed.Seconds(),
					r.percentile(0.50), r.percentile(0.95), r.percentile(0.99), r.errors)
				if r.errors > 0 {
					t.Fatalf("%d failed requests, first: %v", r.errors, r.first)
				}
			})
		}
	}
}

type result struct {
	latencies []time.Duration
	errors    int
	first     error
	elapsed   time.Duration
}

// percentile reads a sorted result; q is in [0, 1].
func (r *result) percentile(q float64) time.Duration {
	if len(r.latencies) == 0 {
		return 0
	}
	return r.latencies[int(q*float64(len(r.latencies)-1))]
}

// run posts body from every client until the deadline. Each client records into its
// own result, so the hot loop takes no lock.
func run(c *http.Client, url string, body []byte) result {
	per := make([]result, *clients)
	start := time.Now()
	deadline := start.Add(*duration)
	var wg sync.WaitGroup
	for i := range per {
		wg.Go(func() {
			r := &per[i]
			for time.Now().Before(deadline) {
				t0 := time.Now()
				err := post(c, url, body)
				r.latencies = append(r.latencies, time.Since(t0))
				if err != nil {
					r.errors++
					if r.first == nil {
						r.first = err
					}
				}
			}
		})
	}
	wg.Wait()

	total := result{elapsed: time.Since(start)}
	for _, r := range per {
		total.latencies = append(total.latencies, r.latencies...)
		total.errors += r.errors
		if total.first == nil {
			total.first = r.first
		}
	}
	slices.Sort(total.latencies)
	return total
}

// post sends one request and checks the answer: status 200 and a Batch whose response
// has data (AC-10).
func post(c *http.Client, url string, body []byte) error {
	resp, err := c.Post(url, contentFlatQL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	out, err := io.ReadAll(resp.Body)
	if cerr := resp.Body.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	_, err = testbody.Data(out)
	return err
}
