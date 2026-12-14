import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";

const file = (name) => new URL(name, import.meta.url);
const data = JSON.parse(readFileSync(file("results.json"), "utf8"));
const names = { lookup: "PostgreSQL lookup", mixed: "64 rows + transformation", primes: "Prime count" };
const languages = { golang: "Morph Go", typescript: "TypeScript" };
const colors = ["#69e7c2", "#a4baff"];
const number = (n) => Math.round(n).toLocaleString("en-US");
const totals = data.runs.flatMap((r) => r.samples).reduce((sum, s) => sum + s.Requests, 0);
assert.equal(data.runs.length, 74);
const system = data.system + " " + (data.arch === "aarch64" ? "ARM64" : data.arch);
const rows = [];
for (const [route, title] of Object.entries(names)) {
	for (const clients of [0, 100, 500, 1000]) {
		const pair = Object.keys(languages).map((language) => {
			const runs = data.runs.filter(
				(r) => r.route === route && r.language === language && r.clients === clients && r.round > 0
			);
			assert.deepEqual(
				runs.map((r) => r.round),
				[1, 2, 3]
			);
			for (const r of runs) {
				assert.equal(r.samples.length, 1);
				assert.equal(r.rate, clients ? 0 : 1000);
				if (!clients) assert.equal(r.samples[0].Requests, 5000);
				assert.equal(r.processes, language === "golang" ? 2 : 1);
			}
			function median(key) {
				const values = runs.map((r) => r[key] ?? r.samples[0][key]).sort((a, b) => a - b);
				assert.ok(values.every((x) => Number.isFinite(x) && x > 0));
				return values[1];
			}
			return {
				name: languages[language],
				rps: median("RPS"),
				p50: median("P50ms"),
				p95: median("P95ms"),
				p99: median("P99ms"),
				cpu: median("cpuMsPerRequest"),
				rss: median("medianRSSMiB"),
				peak: median("peakRSSMiB"),
			};
		});
		rows.push({ title, route, clients, pair });
	}
}
const stability = Object.keys(languages).map((language) => {
	const run = data.runs.find(
		(r) => r.round === 0 && r.route === "mixed" && r.clients === 1000 && r.language === language
	);
	assert.equal(run.samples.length, 6);
	return run.samples;
});
const lines = [
	"# Production load results",
	"",
	`${data.date.slice(0, 10)} · ${data.cpu} · ${data.system} ${data.arch} · ${data.cores} logical CPUs · Node ${data.node} · Next.js ${data.next} · ${data.go} · ${data.postgres}`,
	"",
	`${number(totals)} measured requests. [Method and limitations](README.md) · [Round data](results.json)`,
	"",
];
for (const fixed of [true, false]) {
	lines.push(
		fixed ? "## Fixed rate of 1,000 requests per second" : "## Concurrent clients",
		"",
		fixed ? "![Application CPU and memory](resources.svg)" : "![Throughput and p99 by client count](capacity.svg)",
		"",
		"| Workload | Clients | Handler | Req/s | p50 ms | p95 ms | p99 ms | CPU ms/req | RSS MiB | Peak MiB |",
		"|---|---:|---|---:|---:|---:|---:|---:|---:|---:|"
	);
	for (const r of rows.filter((r) => (r.clients === 0) === fixed)) {
		for (const v of r.pair)
			lines.push(
				`| ${r.title} | ${r.clients || "Paced"} | ${v.name} | ${number(v.rps)} | ${v.p50.toFixed(2)} | ${v.p95.toFixed(2)} | ${v.p99.toFixed(2)} | ${v.cpu.toFixed(3)} | ${v.rss.toFixed(1)} | ${v.peak.toFixed(1)} |`
			);
	}
	lines.push("");
}
lines.push(
	"## Sustained mixed workload at 1,000 clients",
	"",
	"![Mixed workload p99 by window](stability.svg)",
	"",
	"| Window | Go req/s | TypeScript req/s | Go p99 ms | TypeScript p99 ms |",
	"|---|---:|---:|---:|---:|"
);
for (let i = 0; i < 6; i++) {
	const [go, ts] = stability.map((s) => s[i]);
	lines.push(
		`| ${i * 5} to ${(i + 1) * 5} s | ${number(go.RPS)} | ${number(ts.RPS)} | ${go.P99ms.toFixed(2)} | ${ts.P99ms.toFixed(2)} |`
	);
}
writeFileSync(file("results.md"), lines.join("\n") + "\n");

const decimal = (n) => n.toFixed(1);
const capacity = ["rps", "Requests / second ↑", number];
const tail = ["p99", "p99 latency · ms ↓", decimal];
const cpu = ["cpu", "CPU · ms / request ↓", (n) => n.toFixed(3)];
const rss = ["rss", "Resident memory · MiB ↓", decimal];

function bars(path, title, subtitle, entries, metrics) {
	const height = 150 + entries.length * 64;
	const svg = [
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 920 ${height}" role="img" aria-labelledby="title desc">
<title id="title">${title}</title>
<desc id="desc">${subtitle}. Morph Go then TypeScript. ${entries.map((r) => r.title + ": " + metrics.map(([key, label, fmt]) => label + " " + r.pair.map((v) => fmt(v[key])).join(" vs ")).join(", ")).join(". ")}</desc>
<rect width="920" height="${height}" rx="16" fill="#101620"/>
<g font-family="system-ui,sans-serif" fill="#f3f6fc">
<text x="24" y="39" font-size="24" font-weight="650">${title}</text>
<text x="24" y="68" font-size="16" fill="#b9c4d5">${subtitle}</text>`,
	];
	for (const [i, name] of Object.values(languages).entries()) {
		const x = 641 + i * 137;
		svg.push(
			`<circle cx="${x}" cy="32" r="6" fill="${colors[i]}"/><text x="${x + 14}" y="38" font-size="16">${name}</text>`
		);
	}
	const width = 645 / metrics.length;
	for (const [col, [key, label, format]] of metrics.entries()) {
		const x = 245 + col * width;
		const max = Math.max(...entries.flatMap((r) => r.pair.map((v) => v[key])));
		svg.push(`<text x="${x}" y="110" font-size="16" font-weight="600">${label}</text>`);
		for (const [i, r] of entries.entries()) {
			const y = 130 + i * 64;
			if (col === 0) svg.push(`<text x="24" y="${y + 24}" font-size="16">${r.title}</text>`);
			for (const [j, v] of r.pair.entries()) {
				const top = y + 21 * j;
				svg.push(
					`<rect x="${x}" y="${top}" width="${(((width - 95) * v[key]) / max).toFixed(2)}" height="13" rx="3" fill="${colors[j]}"/><text x="${x + width - 10}" y="${top + 12}" font-family="monospace" font-size="16" text-anchor="end" fill="${colors[j]}">${format(v[key])}</text>`
				);
			}
		}
	}
	svg.push("</g></svg>");
	writeFileSync(file(path + ".svg"), svg.join("\n") + "\n");
}

bars(
	"resources",
	"Application resources",
	"1,000 requests/s · Next.js and its workers · Median of 3 runs",
	rows.filter((r) => !r.clients),
	[cpu, rss]
);
const shortNames = { lookup: "Lookup", mixed: "64 rows", primes: "Primes" };
bars(
	"capacity",
	"Throughput and tail latency",
	`Concurrent clients · Median of 3 runs · ${system}`,
	rows
		.filter((r) => r.clients)
		.map((r) => ({ ...r, title: shortNames[r.route] + " · " + number(r.clients) + " clients" })),
	[capacity, tail]
);
bars(
	"stability",
	"Sustained PostgreSQL workload",
	"64 rows per query · 1,000 clients · Six consecutive windows",
	stability[0].map((_, i) => ({
		title: `${i * 5} to ${(i + 1) * 5} seconds`,
		pair: stability.map((s) => ({ rps: s[i].RPS, p99: s[i].P99ms })),
	})),
	[capacity, tail]
);
bars(
	"summary",
	"PostgreSQL route handlers",
	"100 concurrent clients · Next.js " + data.next + ` · ${system} · Median of 3 runs`,
	rows.filter((r) => r.clients === 100 && r.route !== "primes"),
	[capacity, tail]
);
