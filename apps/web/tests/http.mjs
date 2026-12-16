import assert from "node:assert/strict";
import { test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";
import { createOperations } from "../src/morph/operations.ts";
import { counters, origin, request } from "./fixture.mjs";

const path = "/api/posts/p1";

function patch(viewer, body, url = path) {
	return request(url, viewer, { method: "PATCH", headers: { "Content-Type": "application/json" }, body });
}

async function read(viewer, url = path) {
	const response = await request(url, viewer);
	assert.equal(response.status, 200);
	const post = await response.json();
	assert.equal(post.viewer, viewer);
	return post;
}

async function failure(response, status, code) {
	assert.equal(response.status, status);
	assert.equal(response.headers.get("x-fixture-write"), null);
	assert.deepEqual(response.headers.getSetCookie(), []);
	const { error } = await response.json();
	assert.ok(error.message);
	if (code) assert.equal(error.code, code);
	assert.doesNotMatch(JSON.stringify(error), /private fixture detail|MarshalJSON|10000/);
	return error;
}

test("unmanaged hello and grouped Go route", async () => {
	assert.deepEqual(await (await request("/api/hello")).json(), { message: "Hello from Go!" });
	const id = "a +% 世界";
	const post = await read("alice", "/api/posts/" + encodeURIComponent(id));
	assert.equal(post.id, id);
	assert.equal(post.subtitle, null);
	assert.equal(post.createdAt, "2026-12-14T09:30:00.123456789Z");
	assert.equal(post.views, Number.MAX_SAFE_INTEGER);
	assert.equal(post.score, 0.1);
	assert.deepEqual(post.revisions, [1, 2]);
	await failure(await request(path), 401, "UNAUTHENTICATED");
	await failure(await request(path, "unknown"), 401, "UNAUTHENTICATED");
	await failure(await request(path + "?wait=false&wait=true", "alice"), 400, "INVALID_INPUT");
	await failure(await request("/api/posts/missing", "alice"), 404, "POST_NOT_FOUND");
	await failure(await request("/api/posts/failure", "alice"), 500);
});

test("catch-all segments reach Go one by one, including an encoded slash", async () => {
	const api = createOperations({ origin });
	assert.deepEqual(await api.docs.bySlug({ slug: ["a/b", "c d"], lang: "en" }), {
		slug: ["a/b", "c d"],
		joined: "a/b/c d",
		lang: "en",
	});
	assert.deepEqual(await api.docs.bySlug({ slug: ["é", "%2F"] }), { slug: ["é", "%2F"], joined: "é/%2F", lang: null });
	for (const slug of [undefined, []]) assert.deepEqual(await api.guides.bySlug({ slug }), { slug: null });
	assert.deepEqual(await api.guides.bySlug({ slug: ["x", "y/z"] }), { slug: ["x", "y/z"] });
	// Next.js sends a guides URL with one segment to the sibling [topic] route, so the client
	// rejects one item for the catch-all before it sends a request.
	assert.deepEqual(await api.guides.byTopic({ topic: "x" }), { topic: "x" });
	assert.deepEqual(await (await request("/api/guides/x")).json(), { topic: "x" });
	await assert.rejects(api.guides.bySlug({ slug: ["x"] }), (error) => {
		assert.equal(error.kind, "input");
		assert.deepEqual(error.issues, [
			{
				path: ["slug"],
				code: "invalid_path",
				message: "Next.js sends a URL with one item to the sibling route [topic]",
			},
		]);
		return true;
	});
	// [...slug] needs a segment. Next.js redirects an empty segment and a trailing slash.
	assert.equal((await request("/api/docs")).status, 404);
	for (const [url, location] of [
		["/api/docs/a//b", "/api/docs/a/b"],
		["/api/guides/", "/api/guides"],
	]) {
		const response = await request(url, null, { redirect: "manual" });
		assert.equal(response.status, 308);
		assert.equal(response.headers.get("location"), location);
	}
	await failure(await request("/api/guides?other=1"), 400, "INVALID_INPUT");
});

test("proxy rewrites before Go dispatch and preserves false", async () => {
	const response = await request("/morph-test/rewrite?wait=false", "alice");
	assert.equal(response.status, 200);
	assert.equal(response.headers.get("x-fixture-destination"), path + "?wait=false");
	assert.equal((await response.json()).id, "p1");
});

test("middleware, validation and permission failures leave the post unchanged", async () => {
	const before = await read("alice");
	const { writes } = await counters();
	await failure(await patch(null, "{"), 401, "UNAUTHENTICATED");
	for (const body of [
		"{",
		"{}",
		'{"title":3}',
		'{"title":null}',
		'{"Title":"x"}',
		'{"title":"x","extra":0}',
		'{"title":"x"}{}',
	]) {
		await failure(await patch("alice", body), 400, "INVALID_INPUT");
	}
	for (const title of ["", "  "]) {
		const error = await failure(await patch("alice", JSON.stringify({ title })), 422, "VALIDATION_FAILED");
		assert.equal(error.field, "title");
		assert.equal(error.message, "Enter a title");
	}
	await failure(await patch("alice", JSON.stringify({ title: "x".repeat(1 << 20) })), 413);
	assert.equal((await counters()).writes, writes);
	await failure(await patch("bob", '{"title":"Denied"}'), 403, "FORBIDDEN");
	await failure(await patch("alice", '{"title":"Invalid date"}', "/api/posts/encoding-error"), 500);
	assert.deepEqual(await read("alice"), before);
});

test("cross-origin browser writes fail before the operation runs", async () => {
	const before = await read("alice");
	const { writes } = await counters();
	const body = JSON.stringify({ title: "Cross-origin" });
	for (const headers of [
		{ "Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example" },
		{ "Sec-Fetch-Site": "same-site", "Origin": "https://app.example.com" },
		{ Origin: "https://evil.example" },
	]) {
		const response = await request(path, "alice", {
			method: "PATCH",
			headers: { ...headers, "Content-Type": "application/json" },
			body,
		});
		await failure(response, 403, "CROSS_ORIGIN_REQUEST");
	}
	assert.equal((await counters()).writes, writes);
	assert.deepEqual(await read("alice"), before);
	// Same-origin writes reach input validation. Next forwards the client Host to
	// Go, so an Origin without Sec-Fetch-Site matches it. A proxy rewrite changes
	// Host to localhost, so after a rewrite only Sec-Fetch-Site is checked here.
	for (const [url, headers] of [
		[path, { "Sec-Fetch-Site": "same-origin", "Origin": origin }],
		[path, { Origin: origin }],
		["/morph-test/rewrite", { "Sec-Fetch-Site": "same-origin", "Origin": origin }],
	]) {
		const response = await request(url, "alice", {
			method: "PATCH",
			headers: { ...headers, "Content-Type": "application/json" },
			body: "{}",
		});
		await failure(response, 400, "INVALID_INPUT");
	}
});

test("authorized PATCH stages two cookies and persists the new title", async () => {
	const before = await read("alice");
	const title = "Saved " + crypto.randomUUID();
	try {
		const response = await patch("alice", JSON.stringify({ title }));
		assert.equal(response.status, 201);
		assert.equal(response.headers.get("x-fixture-write"), "saved");
		const cookies = response.headers.getSetCookie().map((cookie) => cookie.split(";")[0]);
		assert.deepEqual(cookies.toSorted(), ["morph_edited=1", "morph_saved=1"]);
		assert.deepEqual(await response.json(), { ...before, title });
		assert.equal((await read("bob")).title, title);
	} finally {
		assert.equal((await patch("alice", JSON.stringify({ title: before.title }))).status, 201);
	}
});

test("server calls omit the incoming session by default", async () => {
	const page = await request("/morph-test?anonymous=1", "alice");
	assert.equal(page.status, 200);
	assert.match(await page.text(), /<p>Unauthenticated<\/p>/);
});

test("parallel server renders and Go reads isolate viewers", async () => {
	await Promise.all(
		["alice", "bob", "alice", "bob"].map(async (viewer) => {
			const [page, post] = await Promise.all([request("/morph-test", viewer), read(viewer)]);
			assert.equal(page.status, 200);
			const html = await page.text();
			assert.ok(html.includes(`data-viewer="${viewer}"`));
			assert.ok(html.includes(`<h1>${post.title}</h1>`));
			assert.deepEqual(
				page.headers.getSetCookie().filter((cookie) => cookie.startsWith("morph_")),
				[]
			);
		})
	);
});

async function until(check) {
	for (let attempt = 0; attempt < 50; attempt++) {
		if (check(await counters())) return;
		await delay(50);
	}
	assert.fail("Go did not observe the expected request state");
}

test("disconnect cancels an active Go request", async () => {
	const before = await counters();
	const controller = new AbortController();
	const aborted = assert.rejects(request(path + "?wait=true", "alice", { signal: controller.signal }), {
		name: "AbortError",
	});
	try {
		await until((state) => state.waiting > before.waiting);
	} finally {
		controller.abort();
		await aborted;
	}
	await until((state) => state.canceled > before.canceled && state.waiting === before.waiting);
});
