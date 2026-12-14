import results from "../../../benchmarks/load/results.json";

export type Measure = { rps: number; p99: number; cpu: number; memory: number };
export type Comparison = { go: Measure; ts: Measure };

function median(values: number[]) {
	return values.toSorted((a, b) => a - b)[Math.floor(values.length / 2)] ?? 0;
}

/** Median of the measured rounds, as in benchmarks/load/results.md. Zero clients means a fixed 1,000 requests per second. */
function measure(language: "golang" | "typescript", route: string, clients: number): Measure {
	const runs = results.runs.filter(
		(run) => run.round > 0 && run.language === language && run.route === route && run.clients === clients
	);
	const sample = (key: "RPS" | "P99ms") => median(runs.map((run) => run.samples[0]?.[key] ?? 0));
	return {
		rps: sample("RPS"),
		p99: sample("P99ms"),
		cpu: median(runs.map((run) => run.cpuMsPerRequest)),
		memory: median(runs.map((run) => run.medianRSSMiB)),
	};
}

export function compare(route: string, clients: number): Comparison {
	return { go: measure("golang", route, clients), ts: measure("typescript", route, clients) };
}
