# Morph and TypeScript in one Next.js build

For real database queries, CPU, resident memory and tail latency under load, see the [PostgreSQL benchmark](load/README.md), [controlled comparison](load/v2.md) and [earlier load sweep](load/results.md). Run `pnpm bench:load` separately with Docker running.

## Local JSON, CPU and timer tests

![Throughput](rps.svg)
![95th percentile latency](p95.svg)

Run `pnpm install --frozen-lockfile` and `pnpm bench` from the repository root. Use a quiet machine with Go 1.27, Node 26, pnpm 12.18.0, Bash and curl. Allow about four minutes plus build time. Run `pnpm bench --io` to repeat only the simulated I/O tests in about two minutes. The script starts one production Next instance on a free loopback port and stops it on exit. It replaces the selected round data and regenerates the charts and tables. Update the root README figures and machine details to match the new results before publishing.

- JSON and CPU workloads · [rounds](results.json) · [medians](results.md)
- Simulated I/O · [rounds](io.json) · [medians](io.md) · [throughput](io-rps.svg) · [p95 latency](io-p95.svg)
- [Go handlers](../apps/bench/src/app/api/golang) and [TypeScript handlers](../apps/bench/src/app/api/typescript)
- [Load generator](main.go) and [chart generator](chart.mjs)

Run `node benchmarks/chart.mjs` to rebuild the table and SVGs from the recorded data. To check response parity without timing, run `pnpm --filter @morphtools/bench build` and then `./benchmarks/run.sh --check`. Run `pnpm --filter @morphtools/bench test` to verify all four nominal delays with virtual clocks in Go and Node. CI checks the timers and responses without timing HTTP throughput. Shared runners are unsuitable for performance thresholds.

## Workloads

Each request goes to `/api/golang/<route>` or `/api/typescript/<route>`. The Go handlers use generated Morph entrypoints. The TypeScript handlers use the Next.js Node runtime and `Response.json`. The routes in these tests are dynamic. Both implementations compute their responses on every request.

| Route | Request | Expected result |
| --- | --- | --- |
| ping | GET | A JSON message containing `pong` |
| sum | POST with a JSON array under `values`, integers 0 through 255 | Total of 32,640 |
| items | GET | 256 objects with an ID, generated name and price |
| primes | GET | 2,262 primes up to 20,000 by trial division |

The same client checks HTTP 200 and compares every response with the expected JSON bytes after trimming outer whitespace. It aborts on a mismatch, redirect, network error or timeout. The POST exercises valid input only. Morph performs its normal schema decoding. The TypeScript route checks the array and signed 32-bit integer range. Error handling for arbitrary input is outside this comparison.

## Simulated I/O

![Throughput with simulated I/O](io-rps.svg)
![95th percentile latency with simulated I/O](io-p95.svg)

The [Go](../apps/bench/src/app/api/golang/workflow/workflow.go) and [TypeScript](../apps/bench/src/app/api/typescript/workflow/route.ts) handlers accept the same four modes on `GET /api/{language}/workflow?mode=...`. Each operation returns a fixed integer after a timer expires. The client checks the complete ordered array, including results from parallel operations.

| Mode | Scenario | Timers | Nominal wait | Values |
| --- | --- | --- | ---: | --- |
| db | Read one record | One 5 ms timer | 5 ms | [1] |
| serial | Three dependent reads | Three successive 5 ms timers | 15 ms | [1, 2, 3] |
| parallel | Three independent reads | Three concurrent 5 ms timers | 5 ms | [1, 2, 3] |
| api | Call an external service | One 40 ms timer | 40 ms | [1] |

Go suspends the calling goroutine with `time.Sleep`. The parallel case starts three goroutines and waits for all three. TypeScript awaits timers from `node:timers/promises` and uses `Promise.all` for the parallel case. Both runtimes can serve other requests while waiting.

These delays are illustrative inputs. They exclude SQL execution, connection pool limits, queuing at a service, retries and network jitter. Timer resolution and runtime scheduling affect actual elapsed time. The measured latency includes the full wait. The 40 ms case yields about 36 samples per single-client round, so its p99 is sensitive to individual requests.

## Measurement

One Go client process shares the machine with one Next production instance. Each worker sends a request as soon as the previous one completes. The two levels use 1 and 16 workers. HTTP/1.1 connections stay open and compression is disabled. Client timing includes request creation, Next routing, handler execution, response transfer and validation. There is no TLS, database, external network, browser or generated TypeScript client in the timed path.

For each workload and worker count, the client runs four paired rounds. Go goes first in rounds 1 and 3. TypeScript goes first in rounds 2 and 4. Each measurement has a separate 300 ms warm-up followed by 1.5 seconds of load. In-flight requests finish before the timer stops. Throughput divides completed requests by actual elapsed time. Latencies use nearest-rank percentiles. The charts and table report the median of four round values for each metric. Each chart column starts at zero and uses its own maximum.

This compares two complete request paths under the default process and CPU scheduling of this build. The CPU test can use multiple Go cores while synchronous JavaScript runs on the Node event loop. Adding Node workers, changing CPU quotas or waiting on a database can change the result. Short runs are sensitive to background load. Small differences can fall within run-to-run variation. The test does not isolate language speed, measure cold starts or establish a production capacity limit.
