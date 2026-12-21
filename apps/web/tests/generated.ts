import type { JsonValue } from "@morphtools/core";
import {
	api,
	type InputOf,
	type KitItemsInput,
	type OutputOf,
	type PostsByIdInput,
	type PostsRenameInput,
	type Shape,
} from "@/morph";
import { createServerApi } from "@/morph/server";
import { api as swr } from "@/morph/swr";
import { api as query } from "@/morph/tanstack";

type Read = InputOf<typeof api.posts.byId>;
type Post = OutputOf<typeof api.posts.rename>;

// Compile only. Exercise the actual generated modules without sending a request.
export function checkBindings(error: unknown, input: Read, post: Post, shape: Shape) {
	const patch: PostsRenameInput = { id: input.id, title: post.title };
	const saved: Promise<Post> = api.posts.rename(patch);
	const server = createServerApi({ origin: "http://localhost" });
	const params: PostsByIdInput = input;
	const read: Promise<Post> = server.posts.byId(params);
	const options = query.posts.byId.queryOptions(input, { select: (data) => data.title });
	const [, write] = swr.posts.rename.swrMutation();
	// Filters that match the reads of every input.
	const every: readonly ["morph", "read", string] = query.posts.byId.queryFilter().queryKey;
	const matches: (key: unknown) => boolean = swr.posts.byId.swrFilter();
	if (api.posts.rename.isValidationError(error)) {
		const name: "id" | "title" = error.field;
		// @ts-expect-error Only public input fields can fail validation.
		const unknown: "viewer" = error.field;
		return { name, unknown };
	}
	// @ts-expect-error An ID is required.
	void api.posts.byId({});
	// @ts-expect-error A number is not a title.
	void server.posts.rename({ id: input.id, title: 3 });
	// @ts-expect-error Writes have no query options.
	query.posts.rename.queryOptions(input);
	// @ts-expect-error Reads have no mutation tuple.
	swr.posts.byId.swrMutation();
	// @ts-expect-error Writes have no query filter.
	query.posts.rename.queryFilter();
	// @ts-expect-error Writes have no key filter.
	swr.posts.rename.swrFilter();
	// @ts-expect-error Post timestamps default to strings.
	post.createdAt.getTime();
	// [...slug] needs a list of segments. [[...slug]] also works without one.
	const docs: Promise<{ slug: string[]; joined: string; lang: string | null }> = api.docs.bySlug({
		slug: ["guides", "a/b"],
	});
	const guides = [api.guides.bySlug({}), api.guides.bySlug({ slug: [] }), query.guides.bySlug.queryKey({})];
	// @ts-expect-error A catch-all is a list.
	void api.docs.bySlug({ slug: "guides" });
	// @ts-expect-error The catch-all of [...slug] is required.
	void server.docs.bySlug({ lang: "en" });
	// @ts-expect-error Next.js sends a guides URL with one segment to the [topic] route.
	void api.guides.bySlug({ slug: ["x"] });
	const topic: Promise<{ topic: string }> = api.guides.byTopic({ topic: "x" });
	const numbers: [number, number, number[]] = [post.views, post.score, post.revisions];
	return {
		saved,
		read,
		options,
		write,
		every,
		matches,
		docs,
		guides,
		topic,
		numbers,
		kit: checkKit(api.kit.items, shape),
	};
}

type Echoed = OutputOf<typeof api.kit.echo>;

// Compile only. Maps, bytes, raw JSON, recursion, text types, embedding and generics.
function checkKit(items: typeof api.kit.items, shape: Shape) {
	const echoed: Promise<Echoed> = api.kit.echo(shape);
	const counts: { [key: string]: number } = shape.counts;
	// Enum keys are optional, so a missing key is undefined.
	const open: number | undefined = shape.byStatus.open;
	const raw: JsonValue = shape.raw;
	const blob: Uint8Array<ArrayBuffer> = shape.blob;
	// morph:"base64" gives a string.
	const token: string = shape.token;
	const reply: string = shape.thread.replies[0]?.replies[0]?.text ?? shape.createdBy;
	const parent: string | null = shape.parent;
	const page: Promise<{ items: { id: string; title: string }[]; offset: number; limit: number } | null> = items({
		id: shape.id,
		tag: [shape.id],
	});
	const input: KitItemsInput = { id: shape.id, offset: 1 };
	// @ts-expect-error A number is not a count.
	const bad: { [key: string]: string } = shape.counts;
	// @ts-expect-error An unknown enum key is not a key of the map.
	const archived = shape.byStatus.archived;
	// @ts-expect-error A byte string is not Uint8Array.
	const text: Uint8Array = shape.token;
	// @ts-expect-error Bytes are not a string.
	const encoded: string = shape.blob;
	// @ts-expect-error An optional UUID is null, not undefined.
	const missing: string | undefined = shape.parent;
	// @ts-expect-error The output is null for an unknown ID.
	const known: Promise<{ offset: number }> = items({ id: shape.id });
	// @ts-expect-error A required map is never missing.
	void api.kit.echo({ ...shape, counts: undefined });
	// @ts-expect-error A UUID is a string.
	void api.kit.items({ id: 1 });
	// @ts-expect-error A query list holds strings.
	void api.kit.items({ id: shape.id, tag: [1] });
	// @ts-expect-error Paging fields are numbers.
	void api.kit.items({ id: shape.id, limit: "10" });
	// @ts-expect-error The embedded field is flattened, so createdBy sits on the shape.
	const audit = shape.audit;
	return {
		archived,
		audit,
		echoed,
		counts,
		open,
		raw,
		blob,
		token,
		reply,
		parent,
		page,
		input,
		bad,
		text,
		encoded,
		missing,
		known,
	};
}
