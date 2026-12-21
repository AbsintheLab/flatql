# flatQL — Benchmarks

Baseline for NFR-04, recorded on 2026-12-21 (spec 007). There is no target: these
numbers hold only for the machine below and serve as the point later changes are
measured against.

- Go: go1.27.5, linux/amd64
- CPU: 13th Gen Intel(R) Core(TM) i5-1335U
- Command: `go test -run='^$' -bench=. -benchmem -count=5 ./...`
- Values: median of the 5 runs

## Scenarios

- **user**: one root query selecting `id`, `name`, `email` of a user with 5 fields.
- **users**: a root query returning 100 users, selecting `id`, `name` and
  `posts { title }`, where `posts` is a batched resolver returning 3 posts per user.
- **user-cold**: the user request with a plan cache that misses every time (flatQL
  only).

The JSON side calls the same use cases and writes a hand-written DTO holding only the
selected fields, as a REST endpoint would. Both share the fixture of
`internal/testbody`. `TestBenchScenarios` checks that both sides return the same data.

## End to end: `ServeHTTP` (`BenchmarkServe`)

A whole request through `ServeHTTP` with `httptest`, the same overhead on both sides.

| Scenario | Side | ns/op | B/op | allocs/op |
|---|---|---:|---:|---:|
| user | flatQL | 11899 | 8685 | 61 |
| user | JSON | 7511 | 6733 | 27 |
| users | flatQL | 332239 | 219386 | 2194 |
| users | JSON | 97647 | 30929 | 124 |
| user-cold | flatQL | 17485 | 11009 | 101 |

| Scenario | flatQL / JSON ns | B | allocs |
|---|---:|---:|---:|
| user | 1.58 | 1.29 | 2.26 |
| users | 3.40 | 7.09 | 17.69 |

A plan cache miss (user-cold against user) costs 1.47× the time, 1.27× the bytes and
1.66× the allocations of a hit.

## Format only: `wire.Encode` vs `json.Marshal` (`BenchmarkEncode`)

The response alone, from values already in memory. The JSON side includes building
the DTO.

| Scenario | Side | ns/op | B/op | allocs/op |
|---|---|---:|---:|---:|
| user | flatQL | 1012 | 528 | 6 |
| user | JSON | 668 | 160 | 3 |
| users | flatQL | 175417 | 100036 | 1504 |
| users | JSON | 80797 | 22056 | 104 |

| Scenario | flatQL / JSON ns | B | allocs |
|---|---:|---:|---:|
| user | 1.51 | 3.30 | 2.00 |
| users | 2.17 | 4.54 | 14.46 |

## Reading

- In this baseline flatQL is slower than the JSON endpoint and allocates more, in both
  scenarios and at both levels.
- The gap grows with the list and its batched resolver: encoding 100 users with their
  posts allocates about 15 times per user, against about 1 for JSON. The encoder's
  per-table allocations are the first place to look (NFR-03).
- Execution adds to the encoder's cost on the users path (2194 allocations end to end
  against 1504 for encoding alone).

## Load: loopback servers (`TestLoad`, spec 008)

```
go test -tags load ./tests/loadtest -v
```

- Date: 2026-12-21. Go: go1.27.5 linux/amd64. CPU: 13th Gen Intel Core i5-1335U.
- 32 concurrent clients for 10 s per row, one `net/http` client with keep-alive, server
  and clients on the same machine over loopback.
- Scenarios **user** and **users** as above. Every request was checked: status 200 and
  a `Batch` whose response has data. No request failed.
- One run. The numbers hold only for this machine and what else ran on it; clients and
  server share the CPU, so they measure the whole loop, not the server alone.

| Server | Scenario | Requests | req/s | p50 | p95 | p99 |
|---|---|---:|---:|---:|---:|---:|
| net/http | user | 485365 | 48536 | 0.35 ms | 2.42 ms | 3.92 ms |
| net/http | users | 23246 | 2323 | 12.69 ms | 26.04 ms | 34.30 ms |
| fasthttp | user | 909710 | 90969 | 0.25 ms | 1.02 ms | 2.17 ms |
| fasthttp | users | 29426 | 2941 | 9.68 ms | 23.22 ms | 30.61 ms |

- fasthttp serves the small user query about 1.9 times faster than net/http. On users,
  where execution and encoding dominate, the gap shrinks to about 1.3 times.
- users answers about 20 to 30 times fewer requests than user: the cost the
  `BenchmarkServe` rows show per request also caps throughput under load.
