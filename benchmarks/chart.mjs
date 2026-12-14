import assert from "node:assert/strict";
import { readFileSync, writeFileSync } from "node:fs";

const file = (name) => new URL(name, import.meta.url);

const routes = { ping: "Small JSON", sum: "Sum 256 integers", items: "List 256 items", primes: "Count primes" };
const languages = ["golang", "typescript"];
const colors = ["#69e7c2", "#a4baff"];
const workflows = {
	"workflow?mode=db": "DB query · 5 ms",
	"workflow?mode=serial": "Sequential queries · 3 × 5 ms",
	"workflow?mode=parallel": "Parallel queries · 3 × 5 ms",
	"workflow?mode=api": "External API · 40 ms",
};

function render(source, labels, prefix, heading) {
	const data = JSON.parse(readFileSync(file(source + ".json"), "utf8"));
	const rows = [];
	assert.equal(data.Samples.length, Object.keys(labels).length * 2 * languages.length * 4);
	for (const clients of [1, 16]) {
		for (const [route, label] of Object.entries(labels)) {
			const pair = languages.map((language) => {
				const runs = data.Samples.filter((s) => s.Clients === clients && s.Route === route && s.Language === language);
				assert.deepEqual(
					runs.map((s) => s.Round),
					[1, 2, 3, 4]
				);
				const median = (key) => {
					const values = runs.map((s) => s[key]).sort((a, b) => a - b);
					assert.ok(values.every((x) => Number.isFinite(x) && x > 0));
					return (values[1] + values[2]) / 2;
				};
				return { rps: median("RPS"), p95: median("P95ms"), p50: median("P50ms"), p99: median("P99ms") };
			});
			rows.push({ clients, label, pair });
		}
	}
	const esc = (s) => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
	const integer = (n) => Math.round(n).toLocaleString("en-US");
	for (const [key, title, unit] of [
		["rps", "Throughput", "Requests / second · higher is better"],
		["p95", "95th percentile latency", "Milliseconds · lower is better"],
	]) {
		const format = key === "rps" ? integer : (n) => n.toFixed(3);
		const chart = [
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 920 556" role="img" aria-labelledby="title desc">
<title id="title">${heading}${title} by route and concurrency</title>
<desc id="desc">Morph Go and Next.js TypeScript. Each client count has its own scale. ${rows.map((r) => r.label + " (" + r.clients + "): " + r.pair.map((v) => format(v[key])).join(" vs ")).join(". ")}</desc>
<rect width="920" height="556" rx="18" fill="#101620"/>
<g font-family="system-ui, sans-serif" fill="#f3f6fc">
<text x="30" y="46" font-size="26" font-weight="650">${heading}${title}</text>
<text x="30" y="74" font-size="16" fill="#b9c4d5">${unit}</text>`,
		];
		for (const [i, name] of ["Morph Go", "Next.js TypeScript"].entries()) {
			const x = 551 + i * 145;
			chart.push(
				`<circle cx="${x}" cy="45" r="6" fill="${colors[i]}"/><text x="${x + 15}" y="51" font-size="16">${name}</text>`
			);
		}
		for (const [col, clients] of [1, 16].entries()) {
			const x = 30 + col * 452;
			const group = rows.filter((r) => r.clients === clients);
			const max = Math.max(...group.flatMap((r) => r.pair.map((v) => v[key])));
			chart.push(
				`<text x="${x}" y="119" font-size="17" font-weight="600">${clients === 1 ? "1 client" : "16 concurrent clients"}</text>`
			);
			for (const [i, r] of group.entries()) {
				const y = 156 + i * 88;
				chart.push(`<text x="${x}" y="${y}" font-size="16" fill="#c6d0df">${r.label}</text>`);
				for (const [j, v] of r.pair.entries()) {
					const top = y + 11 + j * 21;
					chart.push(
						`<rect x="${x}" y="${top}" width="${((315 * v[key]) / max).toFixed(2)}" height="12" rx="3" fill="${colors[j]}"/><text x="${x + 400}" y="${top + 12}" font-family="monospace" text-anchor="end" font-size="16" fill="${colors[j]}">${format(v[key])}</text>`
					);
				}
			}
		}
		chart.push(
			`<path d="M30 498H890" stroke="#344051"/><text x="30" y="530" font-size="15" fill="#b9c4d5">${esc(data.CPU)} · ${esc(data.Platform)} · Next.js ${esc(data.Next)} · Median of 4 runs · Independent scales</text></g></svg>`
		);
		writeFileSync(file(prefix + key + ".svg"), chart.join("\n") + "\n");
	}
	const table = [
		"| Clients | Route | Handler | Req/s | p50 ms | p95 ms | p99 ms |",
		"|---:|---|---|---:|---:|---:|---:|",
	];
	for (const r of rows) {
		for (const [i, v] of r.pair.entries()) {
			table.push(
				`| ${r.clients} | ${r.label} | ${i === 0 ? "Morph Go" : "TypeScript"} | ${integer(v.rps)} | ${v.p50.toFixed(3)} | ${v.p95.toFixed(3)} | ${v.p99.toFixed(3)} |`
			);
		}
	}
	writeFileSync(file(source + ".md"), "# " + heading + "Median results\n\n" + table.join("\n") + "\n");
}

render("results", routes, "", "");
render("io", workflows, "io-", "Simulated I/O · ");
