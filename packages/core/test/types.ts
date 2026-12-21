import {
	operation,
	isMorphError,
	MorphError,
	type Descriptor,
	type InputOf,
	type Issue,
	type JsonValue,
	type MorphFailure,
	type OutputOf,
	type Operation,
} from "@morphtools/core";
import type { StandardSchemaV1 } from "@standard-schema/spec";

// The generator writes optional input properties as `?: T | undefined`.
type Input = { id: string; title?: string | undefined };
type Post = { id: bigint; count: number; ratios: number[]; at: Date };
const update = operation<Input, Post, "PATCH">({
	contractVersion: 1,
	name: "posts.update",
	method: "PATCH",
	path: "/api/posts/[id]",
	input: {
		kind: "struct",
		fields: [
			{ name: "id", source: "path", type: { kind: "string" } },
			{ name: "title", source: "json", optional: true, type: { kind: "string" } },
		],
	},
	output: {
		kind: "struct",
		fields: [
			{ name: "id", source: "json", type: { kind: "int64", codec: "bigint", text: true } },
			{ name: "count", source: "json", type: { kind: "uint64" } },
			{ name: "ratios", source: "json", type: { kind: "slice", elem: { kind: "float32" } } },
			{ name: "at", source: "json", type: { kind: "time", codec: "date" } },
		],
	},
});
const hello = operation<void, string, "GET">({
	contractVersion: 1,
	name: "hello",
	method: "GET",
	path: "/api/hello",
	output: { kind: "string" },
});
// [...slug] is a required list of segments and [[...slug]] an optional one.
type Page = { slug: Array<string>; lang?: string | undefined };
type Files = { path?: Array<string> | undefined };
const segments: Descriptor = { kind: "slice", elem: { kind: "string" } };
const page = operation<Page, string, "GET">({
	contractVersion: 1,
	name: "docs.page",
	method: "GET",
	path: "/api/docs/[...slug]",
	input: {
		kind: "struct",
		fields: [
			{ name: "slug", source: "path", type: segments },
			{ name: "lang", source: "query", optional: true, type: { kind: "string" } },
		],
	},
	output: { kind: "string" },
});
const files = operation<Files, string, "GET">({
	contractVersion: 1,
	name: "files.list",
	method: "GET",
	path: "/api/files/[[...path]]",
	input: { kind: "struct", fields: [{ name: "path", source: "path", optional: true, type: segments }] },
	output: { kind: "string" },
});
// Next.js sends a URL with one item to a [name] route next to the catch-all, so the generator
// writes a list of two or more items, or none for [[...slug]].
type Mixed = { slug: [string, string, ...string[]] };
type MixedFiles = { path?: [] | [string, string, ...string[]] | undefined };
const mixed = operation<Mixed, string, "GET">({
	contractVersion: 1,
	name: "mixed.bySlug",
	method: "GET",
	path: "/api/mixed/[...slug]",
	competitors: ["/api/mixed/[id]"],
	input: { kind: "struct", fields: [{ name: "slug", source: "path", type: segments }] },
	output: { kind: "string" },
});
const mixedFiles = operation<MixedFiles, string, "GET">({
	contractVersion: 1,
	name: "mixed.files",
	method: "GET",
	path: "/api/mixed/[[...path]]",
	competitors: ["/api/mixed/[id]"],
	input: { kind: "struct", fields: [{ name: "path", source: "path", optional: true, type: segments }] },
	output: { kind: "string" },
});
// An optional JSON or query list is `?: Array<T> | undefined`, never null.
type Bookmark = { url: string; tags?: Array<string> | undefined; ids?: Array<number> | undefined };
const create = operation<Bookmark, string, "POST">({
	contractVersion: 1,
	name: "bookmarks.create",
	method: "POST",
	path: "/api/bookmarks",
	input: {
		kind: "struct",
		fields: [
			{ name: "url", source: "json", type: { kind: "string" } },
			{ name: "tags", source: "json", optional: true, type: { kind: "slice", elem: { kind: "string" } } },
			{ name: "ids", source: "query", optional: true, type: { kind: "slice", elem: { kind: "int64" } } },
		],
	},
	output: { kind: "string" },
});
// Maps, bytes, unchecked JSON, a recursive model and a nullable result, as the generator writes them.
type Status = "draft" | "published";
type Comment = { text: string; replies: Array<Comment>; parent?: Comment | undefined };
type Upload = {
	counts: { [key: string]: number };
	byStatus: { [K in Status]?: string | undefined };
	data: Uint8Array<ArrayBuffer>;
	text: string;
	meta?: JsonValue | undefined;
	comment: Comment;
};
const CommentDescriptor: Descriptor = {
	kind: "struct",
	fields: [
		{ name: "text", source: "json", type: { kind: "string" } },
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
const upload = operation<Upload, Comment | null, "POST">({
	contractVersion: 1,
	name: "uploads.create",
	method: "POST",
	path: "/api/uploads",
	input: {
		kind: "struct",
		fields: [
			{ name: "counts", source: "json", type: { kind: "map", key: { kind: "int64" }, elem: { kind: "int32" } } },
			{
				name: "byStatus",
				source: "json",
				type: { kind: "map", key: { kind: "enum", values: ["draft", "published"] }, elem: { kind: "string" } },
			},
			{ name: "data", source: "json", type: { kind: "bytes" } },
			{ name: "text", source: "json", type: { kind: "bytes", codec: "base64" } },
			{ name: "meta", source: "json", optional: true, type: { kind: "json" } },
			{ name: "comment", source: "json", type: CommentDescriptor },
		],
	},
	output: { ...CommentDescriptor, nullable: true },
});
type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends <T>() => T extends B ? 1 : 2 ? true : false;
type Assert<T extends true> = T;
update.inputSchema satisfies StandardSchemaV1<Input>;
update.outputSchema satisfies StandardSchemaV1<Post>;
hello.outputSchema satisfies StandardSchemaV1<string>;

export type Checks = [
	Assert<Equal<StandardSchemaV1.InferInput<typeof update.inputSchema>, Input>>,
	Assert<Equal<StandardSchemaV1.InferOutput<typeof update.inputSchema>, Input>>,
	Assert<Equal<StandardSchemaV1.InferInput<typeof update.outputSchema>, Post>>,
	Assert<Equal<StandardSchemaV1.InferOutput<typeof update.outputSchema>, Post>>,
	Assert<Equal<InputOf<typeof update>, Input>>,
	Assert<Equal<OutputOf<typeof update>, Post>>,
	Assert<Equal<InputOf<typeof hello>, void>>,
	Assert<Equal<ReturnType<typeof hello>, Promise<string>>>,
	Assert<Equal<typeof update.method, "PATCH">>,
	Assert<Equal<ReturnType<typeof update.writeKey>, readonly ["morph", "write", string]>>,
	Assert<Equal<ReturnType<typeof hello.readKey>, readonly ["morph", "read", string, string]>>,
	Assert<Equal<ReturnType<typeof hello.readKeyPrefix>, readonly ["morph", "read", string]>>,
	Assert<Equal<Extract<ReturnType<typeof update.inputSchema.safeParse>, { success: false }>["issues"], Issue[]>>,
	Assert<Equal<InputOf<typeof page>, Page>>,
	Assert<Equal<InputOf<typeof files>, Files>>,
	Assert<Equal<InputOf<typeof create>, Bookmark>>,
	Assert<Equal<InputOf<typeof upload>, Upload>>,
	Assert<Equal<OutputOf<typeof upload>, Comment | null>>,
	Assert<Equal<StandardSchemaV1.InferOutput<typeof upload.outputSchema>, Comment | null>>,
	Assert<Equal<JsonValue, string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue }>>,
];

const descriptor: Descriptor = { kind: "slice", elem: { kind: "string" } };
void descriptor;

export function check(value: unknown, signal: AbortSignal) {
	// @ts-expect-error generated clients must declare the descriptor version
	operation({ name: "old", method: "GET", path: "/api/old", output: { kind: "string" } });
	hello();
	hello.readKey();
	hello(undefined, { signal });
	update({ id: "p1" }, { signal });
	update({ id: "p1", title: undefined });
	update.inputSchema.safeParse(value).success satisfies boolean;
	// @ts-expect-error input required
	update();
	// @ts-expect-error missing id
	update({ title: "title" });
	// @ts-expect-error wrong title
	update({ id: "p1", title: 1 });
	// @ts-expect-error no payload
	hello({});
	// @ts-expect-error no schema
	hello.inputSchema.safeParse(value);
	// @ts-expect-error wrong method
	const read: Operation<Input, Post, "GET"> = update;
	void read;
	const result = update.inputSchema.safeParse(value);
	if (result.success) update(result.data);
	else result.issues.map((issue) => issue.path);
	if (isMorphError(value)) {
		value satisfies MorphFailure;
		value satisfies MorphError;
		if (value.kind === "http") value.status satisfies number;
		if (value.kind === "decode") value.status satisfies number;
		if (value.kind === "input") value.issues satisfies Issue[];
		// @ts-expect-error a transport error has no status
		if (value.kind === "transport") value.status satisfies number;
	}
	page({ slug: ["guides", "a/b"] });
	page({ slug: ["guides"], lang: undefined });
	page.readKey({ slug: [] });
	// @ts-expect-error a catch-all is a list
	page({ slug: "guides" });
	// @ts-expect-error the catch-all of [...slug] is required
	page({ lang: "en" });
	// @ts-expect-error not nullable
	page({ slug: null });
	mixed({ slug: ["a", "b"] });
	mixed({ slug: ["a", "b", "c"] });
	// @ts-expect-error one item goes to the route [id]
	mixed({ slug: ["a"] });
	// @ts-expect-error the catch-all of [...slug] is required
	mixed({ slug: [] });
	mixedFiles({});
	mixedFiles({ path: [] });
	mixedFiles({ path: ["a", "b"] });
	// @ts-expect-error one item goes to the route [id]
	mixedFiles({ path: ["a"] });
	files({});
	files({ path: undefined });
	files({ path: [] });
	// @ts-expect-error not nullable
	files({ path: null });
	create({ url: "u" });
	create({ url: "u", tags: undefined, ids: undefined });
	create({ url: "u", tags: [], ids: [1, 2] });
	// @ts-expect-error not nullable
	create({ url: "u", tags: null });
	// @ts-expect-error a list
	create({ url: "u", tags: "a,b" });
	const comment: Comment = { text: "a", replies: [{ text: "b", replies: [] }] };
	const file = { counts: { "1": 1 }, byStatus: {}, data: new Uint8Array(1), text: "AA==", comment };
	upload(file).then((saved) => {
		saved?.replies[0]?.text satisfies string | undefined;
		// @ts-expect-error the result can be null
		saved.text satisfies string;
	});
	upload({ ...file, byStatus: { draft: "a", published: undefined }, meta: null });
	upload({ ...file, meta: { a: [1, null, { b: true }] } });
	// @ts-expect-error not a Status
	upload({ ...file, byStatus: { other: "a" } });
	// @ts-expect-error wrong map value
	upload({ ...file, counts: { "1": "1" } });
	// @ts-expect-error not nullable
	upload({ ...file, counts: null });
	// @ts-expect-error a Map is not a plain object
	upload({ ...file, counts: new Map([["1", 1]]) });
	// @ts-expect-error base64 text needs morph:"base64"
	upload({ ...file, data: "AA==" });
	// @ts-expect-error a list of numbers is not a byte array
	upload({ ...file, data: [1] });
	// @ts-expect-error JSON has no bigint
	upload({ ...file, meta: { a: 1n } });
	// @ts-expect-error JSON has no Date
	upload({ ...file, meta: new Date() });
	// @ts-expect-error a reply has the type of a comment
	upload({ ...file, comment: { text: "a", replies: [{ text: 1, replies: [] }] } });
	if (page.isValidationError(value)) value.field satisfies "slug" | "lang";
	if (value instanceof MorphError) value.status satisfies number | undefined;
	if (update.isValidationError(value)) {
		value.field satisfies "id" | "title";
		// @ts-expect-error not narrowed to a single field
		value.field satisfies "id";
	}
}
