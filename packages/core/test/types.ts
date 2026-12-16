import {
	operation,
	isMorphError,
	MorphError,
	type Descriptor,
	type InputOf,
	type Issue,
	type MorphFailure,
	type OutputOf,
	type Operation,
} from "@morphtools/core";
import type { StandardSchemaV1 } from "@standard-schema/spec";

// The generator writes optional input properties as `?: T | undefined`.
type Input = { id: string; title?: string | undefined };
type Post = { id: bigint; count: number; ratios: number[]; at: Date };
const update = operation<Input, Post, "PATCH">({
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
	name: "hello",
	method: "GET",
	path: "/api/hello",
	output: { kind: "string" },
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
	Assert<Equal<Extract<ReturnType<typeof update.inputSchema.safeParse>, { success: false }>["issues"], Issue[]>>,
];

const descriptor: Descriptor = { kind: "slice", elem: { kind: "string" } };
void descriptor;

export function check(value: unknown, signal: AbortSignal) {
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
	if (value instanceof MorphError) value.status satisfies number | undefined;
	if (update.isValidationError(value)) {
		value.field satisfies "id" | "title";
		// @ts-expect-error not narrowed to a single field
		value.field satisfies "id";
	}
}
