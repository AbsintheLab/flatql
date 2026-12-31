# flatQL — Benchmarks

Results for NFR-04, recorded on 2026-12-31. There is no target: these numbers hold only
for the machine below and serve as the point later changes are measured against.

- Go: go1.27.5, windows/amd64
- CPU: Intel(R) Core(TM) i5-14400F, a desktop in use
- `BenchmarkServe` and `BenchmarkRoundTrip`: `-cpu 1 -benchtime=50ms`, minimum of 12 runs
- `BenchmarkEncode`: `-benchtime=100ms`, median of 5 runs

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
| user | flatQL | 3053 | 6321 | 24 |
| user | JSON | 2875 | 6720 | 27 |
| users | flatQL | 39805 | 37192 | 40 |
| users | JSON | 47781 | 30802 | 124 |

Single runs move by more than the gap between the sides, so the sides were also timed
in alternating blocks inside one process: 90 rounds, about 35 ms or more per block.
Median ratio to the JSON time of the same round; below 1 is faster than JSON:

| Scenario | Registered as | 1 CPU | 4 CPUs | 16 CPUs |
|---|---|---:|---:|---:|
| user | `Perform` | 0.99 | 1.02 | 0.99 |
| user | `flatql.Func` | 0.92 | 0.95 | 0.91 |
| users | `Perform` | 0.89 | 0.96 | 0.99 |
| users | `flatql.Func` | 0.85 | 0.95 | 0.93 |

The quarter of the rounds on each side of these medians spreads by 5 to 20%: the machine
was in use. `BenchmarkServe` runs the `flatql.Func` form as `func/user` and `func/users`.

## Round trip over HTTP (`BenchmarkRoundTrip`)

One client on loopback with keep-alive, until it has read every selected field: JSON
through `json.Unmarshal`, flatQL from the buffer. Request bodies are built beforehand.

| Scenario | Side | ns/op | B/op | allocs/op |
|---|---|---:|---:|---:|
| user | flatQL | 35317 | 8079 | 96 |
| user | JSON | 34354 | 8401 | 93 |
| users | flatQL | 127445 | 80885 | 1023 |
| users | JSON | 203303 | 78821 | 908 |

## Format only: `wire.Encode` vs `json.Marshal` (`BenchmarkEncode`)

The response alone, from values already in memory. The JSON side includes building
the DTO.

| Scenario | Side | ns/op | B/op | allocs/op |
|---|---|---:|---:|---:|
| user | flatQL | 251 | 112 | 1 |
| user | JSON | 363 | 160 | 3 |
| users | flatQL | 31536 | 13585 | 1 |
| users | JSON | 45382 | 22102 | 104 |

## Reading

- In the handler, use cases registered through `Perform` tie with JSON on the small
  request, and `flatql.Func` is 5 to 9% faster than JSON. On the list flatQL is up to 15%
  faster.
- Over a round trip the list is about 37% faster with flatQL, because its client reads
  the buffer instead of parsing it. The small request ties: HTTP dominates it.
- Encoding alone takes flatQL about 0.7 times the time of JSON.
- `flatql.Func` gains by calling the use case directly; the other forms go through
  `reflect.Value.Call`.
- The first baseline (2026-12-21, another machine) had flatQL at 1.58 times JSON on user
  and 3.40 times on users, with 61 and 2194 allocations.

## Load: loopback servers (`TestLoad`, spec 008)

Recorded before the request path was optimized; not measured again.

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
