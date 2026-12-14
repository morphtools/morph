import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Code } from "./code";
import { Pane } from "./pane";

const examples = [
	{
		name: "Function",
		code: `import { api } from "@/morph";

async function save(id: string, title: string) {
  const post = await api.posts.rename({ id, title });
  return post.title;
}`,
	},
	{
		name: "TanStack Query",
		code: `"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/morph/tanstack";

export function PostTitle({ id }: { id: string }) {
  const post = useQuery(api.posts.byId.queryOptions({ id }));
  return <h1>{post.data?.title}</h1>;
}`,
	},
	{
		name: "SWR",
		code: `"use client";

import useSWR from "swr";
import { api } from "@/morph/swr";

export function PostTitle({ id }: { id: string }) {
  const post = useSWR(...api.posts.byId.swr({ id }));
  return <h1>{post.data?.title}</h1>;
}`,
	},
	{
		name: "Server Component",
		code: `import { connection } from "next/server";
import { createServerApi } from "@/morph/server";

export async function PostTitle({ id }: { id: string }) {
  await connection();
  const api = createServerApi({ origin: process.env.MORPH_ORIGIN! });
  const post = await api.posts.byId({ id });
  return <h1>{post.title}</h1>;
}`,
	},
];

export function Usage() {
	return (
		<section className="landing-container landing-section grid gap-x-14 gap-y-10 lg:grid-cols-[21rem_1fr]">
			<div>
				<h2 className="display text-4xl sm:text-[2.75rem]">Use it the way you fetch today.</h2>
				<p className="lede">
					Call it directly, or hand it to TanStack Query or SWR. Morph builds the cache key and the fetcher.
				</p>
			</div>
			<Tabs defaultValue="TanStack Query" className="min-w-0 gap-3.5">
				<div className="overflow-x-auto">
					<TabsList>
						{examples.map(({ name }) => (
							<TabsTrigger key={name} value={name}>
								{name}
							</TabsTrigger>
						))}
					</TabsList>
				</div>
				{examples.map(({ name, code }) => (
					<TabsContent key={name} value={name}>
						<Pane kind="ts" className="min-h-64">
							<Code lang="tsx" code={code} />
						</Pane>
					</TabsContent>
				))}
			</Tabs>
		</section>
	);
}
