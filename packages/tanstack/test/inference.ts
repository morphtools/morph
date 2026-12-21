import type { InputOf, Operation, OutputOf } from "@morphtools/core";
import {
	QueryClient,
	useIsFetching,
	useMutation,
	usePrefetchQuery,
	useQueries,
	useQuery,
	useSuspenseQueries,
	useSuspenseQuery,
} from "@tanstack/react-query";
import { tanstack } from "../src/index.ts";

type Equal<A, B> = (<T>() => T extends A ? 1 : 2) extends <T>() => T extends B ? 1 : 2 ? true : false;
declare function check<_T extends true>(): void;

type Post = { id: string; title: string };
type Lookup = { id: string; locale?: string };
declare const read: Operation<Lookup, Post, "GET">;
declare const write: Operation<Post, Post, "PATCH">;
declare const hello: Operation<void, string, "GET">;
declare const find: Operation<Lookup, Post | null, "GET">;
declare const reset: Operation<void, string, "DELETE">;

const byId = tanstack(read);
const rename = tanstack(write);
const greeting = tanstack(hello);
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

const cache = new QueryClient();
const key = byId.queryKey(id);
const cached = cache.getQueryData(key);
check<Equal<typeof cached, Post | undefined>>();
const options = byId.queryOptions(id, { staleTime: 123, select: (post) => post.title });
const selected = useQuery(options);
check<Equal<typeof selected.data, string | undefined>>();
const original = cache.getQueryData(options.queryKey);
check<Equal<typeof original, Post | undefined>>();
const seeded = useQuery(byId.queryOptions(id, { initialData: input, select: (post) => post.title }));
check<Equal<typeof seeded.data, string>>();
cache.prefetchQuery(byId.queryOptions(id));
const mutation = useMutation(
	rename.mutationOptions({
		onMutate(variables) {
			return variables.title;
		},
		onSuccess(saved, variables, previous) {
			check<Equal<typeof saved, Post>>();
			check<Equal<typeof variables, Post>>();
			check<Equal<typeof previous, string>>();
			cache.setQueryData(key, saved);
		},
		onError(error) {
			if (rename.isValidationError(error)) check<Equal<typeof error.field, "id" | "title">>();
		},
	})
);
const saved = mutation.mutateAsync(input);
check<Equal<typeof saved, Promise<Post>>>();
greeting.queryKey();
greeting.queryOptions();
const length = useQuery(greeting.queryOptions({ staleTime: 123, select: (value) => value.length }));
check<Equal<typeof length.data, number | undefined>>();
useMutation(tanstack(reset).mutationOptions()).mutate();
declare const chosen: string | undefined;
const maybe = useQuery(byId.queryOptions({ id: chosen ?? "" }, { enabled: !!chosen }));
check<Equal<typeof maybe.data, Post | undefined>>();
const [first, title] = useQueries({
	queries: [byId.queryOptions(id), byId.queryOptions(id, { select: (post) => post.title })],
});
check<Equal<typeof first.data, Post | undefined>>();
check<Equal<typeof title.data, string | undefined>>();
const [post, text] = useSuspenseQueries({ queries: [byId.queryOptions(id), greeting.queryOptions()] });
check<Equal<typeof post.data, Post>>();
check<Equal<typeof text.data, string>>();
const suspended = useSuspenseQuery(byId.queryOptions(id));
check<Equal<typeof suspended.data, Post>>();
// A route can return null, which is not the same as data that is not there yet.
const lookup = tanstack(find);
const found = useQuery(lookup.queryOptions(id));
check<Equal<typeof found.data, Post | null | undefined>>();
const settled = useSuspenseQuery(lookup.queryOptions(id));
check<Equal<typeof settled.data, Post | null>>();
const stored = cache.getQueryData(lookup.queryKey(id));
check<Equal<typeof stored, Post | null | undefined>>();
// @ts-expect-error The result can be null
if (found.data !== undefined) found.data.title satisfies string;
usePrefetchQuery(byId.queryOptions(id));
usePrefetchQuery(greeting.queryOptions());
const every = byId.queryFilter();
check<Equal<typeof every.queryKey, ReturnType<typeof read.readKeyPrefix>>>();
cache.invalidateQueries(every);
cache.invalidateQueries({ ...every, refetchType: "all" });
cache.refetchQueries(every);
cache.cancelQueries(every);
cache.removeQueries(every);
cache.resetQueries(every);
cache.setQueriesData<Post>(every, (post) => post && { ...post, title: "Draft" });
useIsFetching(greeting.queryFilter());
// @ts-expect-error The filter takes no input
byId.queryFilter(id);
// @ts-expect-error Writes have no query filter
rename.queryFilter();
// @ts-expect-error Missing input
byId.queryOptions();
// @ts-expect-error Missing ID
byId.queryKey({});
// @ts-expect-error Invalid cache data
cache.setQueryData(key, id);
// @ts-expect-error Reads have no mutations
byId.mutationOptions();
// @ts-expect-error Writes have no queries
rename.queryOptions(input);
// @ts-expect-error Invalid title
mutation.mutate({ ...id, title: 1 });
// @ts-expect-error Morph owns the key
byId.queryOptions(id, { queryKey: ["other"] });
// @ts-expect-error Morph owns the fetch function
byId.queryOptions(id, { queryFn: async () => input });
// @ts-expect-error Morph owns the mutation function
rename.mutationOptions({ mutationFn: async () => input });
// @ts-expect-error Morph owns the mutation key
rename.mutationOptions({ mutationKey: ["other"] });
