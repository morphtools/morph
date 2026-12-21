import data from "../../../benchmarks/load/v2.json";

export type Comparison = { go: number; ts: number };

const runs = (language: "golang" | "typescript") => data.runs.filter((run) => run.language === language);
const go = runs("golang");
const ts = runs("typescript");

function median(values: number[]) {
	const sorted = values.toSorted((a, b) => a - b);
	return ((sorted[Math.floor((sorted.length - 1) / 2)] ?? 0) + (sorted[Math.floor(sorted.length / 2)] ?? 0)) / 2;
}

/** Medians of the measured rounds, as in benchmarks/load/v2.md. */
export function compare(key: "RPS" | "P99ms" | "cpuMsPerRequest"): Comparison {
	return { go: median(go.map((run) => run[key])), ts: median(ts.map((run) => run[key])) };
}

/** Geometric mean of the Go / TypeScript throughput ratio in each round, the same number as in the repository README. */
export function throughputRatio() {
	const logs = go.map((run) => {
		const pair = ts.find(({ round }) => round === run.round);
		if (!pair) throw new Error(`Round ${run.round} has no TypeScript run`);
		return Math.log(run.RPS / pair.RPS);
	});
	return Math.exp(logs.reduce((sum, log) => sum + log, 0) / logs.length);
}
