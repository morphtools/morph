import type { ReactNode } from "react";
import { FlowLine } from "./bridge";

const files = [
	{ file: "api/posts/[id]/route.go", kind: "go" },
	{ file: "api/posts/[id]/params.go", kind: "go" },
	{ file: "src/morph/operations.ts", kind: "ts" },
] as const;

export function HowItWorks() {
	return (
		<section id="how-it-works" className="landing-container landing-section scroll-mt-0">
			<div className="grid items-start gap-x-[4.5rem] gap-y-5 lg:grid-cols-2">
				<h2 className="display text-4xl sm:text-[3.25rem]">How it works</h2>
				<p className="lede mt-0!">
					<code>npm run dev</code> starts Next.js and watches your Go files. When you save, the route, the types and the
					client match your code again in about a second. There is nothing to register and no second terminal.
				</p>
			</div>

			<div className="relative mt-12 sm:mt-14">
				{/* The line runs behind the pictures, so it shows in the gaps between the steps. */}
				<FlowLine className="absolute inset-x-[16%] top-24 h-0.5 max-lg:hidden" />
				<ol className="relative grid gap-x-16 gap-y-12 lg:grid-cols-3">
					<Step number={1} title="You write" art={<GoArt />}>
						A Go function in <code>src/app/api/posts/[id]/byId.go</code>, with a <code>{"// morph:GET"}</code> comment
						on top. Plain Go, one function per file.
					</Step>
					<Step number={2} title="Morph writes" art={<FilesArt />}>
						The route that serves <code>GET /api/posts/[id]</code>, the params that give you <code>in.ID</code>, and{" "}
						<code>api.posts.byId</code>. Plain files you can read and commit.
					</Step>
					<Step number={3} title="You call" art={<TsArt />}>
						<code>api.posts.byId</code> with the types of your Go struct. Change the struct, and TypeScript shows every
						call that no longer fits.
					</Step>
				</ol>
			</div>
		</section>
	);
}

function Step({
	number,
	title,
	art,
	children,
}: {
	number: number;
	title: string;
	art: ReactNode;
	children: ReactNode;
}) {
	return (
		<li className="relative">
			<div className="flex h-48 items-center justify-center rounded-[5px] bg-muted px-6">{art}</div>
			<h3 className="mt-6 flex items-baseline gap-3 text-lg font-semibold tracking-tight">
				<span className="text-sm font-medium text-muted-foreground tabular-nums">{number}</span>
				{title}
			</h3>
			<p className="mt-2 ps-6 text-pretty text-muted-foreground">{children}</p>
		</li>
	);
}

function GoArt() {
	return (
		<pre className="border-go/40 rounded-[1.25rem] border bg-card px-5 py-4 font-mono text-xs leading-relaxed">
			<span className="text-go-ink">{"// morph:GET"}</span>
			{"\nfunc byId(r *http.Request,\n    in ByIdInput) (Post, error)"}
		</pre>
	);
}

function FilesArt() {
	return (
		<ul className="grid gap-2 font-mono text-xs">
			{files.map(({ file, kind }) => (
				<li
					key={file}
					className={
						kind === "go"
							? "flex items-center gap-2 rounded-full border bg-card px-3.5 py-1.5"
							: "border-ts/40 flex items-center gap-2 rounded-[4px] border bg-card px-3.5 py-1.5"
					}
				>
					<span className={kind === "go" ? "bg-go size-1.5 rounded-full" : "bg-ts size-1.5 rounded-[1px]"} />
					{file}
				</li>
			))}
		</ul>
	);
}

function TsArt() {
	return (
		<div className="font-mono text-xs">
			<pre className="border-ts/40 rounded-[4px] border bg-card px-4 py-3 leading-relaxed">
				{"const post = await\n  api.posts.byId({ id });\npost."}
			</pre>
			<ul className="ms-10 -mt-1 w-36 rounded-[4px] border bg-popover py-1 leading-relaxed">
				<li className="flex justify-between px-2.5">
					id<span className="text-ts-ink">string</span>
				</li>
				<li className="bg-ts-soft flex justify-between px-2.5">
					title<span className="text-ts-ink">string</span>
				</li>
			</ul>
		</div>
	);
}
