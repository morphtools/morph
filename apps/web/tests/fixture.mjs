import assert from "node:assert/strict";

export const origin = process.env.MORPH_ORIGIN ?? "http://127.0.0.1:3000";
assert.match(origin, /^http:\/\/(127\.0\.0\.1|localhost):\d+$/, "Use a local fixture server");

export function request(path, viewer, options = {}) {
	const headers = new Headers(options.headers);
	if (viewer) headers.set("Cookie", `morph_session=${viewer}`);
	return fetch(origin + path, { redirect: "error", signal: AbortSignal.timeout(30_000), ...options, headers });
}

export async function counters() {
	const response = await request("/api/posts/p1", "alice", { method: "HEAD" });
	assert.equal(response.status, 200);
	function count(name) {
		const value = response.headers.get(name);
		assert.ok(value, name);
		return Number(value);
	}
	return {
		reads: count("x-reads"),
		writes: count("x-writes"),
		waiting: count("x-waiting"),
		canceled: count("x-canceled"),
	};
}
