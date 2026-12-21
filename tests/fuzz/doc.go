// Package fuzz holds the module's fuzz tests (D-16). They use exported APIs only, of
// internal packages included, so each target exercises the code the way a caller
// does. Unit tests stay beside the code they test.
//
// Run one target with:
//
//	go test ./tests/fuzz -run='^$' -fuzz='^FuzzParse$' -fuzztime=30s
package fuzz
