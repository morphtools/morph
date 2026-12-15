import assert from "node:assert/strict";
import test from "node:test";
import { operation } from "@morphtools/core";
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
	const read = swr(operation({ name: "posts.byId", method: "GET", path: "/api/posts/[id]", input, output: input }));
	const [key, fetcher] = read.swr({ id: "" });
	assert.deepEqual(key, ["morph", "read", "posts.byId", 'invalid:{"id":""}']);
	assert.deepEqual(read.swr({ id: "" })[0], key);
	await assert.rejects(fetcher(key), { kind: "input" });
	assert.equal(fetch.mock.callCount(), 0);
});
