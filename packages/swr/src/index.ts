import type { Operation } from "@morphtools/core";

type ReadKey = ReturnType<Operation<void, unknown, "GET">["readKey"]>;
type WriteKey = ReturnType<Operation<void, unknown, "POST">["writeKey"]>;

type Read<I, O> = {
	swr(input: I): readonly [ReadKey, (key: ReadKey) => Promise<O>];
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
					swr(input: I) {
						return [op.readKey(input), () => op(input)] as const;
					},
				}
			: {
					swrMutation() {
						return [op.writeKey(), (_key: WriteKey, { arg }: { arg: I }) => op(arg)] as const;
					},
				};
	return Object.assign(op.bind(undefined), op, method);
}
