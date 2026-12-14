import Link from "next/link";
import { compare } from "@/lib/benchmarks";
import { BenchmarkChart } from "./benchmark-chart";

const workloads = [
	{
		route: "mixed",
		name: "64 rows, transformed",
		job: "Read 64 rows from PostgreSQL, check them, transform them and return JSON.",
	},
	{ route: "lookup", name: "One row", job: "Read one row from PostgreSQL and return it as JSON." },
	{ route: "primes", name: "CPU only", job: "Count prime numbers. No database." },
];
const clients = [100, 500, 1000];

export function Benchmarks() {
	const data = workloads.map((workload) => ({
		...workload,
		results: clients.map((count) => ({ clients: count, ...compare(workload.route, count) })),
	}));
	const headline = compare("mixed", 100);
	const paced = compare("mixed", 0);
	const less = (key: "cpu" | "memory") => `${Math.round((1 - paced.go[key] / paced.ts[key]) * 100)}%`;

	return (
		<section id="benchmarks" className="landing-container landing-section">
			<div className="grid items-end gap-x-[4.5rem] gap-y-5 lg:grid-cols-2">
				<h2 className="display text-4xl sm:text-[3.25rem]">
					{(headline.go.rps / headline.ts.rps).toFixed(1)} times the requests, from the same Next.js app.
				</h2>
				<p className="lede mt-0!">
					Two routes do the same job behind the same Next.js server. One is Go with Morph, the other is a TypeScript
					route handler.
				</p>
			</div>
			<BenchmarkChart workloads={data} />
			<div className="mt-9 grid gap-x-[4.5rem] gap-y-4 text-[0.9375rem] text-muted-foreground lg:grid-cols-2">
				<p>
					At an equal 1,000 requests per second, the Go route used {less("cpu")} less CPU per request and{" "}
					{less("memory")} less memory. If a route only waits for a slow service, expect both to take the same time.
				</p>
				<p>
					One Next.js instance in a Linux container on an Apple M5 Pro.{" "}
					<Link href="/docs/benchmarks" className="landing-link">
						Read the method and all results
					</Link>
					, or run <code>pnpm bench:load</code> yourself.
				</p>
			</div>
		</section>
	);
}
