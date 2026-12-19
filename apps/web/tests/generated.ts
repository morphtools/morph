import { api, type InputOf, type OutputOf, type PostsByIdInput, type PostsRenameInput } from "@/morph";
import { createServerApi } from "@/morph/server";
import { api as swr } from "@/morph/swr";
import { api as query } from "@/morph/tanstack";

type Read = InputOf<typeof api.posts.byId>;
type Post = OutputOf<typeof api.posts.rename>;

// Compile only. Exercise the actual generated modules without sending a request.
export function checkBindings(error: unknown, input: Read, post: Post) {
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
	const docs: Promise<{ slug: string[] | null; joined: string; lang: string | null }> = api.docs.bySlug({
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
	const numbers: [number, number, number[] | null] = [post.views, post.score, post.revisions];
	return { saved, read, options, write, every, matches, docs, guides, topic, numbers };
}
