import assert from "node:assert/strict";
import { request } from "./fixture.mjs";

const samples = [];
for (let index = 0; index < 31; index++) {
	const start = performance.now();
	const response = await request("/api/posts/p1", "alice");
	await response.arrayBuffer();
	const total = performance.now() - start;
	assert.equal(response.status, 200);
	const match = /go;dur=([\d.]+)/.exec(response.headers.get("server-timing"));
	assert.ok(match);
	const go = Number(match[1]);
	if (index) samples.push({ total, go, overhead: total - go });
}
function median(key) {
	const values = samples.map((sample) => sample[key]).toSorted((a, b) => a - b);
	return ((values[14] + values[15]) / 2).toFixed(3);
}
console.log("Median of 30 warm reads (ms)", {
	total: median("total"),
	handler: median("go"),
	outsideHandler: median("overhead"),
});
