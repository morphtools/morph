import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { runInNewContext } from "node:vm";
import { operation, isMorphError, MorphError } from "@morphtools/core";

const string = { kind: "string" };
const field = (name, type = string, source = "json", optional = false) => ({ name, type, source, optional });
const struct = (...fields) => ({ kind: "struct", fields });
const base = { contractVersion: 1, name: "posts.byId", path: "/app/api/posts/[id]", method: "GET", output: string };
const hello = { contractVersion: 1, name: "hello", path: "/api/hello", method: "GET", output: string };
const write = {
	...base,
	method: "PATCH",
	name: "posts.update",
	input: struct(field("id", string, "path"), field("title")),
};
const config = { origin: "https://example.org/", headers: { authorization: "token" } };

// The browser api resolves relative URLs against the page, so these tests run as if on one.
globalThis.location = new URL("https://example.org/page");

test("stale generated clients fail when creating operations", () => {
	const old = {
		name: "items.get",
		path: "/api/items/[id]",
		method: "GET",
		input: struct(field("id", { kind: "int64" }, "path")),
		output: string,
	};
	for (const spec of [old, { ...old, contractVersion: 2 }]) {
		assert.throws(
			() => operation(spec),
			/out of date.*@morphtools\/core.*Go tool.*different versions.*Run morph check with your package manager.*run morph generate\.$/
		);
	}
});

test("server and browser use identical canonical keys and isolated headers", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = struct(
		field("id", string, "path"),
		field("z", string, "query"),
		field("a", { kind: "bool" }, "query"),
		field("page", { kind: "uint64", codec: "bigint", text: true }, "query"),
		field("skip", string, "query", true)
	);
	const server = operation({ ...base, input }, config);
	const client = operation({ ...base, input });
	const params = { id: "p/%2F ?", z: "a b&", a: false, page: 9007199254740993n, skip: undefined };
	const url = "/app/api/posts/p%2F%252F%20%3F?a=false&page=9007199254740993&z=a+b%26";
	assert.deepEqual(server.readKey(params), ["morph", "read", base.name, url]);
	assert.deepEqual(client.readKey(params), server.readKey(params));
	assert.deepEqual(server.readKeyPrefix(), ["morph", "read", base.name]);
	assert.deepEqual(client.readKeyPrefix(), server.readKeyPrefix());
	assert.deepEqual(server.readKey(params).slice(0, 3), server.readKeyPrefix());
	assert.deepEqual(client.readKey({ ...params, id: "" }).slice(0, 3), client.readKeyPrefix());
	for (const id of ["", ".", "..", "\ud800", "a\udc00b"]) {
		assert.equal(client.inputSchema.safeParse({ ...params, id }).success, false);
		await assert.rejects(client({ ...params, id }), { kind: "input" });
	}
	assert.equal(fetch.mock.callCount(), 0);
	const signal = new AbortController().signal;
	assert.equal(await server(params, { signal }), "ok");
	await client(params);
	const [target, init] = fetch.mock.calls[0].arguments;
	assert.equal(target, "https://example.org" + url);
	assert.equal(init.cache, "no-store");
	assert.equal(init.redirect, "error");
	assert.equal(init.signal, signal);
	assert.equal(init.headers.get("authorization"), "token");
	assert.equal(init.body, undefined);
	const [relative, browser] = fetch.mock.calls[1].arguments;
	assert.equal(relative, url);
	assert.equal(browser.headers.has("authorization"), false);
	for (const origin of ["ftp://host", "https://host/path", "https://u:p@host", "https://host?key"]) {
		assert.throws(() => operation(base, { origin }), TypeError);
	}
});

test("URL integers use safe numbers by default and exact bigint values on request", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = struct(
		field("id", { kind: "int64" }, "path"),
		field("limit", { kind: "uint64" }, "query", true),
		field("exact", { kind: "uint64", codec: "bigint", text: true }, "query")
	);
	const op = operation({ ...base, input });
	const params = { id: Number.MIN_SAFE_INTEGER, limit: Number.MAX_SAFE_INTEGER, exact: 18446744073709551615n };
	for (const change of [
		{ id: -(2 ** 53) },
		{ id: 2 ** 53 },
		{ id: "1" },
		{ id: 1.5 },
		{ limit: "10" },
		{ limit: -1 },
		{ limit: 2 ** 53 },
		{ exact: 2n ** 64n },
		{ exact: 1 },
	]) {
		const data = { ...params, ...change };
		const { issues } = op.inputSchema["~standard"].validate(data);
		assert.deepEqual(
			issues.map((issue) => issue.path),
			[Object.keys(change)]
		);
		await assert.rejects(op(data), { kind: "input", issues });
	}
	assert.equal(fetch.mock.callCount(), 0);
	assert.equal(op.inputSchema.safeParse(params).success, true);
	const url = "/app/api/posts/-9007199254740991?exact=18446744073709551615&limit=9007199254740991";
	assert.equal(op.readKey(params)[3], url);
	await op(params);
	assert.equal(fetch.mock.calls[0].arguments[0], url);
	assert.deepEqual(op.readKey({ ...params, id: -0, limit: 0 }), op.readKey({ ...params, id: 0, limit: -0 }));
	const exact = operation({
		...base,
		input: struct(field("id", { kind: "int64", codec: "bigint", text: true }, "path")),
	});
	assert.equal(exact.readKey({ id: -(2n ** 63n) })[3], "/app/api/posts/-9223372036854775808");
	await assert.rejects(exact({ id: 2n ** 63n }), { kind: "input" });
});

test("nested codecs preserve precision, lists, optional values and response compatibility", async (t) => {
	const model = struct(
		field("id", { kind: "int64", text: true }),
		field("count", { kind: "uint64", codec: "bigint", text: true }),
		field("at", { kind: "time", codec: "date" }),
		field("text", { kind: "time" }),
		field("tags", { kind: "slice", elem: string }),
		field("subtitle", { ...string, nullable: true }),
		field("summary", string, "json", true),
		field("flag", { kind: "bool" }, "json", true),
		field("zero", { kind: "uint8" }, "json", true),
		field("empty", string, "json", true)
	);
	const spec = {
		...write,
		input: struct(field("id", string, "path"), field("post", model), field("q", string, "query")),
		output: model,
	};
	const op = operation(spec);
	const text = "2026-12-14T10:30:00.123456789+01:00";
	const wire = {
		id: "-9223372036854775808",
		count: "18446744073709551615",
		at: text,
		text,
		tags: null,
		subtitle: null,
		flag: false,
		zero: 0,
		empty: "",
	};
	const fetch = t.mock.method(globalThis, "fetch", async () =>
		Response.json({ ...wire, extra: true }, { status: 201 })
	);
	assert.deepEqual(op.writeKey(), ["morph", "write", "posts.update"]);
	for (const tags of [[], ["a"]]) {
		wire.tags = tags;
		const post = { ...wire, count: 18446744073709551615n, at: new Date("2026-12-14T09:30:00.123Z") };
		const data = { id: "1", post: { ...post, summary: undefined }, q: "" };
		assert.deepEqual(op.inputSchema.safeParse(data), { success: true, data });
		assert.equal(op.inputSchema["~standard"].validate(data).value, data);
		assert.equal(op.outputSchema["~standard"].validate(post).value, post);
		assert.deepEqual(
			op.outputSchema["~standard"].validate(wire).issues.map((issue) => issue.path),
			[["count"], ["at"]]
		);
		assert.deepEqual(await op(data), post);
		const [url, init] = fetch.mock.calls.at(-1).arguments;
		assert.equal(url, "/app/api/posts/1?q=");
		assert.equal(init.method, "PATCH");
		assert.equal(init.headers.get("content-type"), "application/json");
		assert.deepEqual(JSON.parse(init.body), { post: { ...wire, at: post.at.toISOString() } });
		for (const change of [
			{ at: text },
			{ count: wire.count },
			{ at: new Date(NaN) },
			{ at: new Date("+010000-01-01T00:00:00Z") },
			{ summary: null },
			{ subtitle: undefined },
			{ tags: null },
			{ unknown: true },
		]) {
			assert.equal(op.inputSchema.safeParse({ ...data, post: { ...post, ...change } }).success, false);
		}
	}
	// Go sends a nil slice as [], so a list is never null.
	fetch.mock.mockImplementation(async () => Response.json({ ...wire, tags: null }, { status: 201 }));
	await assert.rejects(op({ id: "1", post: { ...wire, at: new Date(0), count: 0n }, q: "" }), (error) => {
		assert.equal(error.kind, "decode");
		assert.deepEqual(error.issues[0].path, ["tags"]);
		return true;
	});
});

test("scalar and collection boundaries in both directions", async (t) => {
	let response;
	t.mock.method(globalThis, "fetch", async () => Response.json({ value: response }));
	for (const [type, good, bad] of [
		[
			{ kind: "int64", text: true },
			["-9223372036854775808", "9223372036854775807", "0"],
			["-9223372036854775809", "9223372036854775808", "-0", "01", "+1", "1e4", 1],
		],
		[{ kind: "uint64", text: true }, ["18446744073709551615", "0"], ["18446744073709551616", "-1"]],
		// A JSON number must be a safe integer: JSON.parse rounds 2^53 + 1 to 2^53.
		[
			{ kind: "int64" },
			[-9007199254740991, 9007199254740991, 0],
			[-9007199254740992, 9007199254740992, 1e21, 1.5, "1", Infinity, NaN, null],
		],
		[{ kind: "uint64" }, [0, 9007199254740991], [-1, 9007199254740992, 0.5, "0"]],
		[
			{ kind: "slice", elem: { kind: "int64" } },
			[[-9007199254740991, 9007199254740991], []],
			[[9007199254740992], ["1"]],
		],
		[{ kind: "array", elem: { kind: "uint64" }, length: 2 }, [[0, 1]], [[0, -1]]],
		// Nonzero values must round to a finite, nonzero float32.
		[
			{ kind: "float32" },
			[0, 0.1, 1e-45, -1e-45, 7.006492321624087e-46, 3.4028235e38, -3.4028235e38, 3.4028235677973362e38],
			[1e-46, -1e-46, 2 ** -150, 3.4028235677973366e38, 3.4028236e38, -3.4028236e38, 1e39, Infinity, NaN, "1"],
		],
		[{ kind: "slice", elem: { kind: "float32" } }, [[1.5]], [[1e39]]],
		[
			{ kind: "time" },
			["2000-02-29T23:59:59Z", "0000-01-01T00:00:00-03:30"],
			[
				"1900-02-29T00:00:00Z",
				"2026-01-01T24:00:00Z",
				"2026-01-01T00:00:00.1111111111Z",
				"2026-01-01T00:00:00+24:00",
				"2026-01-01T00:00:00",
			],
		],
		[{ kind: "enum", values: ["a", "b"] }, ["a"], ["c", null]],
		[{ kind: "int8" }, [-128, 127], [-129, 128, 1.5]],
		[{ kind: "uint32" }, [0, 4294967295], [-1, 4294967296]],
		[{ kind: "float64" }, [0.1], [Infinity, NaN, "2"]],
		[{ kind: "array", elem: string, length: 2 }, [["a", "b"]], [[], null, ["a", undefined], Array(2)]],
		[{ kind: "array", elem: string }, [[]], [["a"]]],
	]) {
		const model = struct(field("value", type));
		const op = operation({ ...write, path: "/api/test", input: model, output: model });
		for (response of good) assert.deepEqual(await op({ value: response }), { value: response });
		for (response of bad) {
			await assert.rejects(op({ value: response }), { kind: "input" });
			await assert.rejects(op({ value: good[0] }), { kind: "decode" });
		}
	}
});

test("float32 rejects underflow before fetch and sends signed zero as zero", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const f32 = { kind: "float32" };
	const input = struct(field("q", f32, "query"), field("f", f32));
	const op = operation({ ...write, path: "/api/test", input });
	for (const value of [1e-46, -1e-46, 1e39, -1e39]) {
		const data = { q: value, f: value };
		const { issues } = op.inputSchema["~standard"].validate(data);
		assert.deepEqual(
			issues.map((issue) => issue.path),
			[["q"], ["f"]]
		);
		await assert.rejects(op(data), { kind: "input", issues });
	}
	assert.equal(fetch.mock.callCount(), 0);
	assert.equal(op.inputSchema.safeParse({ q: 1e-45, f: -1e-45 }).success, true);
	await op({ q: -0, f: -0 });
	const [url, init] = fetch.mock.calls[0].arguments;
	assert.equal(url, "/api/test?q=0");
	assert.equal(init.body, '{"f":0}');
});

test("numeric issues show the applicable range or rounding rule", async (t) => {
	const model = struct(
		field("count", { kind: "int64" }),
		field("page", { kind: "uint64" }),
		field("exact", { kind: "int64", text: true }),
		field("big", { kind: "uint64", text: true, codec: "bigint" }),
		field("small", { kind: "int8" }),
		field("ratio", { kind: "float32" }),
		field("amount", { kind: "float64" })
	);
	const op = operation({ ...write, path: "/api/test", input: model, output: model });
	const bad = {
		count: 2 ** 53,
		page: -1,
		exact: "9223372036854775808",
		big: 2n ** 64n,
		small: 128,
		ratio: 1e-46,
		amount: Infinity,
	};
	const { issues } = op.inputSchema["~standard"].validate(bad);
	assert.deepEqual(issues, op.inputSchema.safeParse(bad).issues);
	for (const issue of issues) assert.equal(issue.code, "invalid_type");
	const messages = issues.map((issue) => issue.message);
	assert.equal(messages.length, 7);
	assert.match(messages[0], /safe integer between -9007199254740991 and 9007199254740991/);
	assert.doesNotMatch(messages[0], /,string/);
	assert.match(messages[1], /safe integer between 0 and 9007199254740991/);
	assert.match(messages[2], /decimal string between -9223372036854775808 and 9223372036854775807/);
	assert.match(messages[3], /bigint between 0 and 18446744073709551615/);
	assert.match(messages[4], /integer between -128 and 127/);
	assert.equal(messages[5], "Expected 0 or a number with a magnitude from about 1.4e-45 to 3.4028235e38 (float32).");
	assert.match(messages[6], /finite number/);
	await assert.rejects(op(bad), { kind: "input", issues });
	t.mock.method(globalThis, "fetch", async () => Response.json({ ...bad, big: String(bad.big) }));
	await assert.rejects(op({ count: 0, page: 0, exact: "0", big: 0n, small: 0, ratio: 0, amount: 0 }), (error) => {
		assert.equal(error.kind, "decode");
		// JSON writes Infinity as null, a wrong type that a stale client can cause.
		assert.equal(error.message, "Invalid response. If the Go route changed, run morph generate.");
		assert.match(error.issues[0].message, /9007199254740991 .*int64.*,string.*morph:"bigint"/);
		assert.match(error.issues[1].message, /0 and 9007199254740991 .*uint64/);
		assert.equal(error.issues[2].message, messages[2]);
		assert.match(error.issues[3].message, /decimal string between 0 and 18446744073709551615/);
		return true;
	});
});

test("unsafe integers suggest the Go change that fits their place", async (t) => {
	const int64 = { kind: "int64" };
	const cases = [
		// A json tag cannot change slice items, so they need []string or a slice of structs.
		[{ kind: "slice", elem: int64 }, [2 ** 53], [0], /\(int64\)\. For larger items, use \[\]string .*slice of structs/],
		[
			int64,
			2 ** 53,
			[],
			/\(int64\)\. For larger values, return a struct with a field tagged json:"id,string", or a Go string\.$/,
		],
		[struct(field("id", int64)), { id: 2 ** 53 }, ["id"], /Go struct field tagged json:"id,string".*morph:"bigint"/],
		// The tag names the JSON field.
		[struct(field("n", int64)), { n: 2 ** 53 }, ["n"], /Go struct field tagged json:"n,string"\./],
	];
	for (const [output, body, path, message] of cases) {
		const op = operation({ ...hello, output });
		t.mock.method(globalThis, "fetch", async () => Response.json(body));
		await assert.rejects(op(), (error) => {
			assert.equal(error.kind, "decode");
			assert.deepEqual(error.issues[0].path, path);
			assert.match(error.issues[0].message, message);
			assert.doesNotMatch(error.message, /generate/);
			return true;
		});
	}
});

test("decode errors suggest generating again only for a possibly stale client", async (t) => {
	const op = operation({ ...hello, output: struct(field("count", { kind: "int8" })) });
	t.mock.method(globalThis, "fetch", async () => Response.json({ count: "1" }));
	await assert.rejects(op(), {
		kind: "decode",
		message: "Invalid response. If the Go route changed, run morph generate.",
	});
	const wide = operation({ ...hello, output: struct(field("count", { kind: "int64" })) });
	t.mock.method(globalThis, "fetch", async () => Response.json({ count: 2 ** 53 }));
	await assert.rejects(wide(), {
		kind: "decode",
		message: "Invalid response: a value is outside the limits of the client. See the issues.",
	});
});

test("a value outside a range that Go cannot send means a stale client", async (t) => {
	const stale = "Invalid response. If the Go route changed, run morph generate.";
	// Go widened the field, for example int32 to int64, and the client was not generated again.
	const cases = [
		[{ kind: "int8" }, "300"],
		[{ kind: "uint8" }, "-1"],
		[{ kind: "int32" }, "3000000000"],
		[{ kind: "uint32" }, "4294967296"],
		[{ kind: "float32" }, "1e39"],
		[{ kind: "float64" }, "1e400"],
		[{ kind: "int64", text: true }, '"9223372036854775808"'],
		[{ kind: "uint64", text: true }, '"-1"'],
		// Go changed uint64 to int64: a negative value is safe, but uint64 cannot hold it.
		[{ kind: "uint64" }, "-1"],
	];
	for (const [output, body] of cases) {
		const op = operation({ ...hello, output });
		t.mock.method(globalThis, "fetch", async () => new Response(body));
		await assert.rejects(op(), (error) => {
			assert.equal(error.kind, "decode");
			assert.equal(error.message, stale, `${output.kind} ${body}`);
			return true;
		});
	}
});

test("a fraction or malformed decimal text for an integer is a wrong type, not a range issue", async (t) => {
	const stale = "Invalid response. If the Go route changed, run morph generate.";
	const range = "Invalid response: a value is outside the limits of the client. See the issues.";
	const cases = [
		// A route that now returns float64 1.5 to a client generated for int64.
		[{ kind: "int64" }, 1.5, stale],
		[{ kind: "uint64" }, 1.5, stale],
		[{ kind: "int8" }, 1.5, stale],
		[{ kind: "int64", text: true }, "01", stale],
		[{ kind: "int64", text: true }, "1.5", stale],
		[{ kind: "uint64", text: true, codec: "bigint" }, "-0", stale],
		// An integer outside the safe range stays a range issue.
		[{ kind: "uint64" }, 2 ** 53, range],
		[{ kind: "int64" }, -(2 ** 53), range],
	];
	for (const [output, body, message] of cases) {
		const op = operation({ ...hello, output });
		t.mock.method(globalThis, "fetch", async () => Response.json(body));
		await assert.rejects(op(), (error) => {
			assert.equal(error.kind, "decode");
			assert.equal(error.message, message, `${output.kind} ${body}`);
			assert.doesNotMatch(error.issues[0].message, message === stale ? /larger/ : /^$/);
			return true;
		});
	}
});

test("an unsafe path or query integer names the Go change", () => {
	const op = operation({
		...hello,
		path: "/api/items/[id]",
		input: struct(field("id", { kind: "int64" }, "path"), field("after", { kind: "uint64" }, "query")),
	});
	const { issues } = op.inputSchema.safeParse({ id: 2 ** 53, after: -1 });
	const hint = 'For larger values, add morph:"bigint" to the Go field for TypeScript bigint, or use a Go string field.';
	assert.deepEqual(
		issues.map((issue) => issue.message),
		[
			`Expected a safe integer between -9007199254740991 and 9007199254740991 (int64). ${hint}`,
			`Expected a safe integer between 0 and 9007199254740991 (uint64). ${hint}`,
		]
	);
});

test("issues identify nested fields and indices", () => {
	const op = operation({ ...write, input: struct(field("authors", { kind: "slice", elem: struct(field("name")) })) });
	const data = { authors: [{ name: "A" }, { Name: "B" }] };
	const result = op.inputSchema.safeParse(data);
	const standard = op.inputSchema["~standard"];
	assert.equal(standard.version, 1);
	assert.equal(standard.vendor, "morph");
	assert.deepEqual(standard.validate(data), { issues: result.issues });
	assert.equal(result.success, false);
	assert.deepEqual(
		result.issues.map((issue) => issue.path),
		[
			["authors", 1, "Name"],
			["authors", 1, "name"],
		]
	);
});

test("validation guards check the operation name, status, code, message and field", async (t) => {
	const op = operation(write);
	const server = operation(write, config);
	const other = operation({ ...write, name: "other" });
	let response;
	t.mock.method(globalThis, "fetch", async () => response);
	const valid = { code: "VALIDATION_FAILED", message: "Enter a title", field: "title" };
	assert.equal(op.isValidationError(new MorphError("http", valid.message, { ...valid, status: 422 })), false);
	for (const [status, error, expected] of [
		[422, valid, true],
		[400, valid, false],
		[422, { ...valid, field: "hidden" }, false],
		[422, { ...valid, code: "OTHER" }, false],
		[422, { ...valid, message: 1 }, false],
	]) {
		response = Response.json({ error, operation: "other" }, { status });
		await assert.rejects(op({ id: "1", title: "" }), (err) => {
			assert.ok(isMorphError(err));
			assert.equal(err.status, status);
			assert.equal(op.isValidationError(err), expected);
			assert.equal(server.isValidationError(err), expected);
			assert.equal(other.isValidationError(err), false);
			return true;
		});
	}
});

test("no input, proxy errors, malformed successes, transport failures and cancellation", async (t) => {
	const op = operation(hello);
	assert.equal(op.inputSchema, undefined);
	assert.deepEqual(op.outputSchema["~standard"].validate("ok"), { value: "ok" });
	assert.deepEqual(op.outputSchema.safeParse("ok"), { success: true, data: "ok" });
	assert.deepEqual(op.readKey(), ["morph", "read", "hello", "/api/hello"]);
	const fetch = t.mock.method(globalThis, "fetch", async () => new Response("proxy", { status: 502 }));
	await assert.rejects(op(), { kind: "http", status: 502, message: "HTTP 502" });
	fetch.mock.mockImplementation(async () => new Response("not JSON"));
	await assert.rejects(op(), { kind: "decode", status: 200, message: "Invalid JSON response" });
	for (const status of [202, 204]) {
		fetch.mock.mockImplementation(async () => new Response(null, { status }));
		await assert.rejects(op(), { kind: "decode", status, message: "Unexpected response status" });
	}
	fetch.mock.mockImplementation(async () => {
		throw new TypeError("network");
	});
	await assert.rejects(op(), { kind: "transport" });
	const signal = AbortSignal.abort();
	await assert.rejects(op(undefined, { signal }), (error) => error === signal.reason);
});

test("an abort reason cannot identify a validation error as local", async (t) => {
	const op = operation(write);
	const reason = new MorphError("http", "Invalid", { status: 422, code: "VALIDATION_FAILED", field: "title" });
	t.mock.method(globalThis, "fetch", async () => {
		throw reason;
	});
	await assert.rejects(op({ id: "1", title: "" }, { signal: AbortSignal.abort(reason) }), (error) => error === reason);
	assert.equal(op.isValidationError(reason), false);
});

test("validation errors are recognized across instances of an operation, but not when forged", async (t) => {
	const browser = operation(write);
	const server = operation(write, config);
	t.mock.method(globalThis, "fetch", async () =>
		Response.json({ error: { code: "VALIDATION_FAILED", message: "Enter a title", field: "title" } }, { status: 422 })
	);
	const error = await server({ id: "1", title: "" }).catch((reason) => reason);
	assert.equal(browser.isValidationError(error), true);
	const forged = Object.assign(Object.create(Object.getPrototypeOf(error)), error);
	assert.equal(isMorphError(forged), false);
	assert.equal(browser.isValidationError(forged), false);
});

test("errors carry a shared brand and only the details they have", () => {
	const error = new MorphError("transport", "Request failed");
	assert.equal(isMorphError(error), true);
	assert.equal(error.kind, "transport");
	for (const key of ["status", "code", "field", "issues", "cause"]) assert.equal(Object.hasOwn(error, key), false);
	const cause = new Error("network");
	const http = new MorphError("http", "Gone", { status: 410, code: "GONE", cause });
	assert.deepEqual([http.status, http.code, http.cause, Object.hasOwn(http, "field")], [410, "GONE", cause, false]);
	// Another copy of the runtime marks its errors with the same registered symbol.
	const copy = Object.defineProperty(new Error("x"), Symbol.for("morphtools.error"), { value: true });
	assert.equal(isMorphError(copy), true);
	for (const value of [new Error("x"), { kind: "http" }, null, "error"]) assert.equal(isMorphError(value), false);
});

test("lone surrogates are invalid in every string and enum field", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = struct(
		field("id", string, "path"),
		field("q", string, "query"),
		field("title"),
		field("state", { kind: "enum", values: ["a"] }),
		field("tags", { kind: "slice", elem: string }, "json", true)
	);
	const op = operation({ ...base, method: "POST", input });
	const valid = { id: "1", q: "\ud83d\ude00", title: "ok", state: "a" };
	assert.equal(op.inputSchema.safeParse(valid).success, true);
	for (const change of [{ q: "\ud800" }, { title: "a\ud800" }, { state: "\udc00" }, { tags: ["\udfff"] }]) {
		const result = op.inputSchema.safeParse({ ...valid, ...change });
		assert.equal(result.success, false);
		assert.equal(result.issues[0].code, "invalid_type");
		await assert.rejects(op({ ...valid, ...change }), { kind: "input" });
	}
	assert.equal(fetch.mock.callCount(), 0);
});

test("keys for invalid input are stable and do not throw, and the call reports the input error", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const op = operation({
		...base,
		input: struct(field("id", string, "path"), field("n", { kind: "int64", codec: "bigint", text: true }, "query")),
	});
	const empty = { id: "", n: 1n };
	const key = op.readKey(empty);
	assert.deepEqual(key, ["morph", "read", base.name, 'invalid:{"id":"","n":"1n"}']);
	assert.deepEqual(op.readKey({ ...empty }), key);
	assert.notDeepEqual(op.readKey({ id: ".", n: 1n }), key);
	const cyclic = { id: "" };
	cyclic.self = cyclic;
	assert.deepEqual(op.readKey(cyclic), ["morph", "read", base.name, "invalid:"]);
	assert.deepEqual(operation(hello).readKey("unexpected"), ["morph", "read", "hello", 'invalid:"unexpected"']);
	await assert.rejects(op(empty), { kind: "input" });
	assert.equal(fetch.mock.callCount(), 0);
});

test("query strings do not depend on URLSearchParams.size", async (t) => {
	const size = Object.getOwnPropertyDescriptor(URLSearchParams.prototype, "size");
	Object.defineProperty(URLSearchParams.prototype, "size", { configurable: true, get: () => undefined });
	t.after(() => Object.defineProperty(URLSearchParams.prototype, "size", size));
	const op = operation({ ...base, input: struct(field("id", string, "path"), field("q", string, "query")) });
	assert.equal(op.readKey({ id: "1", q: "x" })[3], "/app/api/posts/1?q=x");
});

test("a trailing slash in the route path is kept", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = struct(field("id", string, "path"), field("q", string, "query", true));
	const op = operation({ ...base, path: "/api/posts/[id]/", input }, config);
	assert.equal(op.readKey({ id: "p1" })[3], "/api/posts/p1/");
	assert.equal(op.readKey({ id: "p1", q: "x" })[3], "/api/posts/p1/?q=x");
	await op({ id: "p1", q: "x" });
	assert.equal(fetch.mock.calls[0].arguments[0], "https://example.org/api/posts/p1/?q=x");
	assert.equal(operation({ ...hello, path: "/" }).readKey()[3], "/");
	for (const path of ["api/", "//api/", "/\\api/"]) assert.throws(() => operation({ ...hello, path }), TypeError);
});

// Next.js 16.5.2 with trailingSlash: true redirects /api/files/v1.0/ to /api/files/v1.0, and it
// serves the other URLs below with and without the final slash. It reads the URL as sent.
test("a trailing slash stays out after a last segment that looks like a file name", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = struct(field("name", string, "path"), field("q", string, "query", true));
	const op = operation({ ...base, path: "/api/files/[name]/", input }, config);
	for (const name of ["v1.0", "a/b.c", "x.y_z", "x.Y1", "a.b.c", "1.2", "x._"]) {
		assert.equal(op.readKey({ name })[3], `/api/files/${encodeURIComponent(name)}`, name);
	}
	for (const name of ["v1", "a.b-c", ".env", "x.", "x.é", "x.(y)", "x.y~", "x.y'"]) {
		assert.equal(op.readKey({ name })[3], `/api/files/${encodeURIComponent(name)}/`, name);
	}
	assert.equal(op.readKey({ name: "v1.0", q: "x" })[3], "/api/files/v1.0?q=x");
	await op({ name: "v1.0", q: "x" });
	assert.equal(fetch.mock.calls[0].arguments[0], "https://example.org/api/files/v1.0?q=x");
	assert.equal(operation({ ...hello, path: "/api/v1.0/" }).readKey()[3], "/api/v1.0");
});

test("the browser api explains that server code needs createServerApi", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const page = globalThis.location;
	delete globalThis.location;
	t.after(() => {
		globalThis.location = page;
	});
	await assert.rejects(operation(hello)(), (error) => {
		assert.ok(isMorphError(error));
		assert.equal(error.kind, "transport");
		assert.match(error.message, /createServerApi/);
		return true;
	});
	assert.equal(fetch.mock.callCount(), 0);
	assert.equal(await operation(hello, config)(), "ok");
});

test("a catch-all encodes each segment and joins the segments with slashes", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const segments = { kind: "slice", elem: string };
	const input = struct(field("slug", segments, "path"), field("q", string, "query", true));
	const spec = { ...base, path: "/api/docs/[...slug]", input };
	const server = operation(spec, config);
	const client = operation(spec);
	for (const [slug, path] of [
		[["a"], "/api/docs/a"],
		[["a", "b"], "/api/docs/a/b"],
		[["a/b", "c d", "é"], "/api/docs/a%2Fb/c%20d/%C3%A9"],
		[["%2F", "?#"], "/api/docs/%252F/%3F%23"],
	]) {
		assert.deepEqual(server.readKey({ slug }), ["morph", "read", base.name, path]);
		assert.deepEqual(client.readKey({ slug, q: "x" }), ["morph", "read", base.name, path + "?q=x"]);
		assert.equal(client.inputSchema.safeParse({ slug }).success, true);
	}
	for (const slug of [[], [""], ["a", "."], [".."], ["a\ud800"], [1], ["a", null], null, "a", undefined]) {
		const result = client.inputSchema.safeParse({ slug });
		assert.equal(result.success, false, JSON.stringify(slug));
		assert.equal(server.readKey({ slug })[3].startsWith("invalid:"), true);
		await assert.rejects(server({ slug }), { kind: "input" });
	}
	// An issue for an item has the index of the item.
	for (const [slug, issues] of [
		[[], [{ path: ["slug"], code: "invalid_path", message: "Expected at least one path segment" }]],
		[["a", "."], [{ path: ["slug", 1], code: "invalid_path", message: "Invalid path segment" }]],
		[
			["", "b", ".."],
			[
				{ path: ["slug", 0], code: "invalid_path", message: "Invalid path segment" },
				{ path: ["slug", 2], code: "invalid_path", message: "Invalid path segment" },
			],
		],
		[[1], [{ path: ["slug", 0], code: "invalid_type", message: "Invalid string value" }]],
	]) {
		assert.deepEqual(client.inputSchema.safeParse({ slug }).issues, issues, JSON.stringify(slug));
		await assert.rejects(client({ slug }), (error) => {
			assert.deepEqual(error.issues, issues);
			return true;
		});
	}
	assert.equal(fetch.mock.callCount(), 0);
	assert.equal(await server({ slug: ["a/b", "c"] }), "ok");
	assert.equal(fetch.mock.calls[0].arguments[0], "https://example.org/api/docs/a%2Fb/c");
});

// The shared cases in internal/contract/testdata/routes.json follow what Next.js 16.5.2 serves.
// internal/contract.TestRoutes runs them too.
const routing = JSON.parse(
	readFileSync(join(import.meta.dirname, "../../../internal/contract/testdata/routes.json"), "utf8")
);

// An operation at the route of a routing case, with a path field for each dynamic segment.
function routed({ path, competitors }) {
	const fields = path
		.split("/")
		.filter((part) => part.startsWith("["))
		.map((part) => {
			const type = part.includes("...") ? { kind: "slice", elem: string } : string;
			return field(part.replace(/[[\].]/g, ""), type, "path", part.startsWith("[["));
		});
	return operation({ ...base, path, competitors, input: struct(...fields) });
}

test("a call rejects the URLs that Next.js serves with a competing route", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	for (const routingCase of routing.cases) {
		const op = routed(routingCase);
		for (const { input, route, field: name } of routingCase.calls) {
			const label = `${routingCase.path} ${JSON.stringify(input)}`;
			if (!route) {
				assert.equal(op.inputSchema.safeParse(input).success, true, label);
				assert.equal(op.readKey(input)[3].startsWith("/"), true, label);
				continue;
			}
			const issues = [
				{
					path: name === undefined ? [] : [name],
					code: "invalid_path",
					message: `Next.js sends this URL to the route ${route}`,
				},
			];
			assert.deepEqual(op.inputSchema.safeParse(input).issues, issues, label);
			assert.equal(op.readKey(input)[3].startsWith("invalid:"), true, label);
			await assert.rejects(
				op(input),
				(error) => error.kind === "input" && error.issues[0].message === issues[0].message
			);
		}
	}
	assert.equal(fetch.mock.callCount(), 0);

	// An invalid item has its own issue only.
	const optional = routed({ path: "/api/docs/[[...slug]]", competitors: ["/api/docs/[id]"] });
	assert.deepEqual(
		optional.inputSchema.safeParse({ slug: [1] }).issues.map((issue) => issue.code),
		["invalid_type"]
	);
	assert.deepEqual(
		optional.inputSchema.safeParse({ slug: ["."] }).issues.map((issue) => issue.path),
		[["slug", 0]]
	);
	// The routes keep the base path and the trailing slash of the operation.
	const based = routed({ path: "/base/api/docs/[...slug]/", competitors: ["/base/api/docs/search"] });
	assert.equal(
		based.inputSchema.safeParse({ slug: ["search"] }).issues[0].message,
		"Next.js sends this URL to the route /base/api/docs/search"
	);
	assert.equal(based.readKey({ slug: ["other"] })[3], "/base/api/docs/other/");
});

test("an optional catch-all without segments leaves out its segment", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const segments = { kind: "slice", elem: string };
	const input = struct(field("slug", segments, "path", true), field("q", string, "query", true));
	const op = operation({ ...base, path: "/api/docs/[[...slug]]", input }, config);
	for (const [value, path] of [
		[{}, "/api/docs"],
		[{ slug: undefined }, "/api/docs"],
		[{ slug: [] }, "/api/docs"],
		[{ slug: [], q: "x" }, "/api/docs?q=x"],
		[{ slug: ["a", "b/c"] }, "/api/docs/a/b%2Fc"],
	]) {
		assert.deepEqual(op.readKey(value), ["morph", "read", base.name, path]);
		assert.equal(op.inputSchema.safeParse(value).success, true);
	}
	for (const slug of [[""], ["."], null, "a"]) {
		assert.equal(op.inputSchema.safeParse({ slug }).success, false, JSON.stringify(slug));
	}
	await op({});
	assert.equal(fetch.mock.calls[0].arguments[0], "https://example.org/api/docs");
	// A root catch-all and a trailing slash, as with trailingSlash: true.
	const root = operation({ ...base, path: "/api/[[...slug]]/", input });
	assert.equal(root.readKey({})[3], "/api/");
	assert.equal(root.readKey({ slug: ["a"] })[3], "/api/a/");
	// An absent optional catch-all never reads a member of Object.prototype.
	const named = struct(field("toString", segments, "path", true));
	assert.equal(operation({ ...base, path: "/api/docs/[[...toString]]", input: named }).readKey({})[3], "/api/docs");
});

test("an optional JSON list is left out when undefined and is never null", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json({ title: "a" }));
	const list = { kind: "slice", elem: string };
	const note = struct(field("tags", list, "json", true));
	const input = struct(
		field("id", string, "path"),
		field("tags", list, "json", true),
		field("notes", { kind: "slice", elem: note })
	);
	const output = struct(field("title"), field("tags", list, "json", true));
	const op = operation({ ...write, input, output }, config);
	for (const [value, body] of [
		[{ id: "1", notes: [] }, { notes: [] }],
		[{ id: "1", tags: undefined, notes: [{}] }, { notes: [{}] }],
		[
			{ id: "1", tags: [], notes: [{ tags: [] }] },
			{ tags: [], notes: [{ tags: [] }] },
		],
		[
			{ id: "1", tags: ["b", "a"], notes: [] },
			{ tags: ["b", "a"], notes: [] },
		],
	]) {
		assert.equal(op.inputSchema.safeParse(value).success, true);
		assert.deepEqual(await op(value), { title: "a" });
		assert.deepEqual(JSON.parse(fetch.mock.calls.at(-1).arguments[1].body), body);
	}
	const calls = fetch.mock.callCount();
	for (const [value, path] of [
		[{ id: "1", tags: null, notes: [] }, ["tags"]],
		[{ id: "1", tags: [null], notes: [] }, ["tags", 0]],
		[{ id: "1", notes: [{ tags: null }] }, ["notes", 0, "tags"]],
	]) {
		const result = op.inputSchema.safeParse(value);
		assert.deepEqual(
			result.issues.map((issue) => [issue.path, issue.code]),
			[[path, "invalid_type"]]
		);
		await assert.rejects(op(value), { kind: "input" });
	}
	assert.equal(fetch.mock.callCount(), calls);
	// Go omits a nil or empty list with omitempty, so a response without it is valid and null is not.
	fetch.mock.mockImplementation(async () => Response.json({ title: "a", tags: null }));
	await assert.rejects(op({ id: "1", notes: [] }), (error) => {
		assert.equal(error.kind, "decode");
		assert.deepEqual(error.issues[0].path, ["tags"]);
		return true;
	});
	assert.equal(op.outputSchema.safeParse({ title: "a", tags: null }).success, false);
	assert.equal(op.outputSchema.safeParse({ title: "a" }).success, true);
	// Bindings from before 0.2.0 mark a named list as nullable. An optional field still rejects null.
	const old = operation({ ...write, input: struct(field("tags", { ...list, nullable: true }, "json", true)), output });
	assert.deepEqual(
		old.inputSchema.safeParse({ tags: null }).issues.map((issue) => [issue.path, issue.code]),
		[[["tags"], "invalid_type"]]
	);
	assert.equal(old.inputSchema.safeParse({ tags: [] }).success, true);
});

test("a query list repeats its key once per item, in order", async (t) => {
	const fetch = t.mock.method(globalThis, "fetch", async () => Response.json("ok"));
	const input = struct(
		field("tag", { kind: "slice", elem: string }, "query", true),
		field("id", { kind: "slice", elem: { kind: "int64" } }, "query", true),
		field("a", string, "query", true)
	);
	const op = operation({ ...hello, input }, config);
	for (const [value, path] of [
		[{}, "/api/hello"],
		[{ tag: undefined, id: [] }, "/api/hello"],
		[{ tag: [""] }, "/api/hello?tag="],
		[{ tag: ["b", "a b", "b"], id: [-1, 2], a: "x" }, "/api/hello?a=x&id=-1&id=2&tag=b&tag=a+b&tag=b"],
	]) {
		assert.deepEqual(op.readKey(value), ["morph", "read", hello.name, path]);
		assert.equal(op.inputSchema.safeParse(value).success, true);
		await op(value);
		assert.equal(fetch.mock.calls.at(-1).arguments[0], "https://example.org" + path);
	}
	for (const [value, path] of [
		[{ tag: null }, ["tag"]],
		[{ tag: "a" }, ["tag"]],
		[{ tag: [1] }, ["tag", 0]],
		[{ id: [2 ** 53] }, ["id", 0]],
	]) {
		assert.deepEqual(
			op.inputSchema.safeParse(value).issues.map((issue) => issue.path),
			[path]
		);
	}
});

// An operation that takes and returns { value } of one type, and a function that sets its response.
function echo(t, type, optional = false) {
	const model = struct(field("value", type, "json", optional));
	const op = operation({ ...write, path: "/api/test", input: model, output: model });
	let body = "{}";
	const fetch = t.mock.method(globalThis, "fetch", async () => new Response(body));
	return {
		op,
		sent: () => JSON.parse(fetch.mock.calls.at(-1).arguments[1].body),
		respond(text) {
			body = text;
		},
	};
}

const issuePaths = (issues) => issues.map((issue) => issue.path);
const map = (elem, key = string) => ({ kind: "map", key, elem });

test("maps convert their values and check their keys", async (t) => {
	const { op, sent, respond } = echo(t, map({ kind: "int64", codec: "bigint", text: true }));
	respond('{"value":{"a":"1","":"-2","toString":"3"}}');
	const value = { "a": 1n, "": -2n, "toString": 3n };
	assert.deepEqual(await op({ value: { ...value, skip: undefined } }), { value });
	assert.deepEqual(sent(), { value: { "a": "1", "": "-2", "toString": "3" } });
	assert.equal(op.inputSchema["~standard"].validate({ value }).issues, undefined);
	assert.deepEqual(issuePaths(op.outputSchema.safeParse({ value: { a: "1" } }).issues), [["value", "a"]]);
	assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value: { "a\ud800": 1n } }).issues), [["value", "a\ud800"]]);
	// Go sends a nil map as {}, so a map is never null.
	for (const text of ["null", "[]", '"a"', '{"a":null}', '{"a":1}']) {
		respond(`{"value":${text}}`);
		await assert.rejects(op({ value: {} }), { kind: "decode" }, text);
	}
});

test("a map accepts plain objects only, and its result is an ordinary object", async (t) => {
	const { op, sent, respond } = echo(t, map({ kind: "int32" }));
	class Counts {
		a = 1;
	}
	for (const value of [
		null,
		[],
		[1],
		new Map([["a", 1]]),
		new Date(),
		new Set(),
		new Counts(),
		new Uint8Array(2),
		"a",
	]) {
		assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value }).issues), [["value"]]);
		await assert.rejects(op({ value }), { kind: "input" });
	}
	const bare = Object.assign(Object.create(null), { a: 1 });
	for (const value of [bare, runInNewContext("({ a: 1 })")]) {
		await op({ value }).catch(() => {});
		assert.deepEqual(sent(), { value: { a: 1 } });
	}
	// __proto__ is an ordinary key: it does not set a prototype, on the way in or out.
	const text = '{"value":{"__proto__":1,"constructor":2}}';
	respond(text);
	const { value } = await op(JSON.parse(text));
	assert.equal(JSON.stringify(sent()), text);
	assert.equal(JSON.stringify({ value }), text);
	assert.equal(Object.hasOwn(value, "__proto__"), true);
	assert.equal(Object.getPrototypeOf(value), Object.prototype);
	assert.equal({}.constructor, Object);
});

test("map keys follow the enum or the integer range of the Go type", async (t) => {
	for (const [key, good, bad] of [
		[{ kind: "enum", values: ["a", "b"] }, ["a", "b"], ["c", "", "toString"]],
		[{ kind: "int8" }, ["-128", "0", "127"], ["-129", "128", "-0", "01", "+1", "1.0", "1e1", " 1", "", "a"]],
		[{ kind: "uint8" }, ["0", "255"], ["256", "-1"]],
		[{ kind: "int32" }, ["-2147483648", "2147483647"], ["2147483648"]],
		[{ kind: "uint32" }, ["4294967295"], ["4294967296"]],
		// A key is text, so a 64-bit key has the full range.
		[
			{ kind: "int64" },
			["-9223372036854775808", "9223372036854775807"],
			["-9223372036854775809", "9223372036854775808"],
		],
		[{ kind: "uint64" }, ["18446744073709551615"], ["18446744073709551616", "-1"]],
	]) {
		const { op, sent, respond } = echo(t, map({ kind: "bool" }, key));
		for (const name of good) {
			const data = { value: { [name]: true } };
			respond(JSON.stringify(data));
			assert.deepEqual(await op(data), data);
			assert.deepEqual(sent(), data);
		}
		for (const name of bad) {
			const data = { value: { [name]: true } };
			assert.deepEqual(issuePaths(op.inputSchema.safeParse(data).issues), [["value", name]], `${key.kind} ${name}`);
			respond(JSON.stringify(data));
			await assert.rejects(op({ value: {} }), (error) => {
				assert.equal(error.kind, "decode");
				assert.deepEqual(issuePaths(error.issues), [["value", name]]);
				return true;
			});
		}
	}
});

test("an unsafe integer in a map suggests a Go type that fits a map", async (t) => {
	const { op, respond } = echo(t, map({ kind: "int64" }));
	respond('{"value":{"a":9007199254740993}}');
	await assert.rejects(op({ value: {} }), (error) => {
		assert.match(error.message, /outside the limits/);
		assert.match(error.issues[0].message, /map\[string\]string with decimal text/);
		return true;
	});
});

test("bytes are a Uint8Array and canonical base64 on the wire", async (t) => {
	const { op, sent, respond } = echo(t, { kind: "bytes" });
	for (const bytes of [[], [0], [255, 254], [1, 2, 3], [251, 255, 191, 62]]) {
		const text = Buffer.from(bytes).toString("base64");
		respond(JSON.stringify({ value: text }));
		// A view on a part of a larger buffer sends only its own bytes.
		const view = new Uint8Array([9, ...bytes, 9]).subarray(1, bytes.length + 1);
		for (const value of [new Uint8Array(bytes), Buffer.from(bytes), view]) {
			const data = await op({ value });
			assert.deepEqual(sent(), { value: text });
			assert.deepEqual(data, { value: new Uint8Array(bytes) });
			assert.equal(Object.getPrototypeOf(data.value), Uint8Array.prototype);
			assert.equal(op.outputSchema.safeParse({ value }).success, true);
		}
	}
	const other = runInNewContext("new Uint8Array([1, 2, 3])");
	assert.equal(op.inputSchema.safeParse({ value: other }).success, true);
	const buffer = new ArrayBuffer(8);
	for (const value of [null, "AQI=", [1], buffer, new DataView(buffer), new Uint8ClampedArray(1), new Int8Array(1)]) {
		assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value }).issues), [["value"]]);
	}
	// A transfer leaves an empty array, which must not go out as no data.
	const moved = new Uint8Array([1, 2, 3]);
	structuredClone(moved.buffer, { transfer: [moved.buffer] });
	assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value: moved }).issues), [["value"]]);
});

const malformed = [
	"A",
	"AA",
	"AAA",
	"AB==",
	"AAB=",
	"AA==\n",
	"A A=",
	"AA=",
	"AAAA=",
	"A===",
	"====",
	"-_-_",
	"AA==AA==",
];

test("base64 is accepted in its canonical form only, in both codecs", async (t) => {
	const bytes = echo(t, { kind: "bytes" });
	for (const value of malformed) {
		bytes.respond(JSON.stringify({ value }));
		await assert.rejects(bytes.op({ value: new Uint8Array() }), { kind: "decode" }, value);
	}
	const text = echo(t, { kind: "bytes", codec: "base64" });
	for (const value of ["", "AA==", "AAA=", "AAAA", "+/+/"]) {
		text.respond(JSON.stringify({ value }));
		assert.deepEqual(await text.op({ value }), { value });
		assert.deepEqual(text.sent(), { value });
	}
	for (const value of [...malformed, new Uint8Array(1), null]) {
		assert.deepEqual(issuePaths(text.op.inputSchema.safeParse({ value }).issues), [["value"]]);
		text.respond(JSON.stringify({ value }));
		await assert.rejects(text.op({ value: "" }), { kind: "decode" });
	}
});

test("megabytes of bytes and base64 convert without a stack or argument limit", async (t) => {
	const value = new Uint8Array(3 << 20).map((_, index) => index * 31);
	const encoded = Buffer.from(value).toString("base64");
	const bytes = echo(t, { kind: "bytes" });
	bytes.respond(JSON.stringify({ value: encoded }));
	const data = await bytes.op({ value });
	assert.equal(Buffer.compare(data.value, value), 0);
	assert.equal(bytes.sent().value, encoded);
	const text = echo(t, { kind: "bytes", codec: "base64" });
	text.respond(JSON.stringify({ value: encoded + "A" }));
	await assert.rejects(text.op({ value: encoded }), { kind: "decode" });
});

test("a raw JSON value is checked on request and keeps its value on response", async (t) => {
	const { op, sent, respond } = echo(t, { kind: "json" });
	for (const value of [
		null,
		true,
		-1.5,
		"é",
		[],
		{},
		[1, [null, { a: "b" }]],
		{ "a": { b: [false] }, "": 0 },
		JSON.parse('{"__proto__":{"x":1}}'),
	]) {
		respond(JSON.stringify({ value }));
		assert.deepEqual(await op({ value }), { value });
		assert.equal(JSON.stringify(sent()), JSON.stringify({ value }));
		assert.equal(op.outputSchema.safeParse({ value }).success, true);
	}
	await op({ value: { a: 1, b: undefined, c: [{ d: undefined }] } });
	assert.deepEqual(sent(), { value: { a: 1, c: [{}] } });
	for (const [value, ...path] of [
		[NaN],
		[1n],
		["\ud800"],
		[new Date()],
		[new Map()],
		[new Uint8Array(1)],
		[() => 1],
		[Symbol("a")],
		[[1, undefined], 1],
		[Array(1), 0],
		[{ a: [{ b: Infinity }] }, "a", 0, "b"],
		[{ a: { toJSON: () => 1 } }, "a", "toJSON"],
		[{ "\udc00": 1 }, "\udc00"],
	]) {
		assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value }).issues), [["value", ...path]]);
		await assert.rejects(op({ value }), { kind: "input" });
	}
	assert.deepEqual(op.inputSchema.safeParse({}).issues, [
		{ path: ["value"], code: "required", message: "Required field" },
	]);
});

test("a raw JSON response is checked, and a problem in it is a range issue", async (t) => {
	const range = "Invalid response: a value is outside the limits of the client. See the issues.";
	const { op, respond } = echo(t, { kind: "json" });
	for (const [text, ...path] of [
		["1e999", "value"],
		["-1e999", "value"],
		['{"a":[1,1e999]}', "value", "a", 1],
		['"\\ud800"', "value"],
		['{"a":["\\udc00"]}', "value", "a", 0],
		['{"\\ud800":1}', "value", "\ud800"],
		[
			`${'{"a":'.repeat(600)}{}${"}".repeat(600)}`,
			...Array(501)
				.fill(0)
				.map((_, i) => (i === 0 ? "value" : "a")),
		],
	]) {
		respond(`{"value":${text}}`);
		await assert.rejects(op({ value: null }), (error) => {
			assert.equal(error.kind, "decode");
			assert.equal(error.message, range, text);
			assert.deepEqual(error.issues[0].path, path, text);
			return true;
		});
	}
	respond('{"value":1e999}');
	await assert.rejects(op({ value: null }), (error) => {
		assert.equal(error.issues[0].message, "Expected a finite number, not Infinity.");
		return true;
	});
	// A response that resolves passes its own output schema.
	respond('{"value":{"__proto__":{"x":[null,12345678901234567890]},"a":null}}');
	const data = await op({ value: null });
	assert.equal(op.outputSchema.safeParse(data).success, true);
	assert.equal(Object.hasOwn(data.value, "__proto__"), true);
	assert.equal(Object.getPrototypeOf(data.value), Object.prototype);
});

test("an optional field accepts null only for an unchecked JSON value", async (t) => {
	const json = echo(t, { kind: "json" }, true);
	json.respond('{"value":null}');
	assert.deepEqual(await json.op({ value: null }), { value: null });
	assert.deepEqual(json.sent(), { value: null });
	assert.deepEqual(await json.op({ value: undefined }), { value: null });
	assert.deepEqual(json.sent(), {});
	for (const [type, empty] of [
		[map(string), {}],
		[{ kind: "bytes", codec: "base64" }, ""],
	]) {
		const { op, sent, respond } = echo(t, type, true);
		respond("{}");
		assert.deepEqual(await op({ value: empty }), {});
		assert.deepEqual(sent(), { value: empty });
		assert.deepEqual(await op({}), {});
		assert.deepEqual(sent(), {});
		assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value: null }).issues), [["value"]]);
		respond('{"value":null}');
		await assert.rejects(op({}), { kind: "decode" });
	}
});

// The descriptors of recursive models, as the generator writes them.
const CommentDescriptor = {
	kind: "struct",
	fields: [
		field("text"),
		{
			name: "replies",
			source: "json",
			type: {
				kind: "slice",
				get elem() {
					return CommentDescriptor;
				},
			},
		},
		{
			name: "parent",
			source: "json",
			optional: true,
			get type() {
				return CommentDescriptor;
			},
		},
	],
};
const TreeDescriptor = {
	kind: "map",
	key: string,
	get elem() {
		return TreeDescriptor;
	},
};

test("recursive models convert at every level", async (t) => {
	const { op, sent, respond } = echo(t, CommentDescriptor);
	const value = { text: "a", replies: [{ text: "b", replies: [], parent: { text: "c", replies: [] } }] };
	respond(JSON.stringify({ value }));
	assert.deepEqual(await op({ value }), { value });
	assert.deepEqual(sent(), { value });
	value.replies[0].parent.text = 1;
	assert.deepEqual(issuePaths(op.inputSchema.safeParse({ value }).issues), [["value", "replies", 0, "parent", "text"]]);
	const tree = echo(t, TreeDescriptor);
	assert.equal(tree.op.inputSchema.safeParse({ value: { a: { b: {} }, c: {} } }).success, true);
	assert.deepEqual(issuePaths(tree.op.inputSchema.safeParse({ value: { a: { b: 1 } } }).issues), [["value", "a", "b"]]);
});

function nest(depth, wrap, value) {
	for (let i = 0; i < depth; i++) value = wrap(value);
	return value;
}

test("cyclic and very deep values give an issue", async (t) => {
	const comment = { text: "a", replies: [] };
	// Two references per level would double the work at each level without a check for cycles.
	comment.replies.push(comment, comment);
	const tree = {};
	tree.a = tree;
	const list = [];
	list.push([list]);
	const json = { kind: "json" };
	for (const [type, value, path] of [
		[CommentDescriptor, comment, ["value", "replies", 0]],
		[TreeDescriptor, tree, ["value", "a"]],
		[json, tree, ["value", "a"]],
		[json, list, ["value", 0, 0]],
	]) {
		const { op } = echo(t, type);
		await assert.rejects(op({ value }), (error) => {
			assert.equal(error.kind, "input");
			assert.deepEqual(error.issues[0], { path, code: "invalid_type", message: "Cyclic value" });
			return true;
		});
		assert.equal(op.outputSchema.safeParse({ value }).success, false);
	}
	for (const depth of [501, 20_000]) {
		for (const [type, value] of [
			[
				CommentDescriptor,
				nest(depth, (inner) => ({ text: "a", replies: [], parent: inner }), { text: "a", replies: [] }),
			],
			[TreeDescriptor, nest(depth, (inner) => ({ a: inner }), {})],
		]) {
			const { op, respond } = echo(t, type);
			assert.equal(op.inputSchema.safeParse({ value }).issues[0].path.length, 501);
			await assert.rejects(op({ value }), { kind: "input" });
			// Build the text by hand: JSON.stringify can overflow the stack.
			respond(`{"value":${'{"a":'.repeat(depth)}{}${"}".repeat(depth)}}`);
			// Go sends such a value, so a new generation does not help.
			if (type === TreeDescriptor)
				await assert.rejects(op({ value: {} }), { kind: "decode", message: /outside the limits of the client/ });
		}
		const { op } = echo(t, json);
		assert.equal(op.inputSchema.safeParse({ value: nest(depth, (inner) => [inner], 1) }).issues.length, 1);
	}
	// The same object at two places is not a cycle.
	const shared = { b: {} };
	const { op } = echo(t, TreeDescriptor);
	assert.equal(op.inputSchema.safeParse({ value: { x: shared, y: shared } }).success, true);
	assert.equal(op.inputSchema.safeParse({ value: nest(499, (inner) => ({ a: inner }), {}) }).success, true);

	const read = operation({ ...hello, input: struct(field("q", string, "query")) });
	for (const q of [tree, nest(20_000, (inner) => [inner], 1)]) {
		assert.match(read.readKey({ q })[3], /^invalid:/);
		await assert.rejects(read({ q }), { kind: "input" });
	}
});

test("a nullable result can be null", async (t) => {
	const post = struct(field("title"));
	const op = operation({ ...hello, output: { ...post, nullable: true } });
	const fetch = t.mock.method(globalThis, "fetch", async () => new Response("null"));
	assert.equal(await op(), null);
	assert.deepEqual(op.outputSchema.safeParse(null), { success: true, data: null });
	fetch.mock.mockImplementation(async () => Response.json({ title: "a" }));
	assert.deepEqual(await op(), { title: "a" });
	fetch.mock.mockImplementation(async () => new Response("null"));
	await assert.rejects(operation({ ...hello, output: post })(), { kind: "decode" });
});
