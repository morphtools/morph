# PostgreSQL and sustained load

[Charts and tables](results.md) · [Round data](results.json) · [Go route](../../apps/bench/src/app/api/golang/database/route.go) · [TypeScript route](../../apps/bench/src/app/api/typescript/database/route.ts)

## Reproduce

From the repository root, with Docker running, use `pnpm bench:load`. Allow about seven minutes plus the first image build. The runner needs a local Docker engine with Linux containers, Bash, Git, tar, Node 26 and pnpm 12.18.0. It installs the locked workspace dependencies inside the container. The test creates a private PostgreSQL cluster on loopback with a random password and deletes it on exit. It uses no existing database and publishes no ports.

- `pnpm bench:load --check` runs each handler at 1,000 clients once and leaves recorded data unchanged.
- `node benchmarks/load/report.mjs` regenerates the charts and tables from the saved JSON. Check the headline in the root README before publishing new results.
- [Dockerfile](Dockerfile), [launcher](run.sh), [process sampler](run.py) and [HTTP load generator](main.go).

## What the handlers do

The database has 100,000 products, a primary key on integer ID, a price and a name. The client cycles through 1,024 deterministic starting IDs. Both routes use the same parameterized SQL, a maximum of 16 connections and a local PostgreSQL server. The Go route uses pgxpool and the TypeScript route uses pg. Each driver retains its own protocol and statement caching defaults. The Go route calls `morph.Handler` directly because the two modes return different JSON shapes. The prime route uses a generated Morph entrypoint.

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

The recorded Linux ARM64 run used OrbStack on an Apple M5 Pro with 18 logical CPUs and about 8 GB available to the VM. Next.js Go routes are experimental. Results depend on worker count, CPU limits, pooling, driver behavior and operating system. Synchronous JavaScript executes on the Node event loop. Go can run multiple handlers on different cores. Multiple Node instances could change this comparison.

The [lightweight benchmarks](../README.md) cover JSON and simulated waits on macOS. Their numbers come from a different environment and load generator configuration.
