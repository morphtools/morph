import type { Operation } from "@morphtools/core";

type ReadKey = ReturnType<Operation<void, unknown, "GET">["readKey"]>;
type WriteKey = ReturnType<Operation<void, unknown, "POST">["writeKey"]>;

type Fetcher<O> = (key: ReadKey) => Promise<O>;
type Read<I, O> = {
	swr(input: I): readonly [ReadKey, Fetcher<O>];
	swr(input: I | null): readonly [ReadKey | null, Fetcher<O>];
	/** Matches the keys of every input, for the mutate function of useSWRConfig. */
	swrFilter(): (key: unknown) => boolean;
};

type Write<I, O> = {
	swrMutation(): readonly [WriteKey, (key: WriteKey, options: { readonly arg: I }) => Promise<O>];
};

export function swr<I, O, M extends string>(
	op: Operation<I, O, M>
): Operation<I, O, M> & (M extends "GET" ? Read<I, O> : Write<I, O>);
export function swr<I, O, M extends string>(op: Operation<I, O, M>): Operation<I, O, M> {
	const method =
		op.method === "GET"
			? {
					// A null input gives a null key, so SWR does not fetch. The key never throws:
					// invalid input fails in the fetcher instead.
					swr(input: I | null) {
						return [input === null ? null : op.readKey(input), () => op(input as I)] as const;
					},
					swrFilter() {
						const prefix = op.readKeyPrefix();
						return (key: unknown) => Array.isArray(key) && prefix.every((part, i) => key[i] === part);
					},
				}
			: {
					swrMutation() {
						return [op.writeKey(), (_key: WriteKey, { arg }: { arg: I }) => op(arg)] as const;
					},
				};
	return Object.assign(op.bind(undefined), op, method);
}
