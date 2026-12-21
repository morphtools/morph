import Link from "next/link";
import { throughputRatio } from "@/lib/benchmarks";
import { BenchmarkChart } from "./benchmark-chart";

export function Benchmarks() {
	return (
		<section id="benchmarks" className="landing-container landing-section">
			<div className="grid items-end gap-x-[4.5rem] gap-y-5 lg:grid-cols-2">
				<h2 className="display text-4xl sm:text-[3.25rem]">
					{throughputRatio().toFixed(2)} times the requests, from the same Next.js app
				</h2>
				<p className="lede mt-0!">
					Two routes do the same job behind the same Next.js server. One is Go with Morph, the other is a TypeScript
					route handler.
				</p>
			</div>
			<BenchmarkChart />
			<div className="mt-9 grid gap-x-[4.5rem] gap-y-4 text-[0.9375rem] text-muted-foreground lg:grid-cols-2">
				<p>
					This is the test under full load. At 1,000 requests per second, both routes answer in almost the same time. If
					a route only waits for a slow service, expect both to take the same time.
				</p>
				<p>
					One Next.js instance in a Linux container on an Apple M5 Pro, with the database on the same machine.{" "}
					<Link href="/docs/benchmarks" className="landing-link">
						Read the method and all results
					</Link>
					, or run <code>pnpm bench:load</code> yourself.
				</p>
			</div>
		</section>
	);
}
