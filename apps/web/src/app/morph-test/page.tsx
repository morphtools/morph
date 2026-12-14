import { isMorphError } from "@morphtools/core";
import { dehydrate, QueryClient } from "@tanstack/react-query";
import { connection } from "next/server";
import { createServerApi } from "@/morph/server";
import { PostFixture } from "./post-fixture";
import { fixtureOrigin, serverApi } from "./server";

export default async function Page({ searchParams }: PageProps<"/morph-test">) {
	await connection();
	if ((await searchParams).anonymous === "1") {
		const anonymous = createServerApi({ origin: fixtureOrigin() });
		try {
			await anonymous.posts.byId({ id: "p1" });
		} catch (error) {
			if (isMorphError(error) && error.status === 401) return <p>Unauthenticated</p>;
			throw error;
		}
		throw new Error("Unexpected authenticated read");
	}
	const api = await serverApi();
	const cache = new QueryClient();
	const post = await cache.fetchQuery(api.posts.byId.queryOptions({ id: "p1" }, { staleTime: 30_000 }));
	return <PostFixture key={post.viewer} state={dehydrate(cache)} />;
}
