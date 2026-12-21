import type { InputOf, Operation, OutputOf } from "@morphtools/core";
import useSWR, { useSWRConfig } from "swr";
import useSWRMutation from "swr/mutation";
import { swr } from "../src/index.ts";

type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends <T>() => T extends B ? 1 : 2 ? true : false;
declare function check<_T extends true>(): void;

type Post = { id: string; title: string };
type Lookup = { id: string; locale?: string };
declare const read: Operation<Lookup, Post, "GET">;
declare const write: Operation<Post, Post, "PATCH">;
declare const hello: Operation<void, string, "GET">;
declare const find: Operation<Lookup, Post | null, "GET">;
declare const reset: Operation<void, string, "DELETE">;

const byId = swr(read);
const rename = swr(write);
const greeting = swr(hello);
const id = { id: "p1" };
const input = { ...id, title: "Draft" };
check<Equal<InputOf<typeof byId>, Lookup>>();
check<Equal<OutputOf<typeof rename>, Post>>();
check<Equal<typeof rename.method, "PATCH">>();
check<Equal<InputOf<typeof greeting>, void>>();
byId({ ...id, locale: "it" });
rename(input);
greeting();
greeting(undefined, { signal: new AbortController().signal });
rename.inputSchema.safeParse(input);
// @ts-expect-error Missing ID
byId({});
// @ts-expect-error Invalid title
rename({ ...id, title: 1 });
declare const failure: unknown;
if (rename.isValidationError(failure)) {
	check<Equal<typeof failure.field, "id" | "title">>();
	// @ts-expect-error Unknown field
	const field: "locale" = failure.field;
	void field;
}

const result = useSWR(...byId.swr(id));
check<Equal<typeof result.data, Post | undefined>>();
const mutation = useSWRMutation(...rename.swrMutation());
const saved = mutation.trigger(input);
check<Equal<typeof saved, Promise<Post>>>();
check<Equal<typeof mutation.data, Post | undefined>>();
useSWR(...byId.swr(id), { fallbackData: input, revalidateOnMount: false });
useSWRMutation(...rename.swrMutation(), {
	onSuccess(data) {
		check<Equal<typeof data, Post>>();
	},
});
useSWR(...greeting.swr());
declare const selected: string | undefined;
const maybe = useSWR(...byId.swr(selected ? { id: selected } : null));
check<Equal<typeof maybe.data, Post | undefined>>();
const [nullable] = byId.swr(selected ? { id: selected } : null);
check<Equal<typeof nullable, ReturnType<typeof read.readKey> | null>>();
const [always] = byId.swr(id);
check<Equal<typeof always, ReturnType<typeof read.readKey>>>();
// A route can return null, which is not the same as data that is not there yet.
const found = useSWR(...swr(find).swr(id));
check<Equal<typeof found.data, Post | null | undefined>>();
check<Equal<OutputOf<typeof find>, Post | null>>();
// @ts-expect-error The result can be null
if (found.data !== undefined) found.data.title satisfies string;
useSWR(...greeting.swr(null));
useSWRMutation(...swr(reset).swrMutation()).trigger();
const { mutate } = useSWRConfig();
mutate(byId.swrFilter());
mutate(greeting.swrFilter(), undefined, { revalidate: true });
// @ts-expect-error The filter takes no input
byId.swrFilter(id);
// @ts-expect-error Writes have no filter
rename.swrFilter();
// @ts-expect-error Missing ID
byId.swr({});
// @ts-expect-error Reads have no mutation fetcher
byId.swrMutation();
// @ts-expect-error Writes have no read fetcher
rename.swr(input);
// @ts-expect-error Missing variables
mutation.trigger();
// @ts-expect-error Invalid title
mutation.trigger({ ...id, title: 1 });
// @ts-expect-error Invalid cache value
result.mutate(id);
