import type { Operation } from "@morphtools/core";
import type {
	DataTag,
	DefinedInitialDataOptions,
	QueryFunction,
	UseMutationOptions,
	UseQueryOptions,
} from "@tanstack/react-query";

type ReadKey = ReturnType<Operation<void, unknown, "GET">["readKey"]>;
type ReadKeyPrefix = ReturnType<Operation<void, unknown, "GET">["readKeyPrefix"]>;
type Key<O> = DataTag<ReadKey, O, Error>;
type Options<O, S> = Omit<UseQueryOptions<O, Error, S, ReadKey>, "queryKey" | "queryFn">;
type Defined<O, S> = Omit<DefinedInitialDataOptions<O, Error, S, ReadKey>, "queryKey" | "queryFn">;
type Query<O> = {
	queryKey: Key<O>;
	queryFn: QueryFunction<O, ReadKey>;
};

type Read<I, O> = {
	queryKey(input: I): Key<O>;
	/** Matches the queries of every input, for invalidateQueries, refetchQueries and the other filters. */
	queryFilter(): { queryKey: ReadKeyPrefix };
	queryOptions<S = O>(
		...args: [I] extends [void] ? [options: Defined<O, S>] : [input: I, options: Defined<O, S>]
	): Defined<O, S> & Query<O>;
	queryOptions<S = O>(
		...args: [I] extends [void] ? [options?: Options<O, S>] : [input: I, options?: Options<O, S>]
	): Options<O, S> & Query<O>;
};

type Mutation<I, O, C> = Omit<UseMutationOptions<O, Error, I, C>, "mutationKey" | "mutationFn">;
type Write<I, O> = {
	mutationOptions<C = unknown>(
		options?: Mutation<I, O, C>
	): Mutation<I, O, C> & {
		mutationKey: ReturnType<Operation<I, O, "POST">["writeKey"]>;
		mutationFn: (input: I) => Promise<O>;
	};
};

export function tanstack<I, O, M extends string>(
	op: Operation<I, O, M>
): Operation<I, O, M> & (M extends "GET" ? Read<I, O> : Write<I, O>);
export function tanstack<I, O, M extends string>(op: Operation<I, O, M>): Operation<I, O, M> {
	const methods =
		op.method === "GET"
			? {
					queryKey: op.readKey,
					queryFilter: () => ({ queryKey: op.readKeyPrefix() }),
					// The key never throws. Invalid input fails in queryFn, so `enabled: false` skips it.
					queryOptions(first?: I | Options<O, unknown>, second?: Options<O, unknown>) {
						const input = (op.inputSchema ? first : undefined) as I;
						const options = op.inputSchema ? second : first;
						return {
							...options,
							queryKey: op.readKey(input),
							queryFn: ({ signal }: { signal: AbortSignal }) => op(input, { signal }),
						};
					},
				}
			: {
					mutationOptions(options?: Mutation<I, O, unknown>) {
						return {
							...options,
							mutationKey: op.writeKey(),
							mutationFn: (input: I) => op(input),
						};
					},
				};
	return Object.assign(op.bind(undefined), op, methods);
}
