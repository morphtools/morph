"use client";

import { isMorphError } from "@morphtools/core";
import {
	type DehydratedState,
	HydrationBoundary,
	QueryClient,
	QueryClientProvider,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "@/morph/tanstack";
import { renamePost } from "./actions";

export function PostFixture({ state }: { state: DehydratedState }) {
	const [cache] = useState(() => new QueryClient());
	return (
		<QueryClientProvider client={cache}>
			<HydrationBoundary state={state}>
				<PostEditor />
			</HydrationBoundary>
		</QueryClientProvider>
	);
}

function PostEditor() {
	const cache = useQueryClient();
	const post = useQuery(api.posts.byId.queryOptions({ id: "p1" }, { staleTime: 30_000, retry: false }));
	const [error, setError] = useState("");

	async function save(form: FormData) {
		const title = form.get("title");
		if (typeof title !== "string") return;
		const result = await renamePost(title);
		if (!result.ok) {
			setError(result.message);
			return;
		}
		setError("");
		cache.setQueryData(api.posts.byId.queryKey({ id: result.post.id }), result.post);
	}

	if (!post.data) return <p>{post.error?.message ?? "Loading post"}</p>;
	return (
		<main>
			<h1>{post.data.title}</h1>
			<p data-viewer={post.data.viewer}>Signed in as {post.data.viewer}</p>
			<button type="button" onClick={() => void post.refetch()}>
				Reload
			</button>
			{isMorphError(post.error) && post.error.kind === "decode" && <p role="alert">Incompatible response</p>}
			<form action={save}>
				<label>
					Title <input name="title" defaultValue={post.data.title} />
				</label>
				<button type="submit">Rename</button>
				{error && <p role="alert">{error}</p>}
			</form>
		</main>
	);
}
