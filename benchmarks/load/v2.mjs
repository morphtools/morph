import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";

const file = (name) => new URL(name, import.meta.url);
const data = JSON.parse(readFileSync(file("v2.json"), "utf8"));
const names = { golang: "Morph Go", plain: "Plain Go", typescript: "TypeScript" };
const languages = Object.keys(names);
assert.equal(data.runs.length, 30);
assert.equal(data.order.length, 10);
assert.equal(data.cpus.app.length, 2);
assert.equal(data.clients, 100);
assert.equal(data.dirty, false);
assert.ok(!data.failure);
const series = {};
for (const lang of languages) {
	const runs = data.runs.filter((r) => r.language === lang);
	assert.deepEqual(
		runs.map((r) => r.round),
		Array.from({ length: 10 }, (_, i) => i + 1)
	);
	for (const r of runs) {
		assert.ok(r.Seconds >= 30 && r.Requests > 0);
		assert.ok(Math.abs(r.RPS - r.Requests / r.Seconds) < 1e-6);
		assert.ok(r.P99ms >= r.P95ms && r.P95ms >= r.P50ms);
	}
	series[lang] = runs;
}
assert.deepEqual(
	data.runs.map((r) => r.language),
	data.order.flat()
);
const mean = (values) => values.reduce((a, b) => a + b, 0) / values.length;
const median = (values) => {
	const sorted = values.toSorted((a, b) => a - b);
	return (sorted[4] + sorted[5]) / 2;
};
const integer = (n) => Math.round(n).toLocaleString("en-US");
const fixed = (n) => n.toFixed(2);
const metrics = [
	["RPS", "Requests/s", integer],
	["P99ms", "p99 ms", fixed],
	["cpuMsPerRequest", "CPU ms/req", (n) => n.toFixed(3)],
	["medianRSSMiB", "RSS MiB", fixed],
	["cores", "Cores used", fixed],
];
const lines = [
	"# Prepared PostgreSQL query on two CPUs",
	"",
	`${data.date.slice(0, 10)} · ${data.cpu} · ${data.system} ${data.arch} · Next.js ${data.next} · Node ${data.node} · ${data.go} · ${data.postgres}`,
	"",
	`${integer(data.runs.reduce((n, r) => n + r.Requests, 0))} checked requests across ten randomized rounds. [Method](README.md) · [Raw data](v2.json) · [Source](https://github.com/morphtools/morph/tree/${data.revision})`,
	"",
	"![All ten throughput measurements and medians](v2.svg)",
	"",
	"## Median and observed range",
	"",
	"| Handler | " + metrics.map((m) => m[1]).join(" | ") + " |",
	"|---|---:|---:|---:|---:|---:|",
];
for (const lang of languages) {
	const entries = metrics.map(([key, , fmt]) => {
		const values = series[lang].map((r) => r[key]);
		return `${fmt(median(values))} (${fmt(Math.min(...values))} to ${fmt(Math.max(...values))})`;
	});
	lines.push("| " + [names[lang], ...entries].join(" | ") + " |");
}
lines.push(
	"",
	"## Paired throughput ratios",
	"",
	"Ratio of requests per second within each round. Intervals use a two-sided 95% Student t interval on log ratios with nine degrees of freedom. These estimates assume independent rounds and roughly normal log ratios. They describe this machine and workload.",
	""
);
// Geometric mean of the paired Morph Go / baseline ratios, with a 95% Student t interval.
const pairedRatio = (baseline) => {
	const logs = series.golang.map((r, i) => Math.log(r.RPS / series[baseline][i].RPS));
	const center = mean(logs);
	const half = 2.262157 * Math.sqrt(logs.reduce((sum, x) => sum + (x - center) ** 2, 0) / 90);
	return { ratio: Math.exp(center), low: Math.exp(center - half), high: Math.exp(center + half) };
};
for (const baseline of ["typescript", "plain"]) {
	const { ratio, low, high } = pairedRatio(baseline);
	lines.push(
		`- Morph Go / ${names[baseline]} · ${fixed(ratio)}× geometric mean · ${fixed(low)}× to ${fixed(high)}× interval`
	);
}
lines.push(
	"",
	"## Each round in execution order",
	"",
	"| Round | Handler | Req/s | p50 ms | p95 ms | p99 ms | CPU ms/req | RSS MiB | Cores |",
	"|---:|---|---:|---:|---:|---:|---:|---:|---:|"
);
for (const r of data.runs)
	lines.push(
		`| ${r.round} | ${names[r.language]} | ${integer(r.RPS)} | ${fixed(r.P50ms)} | ${fixed(r.P95ms)} | ${fixed(r.P99ms)} | ${r.cpuMsPerRequest.toFixed(3)} | ${fixed(r.medianRSSMiB)} | ${fixed(r.cores)} |`
	);
writeFileSync(file("v2.md"), lines.join("\n") + "\n");

const svg = [
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 900 288" role="img" aria-labelledby="title desc">
<title id="title">PostgreSQL throughput at 100 concurrent clients</title>
<desc id="desc">Median requests per second. ${languages.map((l) => names[l] + " " + integer(median(series[l].map((r) => r.RPS)))).join(", ")}. Each dot is one round.</desc>
<rect width="900" height="288" rx="16" fill="#101620"/>
<g fill="#f3f6fc" font-family="system-ui,sans-serif">
<text x="28" y="40" font-weight="650" font-size="24">PostgreSQL · 64 rows per request</text>
<text x="28" y="70" font-size="17" fill="#b9c4d5">100 clients · 2 application CPUs · 10 rounds of 30 seconds · Linux</text>
<text x="870" y="40" text-anchor="end" font-size="17">Median req/s</text>`,
];
const scale = 570 / Math.max(...data.runs.map((r) => r.RPS));
languages.forEach((lang, i) => {
	const values = series[lang].map((r) => r.RPS);
	const y = 114 + 52 * i;
	const color = ["#69e7c2", "#ded3ff", "#a4baff"][i];
	svg.push(`<text x="28" y="${y + 6}" font-size="18">${names[lang]}</text>
 <rect x="162" y="${y - 8}" width="${(scale * median(values)).toFixed(2)}" height="16" rx="3" fill="${color}" opacity=".68"/>
 <text x="870" y="${y + 7}" font-size="21" font-family="monospace" text-anchor="end" fill="${color}">${integer(median(values))}</text>`);
	values.forEach((v, j) =>
		svg.push(
			`<circle cx="${(162 + scale * v).toFixed(2)}" cy="${y + ((j % 5) - 2) * 4}" r="4" fill="${color}" stroke="#101620"/>`
		)
	);
});
svg.push(
	'<text x="28" y="267" font-size="16" fill="#b9c4d5">Bars show medians. Each dot represents one measurement.</text></g></svg>'
);
writeFileSync(file("v2.svg"), svg.join("\n") + "\n");

// Themed Morph Go versus TypeScript chart for the repository README. v2.svg keeps all three handlers.
const themes = {
	light: { bg: "#ffffff", border: "#e5e5e5", ink: "#0a0a0a", muted: "#525252", go: "#0097bd", ts: "#3a5fcd" },
	dark: { bg: "#0a0a0a", border: "#262626", ink: "#fafafa", muted: "#a3a3a3", go: "#16a9cc", ts: "#4a63e6" },
};
const compared = [
	["golang", "Morph Go route", "go"],
	["typescript", "TypeScript route", "ts"],
];
const { ratio } = pairedRatio("typescript");
const compareScale = 540 / Math.max(...compared.flatMap(([lang]) => series[lang].map((r) => r.RPS)));
for (const [theme, c] of Object.entries(themes)) {
	const out = [
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 900 300" role="img" aria-labelledby="title desc">
<title id="title">Morph Go route versus TypeScript route at 100 concurrent clients</title>
<desc id="desc">Median requests per second. ${compared.map(([l, label]) => `${label} ${integer(median(series[l].map((r) => r.RPS)))}`).join(", ")}. Morph served ${fixed(ratio)} times as many requests per second. Each dot is one round.</desc>
<rect x=".5" y=".5" width="899" height="299" rx="16" fill="${c.bg}" stroke="${c.border}"/>
<g fill="${c.ink}" font-family="system-ui,-apple-system,'Segoe UI',sans-serif">
<text x="32" y="50" font-weight="650" font-size="22">Requests per second, higher is better</text>
<text x="32" y="78" font-size="15" fill="${c.muted}">PostgreSQL · 64 rows per request · 100 clients · 2 CPUs · 10 rounds</text>
<text x="868" y="62" text-anchor="end" font-weight="700" font-size="44" fill="${c.go}">${fixed(ratio)}×</text>
<text x="868" y="86" text-anchor="end" font-size="14" fill="${c.muted}">Morph throughput vs TypeScript</text>`,
	];
	compared.forEach(([lang, label, key], i) => {
		const values = series[lang].map((r) => r.RPS);
		const y = 148 + 62 * i;
		out.push(`<text x="32" y="${y + 6}" font-size="17">${label}</text>
 <rect x="200" y="${y - 11}" width="${(compareScale * median(values)).toFixed(2)}" height="22" rx="4" fill="${c[key]}" opacity=".85"/>
 <text x="868" y="${y + 8}" font-size="22" font-weight="600" font-family="ui-monospace,SFMono-Regular,Menlo,monospace" text-anchor="end" fill="${c[key]}">${integer(median(values))}</text>`);
		values.forEach((v, j) =>
			out.push(
				`<circle cx="${(200 + compareScale * v).toFixed(2)}" cy="${y + ((j % 5) - 2) * 4.5}" r="3.5" fill="${c.ink}" fill-opacity=".9" stroke="${c[key]}" stroke-width="1.5"/>`
			)
		);
	});
	out.push(
		`<text x="32" y="272" font-size="14" fill="${c.muted}">Bars show medians. Each dot is one 30 second round. Same Next.js app, same Linux machine.</text></g></svg>`
	);
	writeFileSync(file(`compare-${theme}.svg`), out.join("\n") + "\n");
}
