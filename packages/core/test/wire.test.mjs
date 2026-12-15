import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import test from "node:test";
import { operation } from "../src/index.ts";

test("Go JSON preserves integer precision, timestamp text and nil slices", async (t) => {
	const data = execFileSync("go", ["run", "./testdata/post.go"], { cwd: import.meta.dirname, encoding: "utf8" })
		.trim()
		.split("\n");
	const output = {
		kind: "struct",
		fields: [
			{ name: "id", source: "json", type: { kind: "int64" } },
			{ name: "createdAt", source: "json", type: { kind: "time" } },
			{ name: "tags", source: "json", type: { kind: "slice", nullable: true, elem: { kind: "string" } } },
		],
	};
	const read = operation(
		{ name: "posts.list", method: "GET", path: "/api/posts", output },
		{ origin: "https://example.org" }
	);
	t.mock.method(globalThis, "fetch", async () => new Response(data.shift()));
	for (const tags of [null, [], ["go"]]) {
		assert.deepEqual(await read(), { id: "9007199254740993", createdAt: "2026-12-14T10:30:00.123456789+01:00", tags });
	}
});
