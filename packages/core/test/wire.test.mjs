import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import test from "node:test";
import { operation } from "../src/index.ts";

test("Go JSON preserves integer precision and timestamp text, sends a nil slice as [], and unsafe numbers fail", async (t) => {
	const data = execFileSync("go", ["run", "./testdata/post.go"], { cwd: import.meta.dirname, encoding: "utf8" })
		.trim()
		.split("\n");
	const output = {
		kind: "struct",
		fields: [
			{ name: "id", source: "json", type: { kind: "int64", text: true } },
			{ name: "createdAt", source: "json", type: { kind: "time" } },
			{ name: "tags", source: "json", type: { kind: "slice", elem: { kind: "string" } } },
		],
	};
	const read = operation(
		{ contractVersion: 1, name: "posts.list", method: "GET", path: "/api/posts", output },
		{ origin: "https://example.org" }
	);
	t.mock.method(globalThis, "fetch", async () => new Response(data.shift()));
	for (const tags of [[], [], ["go"]]) {
		assert.deepEqual(await read(), { id: "9007199254740993", createdAt: "2026-12-14T10:30:00.123456789+01:00", tags });
	}
	const numbers = operation(
		{
			contractVersion: 1,
			name: "numbers",
			method: "GET",
			path: "/api/numbers",
			output: {
				kind: "struct",
				fields: [
					{ name: "id", source: "json", type: { kind: "int64" } },
					{ name: "ids", source: "json", type: { kind: "slice", elem: { kind: "int64" } } },
					{ name: "ratio", source: "json", type: { kind: "float32" } },
				],
			},
		},
		{ origin: "https://example.org" }
	);
	// Go writes math.MaxFloat32 as 3.4028235e+38, which rounds to a finite float32.
	assert.deepEqual(await numbers(), { id: 9007199254740991, ids: [-9007199254740991], ratio: 3.4028235e38 });
	// JSON.parse reads 9007199254740993 as 2^53, so the decoder rejects it instead of returning a wrong value.
	await assert.rejects(numbers(), (error) => {
		assert.equal(error.kind, "decode");
		assert.deepEqual(
			error.issues.map((issue) => issue.path),
			[["id"], ["ids", 0]]
		);
		return true;
	});
});

test("Go decodes the catch-all segments of client URLs, including an encoded slash", () => {
	const read = operation({
		contractVersion: 1,
		name: "docs.read",
		method: "GET",
		path: "/api/docs/[[...slug]]",
		input: {
			kind: "struct",
			fields: [{ name: "slug", source: "path", optional: true, type: { kind: "slice", elem: { kind: "string" } } }],
		},
		output: { kind: "string" },
	});
	const inputs = [["a"], ["a/b", "c"], ["%2F", "é x", "?#&"], [], undefined];
	const urls = inputs.map((slug) => read.readKey({ slug })[3]);
	const decoded = execFileSync("go", ["run", "./testdata/catchall.go", ...urls], {
		cwd: import.meta.dirname,
		encoding: "utf8",
	})
		.trim()
		.split("\n")
		.map((line) => JSON.parse(line));
	assert.deepEqual(decoded, [["a"], ["a/b", "c"], ["%2F", "é x", "?#&"], [], []]);
});

const string = { kind: "string" };
const field = (name, type, optional = false) => ({ name, source: "json", optional, type });
const node = {
	kind: "struct",
	fields: [
		field("name", string),
		field("children", {
			kind: "slice",
			get elem() {
				return node;
			},
		}),
		{
			name: "next",
			source: "json",
			optional: true,
			get type() {
				return node;
			},
		},
	],
};
const model = {
	kind: "struct",
	fields: [
		field("id", string),
		field("counts", { kind: "map", key: { kind: "int64" }, elem: { kind: "int32" } }),
		field("names", { kind: "map", key: string, elem: string }),
		field("data", { kind: "bytes" }),
		field("text", { kind: "bytes", codec: "base64" }),
		field("tree", node),
		field("raw", { kind: "json" }),
		field("note", { kind: "json" }, true),
	],
};
const id = "6ba7b810-9dad-11d1-80b4-00c04fd430c8";
const types = (...bodies) =>
	execFileSync("go", ["run", "./testdata/types.go", ...bodies], { cwd: import.meta.dirname, encoding: "utf8" })
		.trim()
		.split("\n");

test("the client decodes maps, bytes, recursive structs, raw JSON and UUIDs from Go", async (t) => {
	const read = operation(
		{ contractVersion: 1, name: "types", method: "GET", path: "/api/types", output: model },
		{ origin: "https://example.org" }
	);
	const responses = types();
	t.mock.method(globalThis, "fetch", async () => new Response(responses.shift()));
	// The zero value: a nil map, slice and byte slice are empty, and nil raw JSON is null.
	assert.deepEqual(await read(), {
		id: "00000000-0000-0000-0000-000000000000",
		counts: {},
		names: {},
		data: new Uint8Array(),
		text: "",
		tree: { name: "", children: [] },
		raw: null,
	});
	assert.deepEqual(await read(), {
		id,
		counts: { "-9223372036854775808": 1, "7": -2 },
		names: { [id]: "a" },
		data: new Uint8Array([251, 255, 0]),
		text: "aGk=",
		tree: { name: "a", children: [{ name: "b", children: [] }], next: { name: "c", children: [] } },
		raw: JSON.parse('{"__proto__":[1,null]}'),
		note: null,
	});
});

test("Go accepts maps, bytes, recursive structs, raw JSON and UUIDs from the client", async (t) => {
	const op = operation(
		{ contractVersion: 1, name: "types", method: "POST", path: "/api/types", input: model, output: model },
		{ origin: "https://example.org" }
	);
	const empty = {
		id,
		counts: {},
		names: {},
		data: new Uint8Array(),
		text: "",
		tree: { name: "", children: [] },
		raw: [],
	};
	const inputs = [
		empty,
		{ ...empty, raw: null, note: null },
		{
			id,
			counts: { "9223372036854775807": 1, "-1": -2147483648 },
			names: { [id]: "é" },
			data: new Uint8Array([0, 251, 255, 62]),
			text: "AA==",
			tree: { name: "a", children: [{ name: "b", children: [], next: { name: "c", children: [] } }] },
			raw: JSON.parse('{"__proto__":{"a":[1.5,true,null]}}'),
			note: { b: "\u2028" },
		},
	];
	const bodies = [];
	let responses = [];
	t.mock.method(globalThis, "fetch", async (_url, init) => {
		bodies.push(init.body);
		return new Response(responses.shift());
	});
	for (const input of inputs) await op(input).catch(() => {});
	assert.equal(bodies.length, inputs.length);
	responses = types(...bodies).slice(2);
	for (const input of inputs) assert.deepEqual(await op(input), input);
});
