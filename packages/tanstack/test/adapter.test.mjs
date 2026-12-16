import assert from "node:assert/strict";
import test from "node:test";
import { operation } from "@morphtools/core";
import { QueryClient } from "@tanstack/react-query";
import { tanstack } from "../src/index.ts";

test("the query uses the core key and receives cancellation from QueryClient", async () => {
	const input = { id: "p1" };
	const key = ["morph", "read", "posts.byId", "/api/posts/p1"];
	let signal;
	const op = Object.assign(
		(value, options) => {
			assert.equal(value, input);
			signal = options.signal;
			return new Promise((_, reject) => signal.addEventListener("abort", () => reject(signal.reason), { once: true }));
		},
		{
			method: "GET",
			inputSchema: {},
			readKey(value) {
				assert.equal(value, input);
				return key;
			},
		}
	);
	const read = tanstack(op);
	const options = read.queryOptions(input, { staleTime: 123, queryKey: [], queryFn: () => null });
	assert.equal(signal, undefined);
	assert.equal(options.staleTime, 123);
	assert.equal(options.queryKey, read.queryKey(input));
	assert.equal(op.queryOptions, undefined);
	const client = new QueryClient();
	try {
		const pending = client.prefetchQuery(options);
		assert.equal(signal.aborted, false);
		await client.cancelQueries({ queryKey: key });
		await pending;
		assert.equal(signal.aborted, true);
	} finally {
		client.clear();
	}
});

test("a read without input accepts options in the first position", async () => {
	const op = Object.assign(
		async (input) => {
			assert.equal(input, undefined);
			return "hello";
		},
		{
			method: "GET",
			inputSchema: undefined,
			readKey: () => ["morph", "read", "hello", "/api"],
		}
	);
	const options = tanstack(op).queryOptions({ staleTime: 30_000 });
	assert.equal(options.staleTime, 30_000);
	assert.equal(await options.queryFn({ signal: new AbortController().signal }), "hello");
});

test("the mutation keeps callbacks and passes only variables to core", async () => {
	const key = ["morph", "write", "posts.rename"];
	const op = Object.assign(async (...args) => args, { method: "PATCH", writeKey: () => key });
	const onSuccess = () => key;
	const options = tanstack(op).mutationOptions({ onSuccess, mutationKey: [], mutationFn: () => null });
	assert.equal(options.mutationKey, key);
	assert.equal(options.onSuccess, onSuccess);
	const input = { id: "p1", title: "Draft" };
	assert.deepEqual(await options.mutationFn(input, {}), [input]);
});

test("invalid input builds options without throwing, and the query reports the input error", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = { kind: "struct", fields: [{ name: "id", source: "path", type: { kind: "string" } }] };
	const spec = {
		contractVersion: 1,
		name: "posts.byId",
		method: "GET",
		path: "/api/posts/[id]",
		input,
		output: { kind: "string" },
	};
	const read = tanstack(operation(spec));
	const options = read.queryOptions({ id: "" }, { enabled: false });
	assert.equal(options.enabled, false);
	assert.deepEqual(options.queryKey, ["morph", "read", "posts.byId", 'invalid:{"id":""}']);
	const client = new QueryClient();
	try {
		await assert.rejects(client.fetchQuery({ ...options, retry: false }), { kind: "input" });
	} finally {
		client.clear();
	}
	assert.equal(fetch.mock.callCount(), 0);
});

test("catch-all keys use the canonical URL, and no segments equal an absent optional catch-all", () => {
	const segments = { kind: "slice", elem: { kind: "string" } };
	const input = { kind: "struct", fields: [{ name: "slug", source: "path", optional: true, type: segments }] };
	const spec = {
		contractVersion: 1,
		name: "docs.read",
		method: "GET",
		path: "/api/docs/[[...slug]]",
		input,
		output: { kind: "string" },
	};
	const read = tanstack(operation(spec));
	assert.deepEqual(read.queryOptions({ slug: ["a/b", "c"] }).queryKey, [
		"morph",
		"read",
		"docs.read",
		"/api/docs/a%2Fb/c",
	]);
	assert.deepEqual(read.queryKey({ slug: [] }), ["morph", "read", "docs.read", "/api/docs"]);
	assert.deepEqual(read.queryKey({}), read.queryKey({ slug: [] }));
});
