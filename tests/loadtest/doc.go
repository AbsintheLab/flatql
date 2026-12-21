// Package loadtest drives a real loopback server with concurrent clients and logs
// throughput and latency (D-16). The test is behind the build tag load, so
// go test ./... neither builds nor runs it:
//
//	go test -tags load ./tests/loadtest -v
//	go test -tags load ./tests/loadtest -v -duration=30s -clients=64
//
// It fails only on errors; the numbers are recorded, never asserted (NFR-04).
package loadtest
