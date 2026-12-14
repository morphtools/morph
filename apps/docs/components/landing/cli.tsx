import Link from "next/link";
import type { ReactNode } from "react";

const steps = [
	{ title: "Find the function", detail: <code>go tool morph routes --json</code> },
	{ title: "Edit the Go file", detail: "Plain Go, one function per file." },
	{ title: "Write the bindings", detail: <code>go tool morph generate --json</code> },
	{ title: "Prove it is done", detail: <code>go tool morph check --json</code> },
];

export function Cli() {
	return (
		<section className="dark bg-band mt-28 py-20 text-foreground sm:mt-[9.5rem] sm:py-28">
			<div className="landing-container">
				<h2 className="display text-4xl sm:text-[3.25rem]">
					One CLI, for you <br />
					and your agent.
				</h2>
				<p className="lede">
					You read plain text. Your agent adds <code>--json</code> and reads data: every route with its types, and every
					error with a code and a fix. Errors in your code also give the exact line. No server has to run.
				</p>
				<div className="mt-12 grid gap-5 sm:mt-14 lg:grid-cols-2">
					<Transcript title="You" command="go tool morph routes" className="rounded-[2rem]">
						{["GET  ", "PATCH"].map((method, index) => (
							<span key={method} className="block ps-[3ch] -indent-[3ch] sm:ps-[7ch] sm:-indent-[7ch]">
								<span className="text-go-ink">{method}</span>
								{index === 0
									? "  /api/posts/[id]  api.posts.byId  src/app/api/posts/[id]/byId.go:21"
									: "  /api/posts/[id]  api.posts.rename  src/app/api/posts/[id]/rename.go:23"}
							</span>
						))}
					</Transcript>
					<Transcript title="Your agent" command="go tool morph routes --json" className="rounded-[5px]">
						{"{ "}
						<Key name="version" />
						1, <Key name="operations" />
						{"[{\n    "}
						<Key name="source" />
						<Value>src/app/api/posts/[id]/byId.go</Value>
						{", "}
						<Key name="line" />
						{"21,\n    "}
						<Key name="name" />
						<Value>posts.byId</Value>
						{",\n    "}
						<Key name="method" />
						<Value>GET</Value>
						{", "}
						<Key name="path" />
						<Value>/api/posts/[id]</Value>
						{", ..."}
					</Transcript>
				</div>
				<ol className="mt-12 grid gap-x-7 gap-y-8 sm:mt-14 sm:grid-cols-2 lg:grid-cols-4">
					{steps.map(({ title, detail }, index) => (
						<li key={title} className="text-[0.9375rem] text-muted-foreground [&_code]:text-[0.8125rem]">
							<span className="mb-1 block font-medium text-foreground">{index + 1}</span>
							<span className="mb-1 block text-[1.0625rem] font-medium text-foreground">{title}</span>
							{detail}
						</li>
					))}
				</ol>
				<p className="mt-12 max-w-[38em] text-muted-foreground">
					These docs work for agents too. Add <code>.md</code> to any page URL, or start from{" "}
					<Link href="/llms.txt" prefetch={false} className="landing-link">
						llms.txt
					</Link>
					.{" "}
					<Link href="/docs/ai-agents" className="landing-link">
						Set up your agent
					</Link>
				</p>
			</div>
		</section>
	);
}

function Transcript({
	title,
	command,
	className,
	children,
}: {
	title: string;
	command: string;
	className: string;
	children: ReactNode;
}) {
	return (
		<figure className={`bg-band-card min-w-0 px-6 pt-5 pb-6 ${className}`}>
			<figcaption className="mb-3 text-[0.9375rem] font-medium">{title}</figcaption>
			<pre
				tabIndex={0}
				className="font-mono text-[0.8125rem] leading-[1.75] [overflow-wrap:anywhere] whitespace-pre-wrap text-foreground/85"
			>
				<span className="text-muted-foreground select-none">$ </span>
				{command}
				{"\n\n"}
				{children}
			</pre>
		</figure>
	);
}

function Key({ name }: { name: string }) {
	return `"${name}": `;
}

function Value({ children }: { children: string }) {
	return <span className="text-ts-ink">"{children}"</span>;
}
