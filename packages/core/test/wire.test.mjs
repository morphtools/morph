import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import test from "node:test";
import { operation } from "../src/index.ts";

test("Go JSON preserves integer precision, timestamp text and nil slices, and unsafe numbers fail", async (t) => {
	const data = execFileSync("go", ["run", "./testdata/post.go"], { cwd: import.meta.dirname, encoding: "utf8" })
		.trim()
		.split("\n");
	const output = {
		kind: "struct",
		fields: [
			{ name: "id", source: "json", type: { kind: "int64", text: true } },
			{ name: "createdAt", source: "json", type: { kind: "time" } },
			{ name: "tags", source: "json", type: { kind: "slice", nullable: true, elem: { kind: "string" } } },
		],
	};
	const read = operation(
		{ contractVersion: 1, name: "posts.list", method: "GET", path: "/api/posts", output },
		{ origin: "https://example.org" }
	);
	t.mock.method(globalThis, "fetch", async () => new Response(data.shift()));
	for (const tags of [null, [], ["go"]]) {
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
	assert.deepEqual(decoded, [["a"], ["a/b", "c"], ["%2F", "é x", "?#&"], null, null]);
});
