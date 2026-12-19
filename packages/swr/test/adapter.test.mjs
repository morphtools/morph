import assert from "node:assert/strict";
import test from "node:test";
import { operation } from "@morphtools/core";
import { mutate, SWRConfig, unstable_serialize } from "swr";
import { swr } from "../src/index.ts";

test("the read tuple captures input without sending a request", async () => {
	const input = { id: "p1" };
	const key = ["morph", "read", "posts.byId", "/api/posts/p1"];
	let calls = 0;
	const op = Object.assign(
		async (value) => {
			calls++;
			return value;
		},
		{
			method: "GET",
			readKey(value) {
				assert.equal(value, input);
				return key;
			},
			inputSchema: {},
			isValidationError: () => false,
		}
	);
	const read = swr(op);
	const [cacheKey, fetcher] = read.swr(input);
	assert.equal(calls, 0);
	assert.equal(cacheKey, key);
	assert.equal(await fetcher(cacheKey), input);
	assert.equal(await read(input), input);
	assert.equal(read.inputSchema, op.inputSchema);
	assert.equal(read.isValidationError, op.isValidationError);
	assert.equal(op.swr, undefined);
});

test("the mutation tuple uses the write key and forwards only arg", async () => {
	const key = ["morph", "write", "posts.rename"];
	const op = Object.assign(async (...args) => args, { method: "PATCH", writeKey: () => key });
	const [cacheKey, fetcher] = swr(op).swrMutation();
	const arg = { id: "p1", title: "Draft" };
	assert.equal(cacheKey, key);
	assert.deepEqual(await fetcher(cacheKey, { arg }), [arg]);
});

test("a null input gives a null key, so SWR does not fetch", () => {
	let keys = 0;
	const op = Object.assign(async () => "ok", { method: "GET", readKey: () => keys++ });
	const [key, fetcher] = swr(op).swr(null);
	assert.equal(key, null);
	assert.equal(typeof fetcher, "function");
	assert.equal(keys, 0);
});

test("invalid input gives a stable key and the fetcher reports the input error", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = { kind: "struct", fields: [{ name: "id", source: "path", type: { kind: "string" } }] };
	const read = swr(
		operation({ contractVersion: 1, name: "posts.byId", method: "GET", path: "/api/posts/[id]", input, output: input })
	);
	const [key, fetcher] = read.swr({ id: "" });
	assert.deepEqual(key, ["morph", "read", "posts.byId", 'invalid:{"id":""}']);
	assert.deepEqual(read.swr({ id: "" })[0], key);
	await assert.rejects(fetcher(key), { kind: "input" });
	assert.equal(fetch.mock.callCount(), 0);
});

test("catch-all keys use the canonical URL, and no segments equal an absent optional catch-all", () => {
	const segments = { kind: "slice", elem: { kind: "string" } };
	const input = { kind: "struct", fields: [{ name: "slug", source: "path", optional: true, type: segments }] };
	const read = swr(
		operation({
			contractVersion: 1,
			name: "docs.read",
			method: "GET",
			path: "/api/docs/[[...slug]]",
			input,
			output: input,
		})
	);
	assert.deepEqual(read.swr({ slug: ["a/b", "c"] })[0], ["morph", "read", "docs.read", "/api/docs/a%2Fb/c"]);
	assert.deepEqual(read.swr({ slug: [] })[0], ["morph", "read", "docs.read", "/api/docs"]);
	assert.deepEqual(read.swr({})[0], read.swr({ slug: [] })[0]);
	assert.deepEqual(read.swr({ slug: [".."] })[0], ["morph", "read", "docs.read", 'invalid:{"slug":[".."]}']);
});

test("the filter matches the keys of every input and only of this operation", async () => {
	const query = { kind: "struct", fields: [{ name: "q", source: "query", optional: true, type: { kind: "string" } }] };
	const output = { kind: "string" };
	const spec = { contractVersion: 1, method: "GET", path: "/api/todos", input: query, output };
	const list = swr(operation({ ...spec, name: "todos.list" }));
	const server = swr(operation({ ...spec, name: "todos.list" }, { origin: "https://example.com" }));
	const other = swr(operation({ ...spec, name: "todos.listing" }));
	const keys = [list.swr({})[0], list.swr({ q: "a" })[0], list.swr({ q: 1 })[0], server.swr({ q: "b" })[0]];
	const others = [other.swr({})[0], ["morph", "write", "todos.list"], ["morph", "read"], "todos.list", null, undefined];
	const matches = list.swrFilter();
	assert.deepEqual(keys.map(matches), [true, true, true, true]);
	assert.deepEqual(
		others.map(matches),
		others.map(() => false)
	);

	// SWR passes the key of each cached entry to the filter.
	const { cache } = SWRConfig.defaultValue;
	for (const key of [...keys, others[0]]) cache.set(unstable_serialize(key), { data: "old", _k: key });
	try {
		const changed = await mutate(matches, "new", { revalidate: false });
		assert.deepEqual(changed, ["new", "new", "new", "new"]);
		assert.deepEqual(
			[...keys, others[0]].map((key) => cache.get(unstable_serialize(key)).data),
			["new", "new", "new", "new", "old"]
		);
	} finally {
		for (const key of [...keys, others[0]]) cache.delete(unstable_serialize(key));
	}
});
