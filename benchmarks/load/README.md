# PostgreSQL benchmark

[Results and intervals](v2.md) · [Raw measurements](v2.json) · [Morph Go](../../apps/bench/src/app/api/golang/database/route.go) · [Plain Go](../../apps/bench/src/app/api/plain/database/route.go) · [TypeScript](../../apps/bench/src/app/api/typescript/database/route.ts)

## Reproduce the controlled comparison

Run `pnpm bench:load` at the repository root with Docker running. Assign at least six logical CPUs to Docker. Allow about 18 minutes plus installation and build time. The launcher uses a Git archive of HEAD. Commit any changes you want to measure first. For the recorded source, use the revision linked in the [results](v2.md). Keep the machine idle during measurement.

- `pnpm bench:load --check` builds the app and verifies two IDs per handler for lookup and mixed queries without a load test. CI runs the same database checks with a PostgreSQL service.
- `node benchmarks/load/v2.mjs` regenerates the charts and tables from the saved data, including the Morph and TypeScript chart in the repository README (`compare-light.svg`, `compare-dark.svg`). The home page of the docs site also reads `v2.json`. Update the README headline and the tables in `apps/docs/content/docs/benchmarks.mdx` separately if measurements change.
- The [launcher](run.sh) uses the [pinned image inputs](Dockerfile), [process sampler](run.py), [seed data](seed.sql) and [HTTP client](main.go). It creates an isolated PostgreSQL cluster on loopback. A failed trial stops the run. The launcher attempts to save completed trials and failure details in a temporary file before removing the container.

## Protocol

The primary workload is the original 64-row query at 100 concurrent clients. We selected this operating point to retest the earlier headline. Each implementation uses a 16-connection pool and the same SQL against 100,000 products. Go uses pgx with statement caching. TypeScript uses named prepared statements with pg. The drivers still use different wire codecs. Both Go routes share [validation, query and transformation code](../../apps/bench/internal/benchdb/query.go). The plain Go handler uses net/http directly. The Morph handler uses `morph.Handler` with the same Next.js Go transport.

Each trial starts a fresh production Next.js server. Linux CPU affinity restricts Next.js and its workers together to the same two logical CPUs. Two other CPUs run the load generator. PostgreSQL uses the remaining CPUs. These sets are disjoint inside the VM. They do not reserve physical cores on the host. The server may use less than its allowance. The table reports actual CPU time per elapsed second as cores used.

Ten rounds each test all three handlers in a seeded random order. Clients establish reusable connections, warm up for five seconds and then issue requests for 30 seconds. The random order put Morph first in seven rounds and plain Go last in seven. This imbalance can affect small differences between the Go handlers. Each client waits for a response before sending the next request. The client cycles through 1,024 starting IDs, validates HTTP 200 and compares every response with expected JSON bytes after trimming outer whitespace. The clock includes the time to finish outstanding requests. All 30 timed trials completed. No timed trial was discarded.

Throughput comparisons use the geometric mean of the ten within-round ratios. The bar chart shows separate medians and all ten observations. Dividing the bar values can give a different ratio. The report includes observed ranges and approximate 95% intervals. The short fixed warm-up, one host and shared VM limit generalization. The published test used OrbStack on an Apple M5 Pro. The remaining platform details are in the raw data.

The sampler sums CPU time and RSS across Next.js and its workers. It checks worker identity and CPU affinity after warm-up and verifies the worker set at the end. RSS is sampled about every 100 ms and can count shared pages twice. CPU per request excludes PostgreSQL and the load generator. The p99 values compare equal concurrency. Request rates differ. No fixed-rate CPU savings or infrastructure cost reduction is inferred.

## Earlier load sweep

[Original tables](results.md) · [Original measurements](results.json) · [Original runner](https://github.com/morphtools/morph/tree/cfef036/benchmarks/load)

The following sections describe the earlier exploratory run. Its application CPU allocation was unrestricted. The mixed throughput ratio fell from 2.80× at 100 clients to 1.71× at 1,000. The three fixed-rate CPU samples varied too much to support a 10% savings claim. In the prime test at 1,000 clients, Go used more memory. The older data lacks an embedded source revision. The host also ran brief development commands during measurement.

## What the handlers do

The database has 100,000 products, a primary key on integer ID, a price and a name. The client cycles through 1,024 deterministic starting IDs. Both routes use the same parameterized SQL, a maximum of 16 connections and a local PostgreSQL server. The Go route uses pgxpool and the TypeScript route uses pg. The original pgx driver cached statements while pg issued unnamed queries. The Go route calls `morph.Handler` directly because the two modes return different JSON shapes. The prime route uses a generated Morph entrypoint.

| Workload | Request | Work per request |
| --- | --- | --- |
| Lookup | `GET /api/{language}/database?mode=lookup&id=1` | Read a product by primary key and encode its three fields. |
| Mixed | `GET /api/{language}/database?mode=mixed&id=1` | Validate input, read 64 ordered rows, verify IDs, prices and names, uppercase each name, multiply each price by three and encode the list. |
| Primes | `GET /api/{language}/primes` | Count primes up to 20,000 by trial division. No database calls. |

The client requires HTTP 200 and compares every response to independently generated JSON after trimming outer whitespace. A redirect, timeout, network error or mismatch aborts the run. The totals exclude warm-up and failed attempts. All timed calls use loopback HTTP/1.1 with connection reuse and compression disabled.

## How to read the measurements

One production Next instance serves one language and workload at a time. Each pair gets a fresh server for each round. The order of the languages reverses after each pair. The database stays up and its working set fits in memory. All workloads run three times, followed by a separate sustained test for each implementation.

1. **Equal traffic.** Schedule one request every millisecond for five seconds, independently of previous completions. All 5,000 responses must pass. Latency starts at the planned send time and includes any delay in the load generator. Compare CPU and memory here.
2. **Capacity.** Run 100, 500 and 1,000 concurrent workers in increasing order. Each worker sends the next request when the last one completes. Establish connections in batches of 24 and warm the route for one second before each measurement. Each two-second window drains outstanding requests before stopping the clock. The denominator includes drain time. Use these measurements to compare capacity and tail latency at a given concurrency. They do not model a queue with a fixed arrival rate.
3. **Stability.** Run the mixed workload at 1,000 clients in six successive five-second windows on a fresh instance. Each window drains and sorts its latencies before the next starts. Compare p99 across windows to see short-term variation. This is a short stress test and cannot establish long-term reliability.

Latency includes Next routing, the internal hop for Go routes, SQL when applicable, decoding, transformation, serialization, response transfer and validation. Percentiles use nearest rank. Tables show the median of three per-round values for each metric. The sustained chart shows each individual window. Each chart column has a separate zero-based scale.

CPU is the difference in user plus system CPU time divided by completed requests. The sampler measures Next and its child processes, including the Go worker. It samples summed resident memory (RSS) about every 100 ms. Peak means the highest observed sample within a round. RSS can double count shared pages. CPU and memory exclude PostgreSQL and the load generator, which share the same machine and compete for resources. These measurements do not establish hosting costs.

## Scope and known limits

The earlier Linux ARM64 run used OrbStack on an Apple M5 Pro with 18 logical CPUs and about 8 GB available to the VM. Next.js Go routes are experimental. Results depend on worker count, CPU limits, pooling, driver behavior and operating system. Synchronous JavaScript executes on the Node event loop. Go can run multiple handlers on different cores. Multiple Node instances could change this comparison.

The [lightweight benchmarks](../README.md) cover JSON and simulated waits on macOS. Their numbers come from a different environment and load generator configuration.
