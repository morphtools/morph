import type { Metadata } from "next";
import Link from "next/link";
import { Benchmarks } from "@/components/landing/benchmarks";
import { Cli } from "@/components/landing/cli";
import { Hero } from "@/components/landing/hero";
import { Terminal } from "@/components/landing/pane";
import { Usage } from "@/components/landing/usage";
import { Watcher } from "@/components/landing/watcher";
import { buttonVariants } from "@/components/ui/button";
import { site } from "@/lib/site";
import { cn } from "@/lib/utils";
import "./landing.css";

export const metadata: Metadata = { alternates: { canonical: "/" } };

const facts = [
	{
		title: "Request parsing",
		text: "The path, the query and the JSON body arrive in one Go struct. Bad input gets a 400 before your function runs.",
	},
	{
		title: "Fetch wrappers",
		text: "Morph fills in the URL, the method and the body. It checks each response before your code sees it.",
	},
	{
		title: "Duplicate types",
		text: "Go structs are the only source. Change one, and TypeScript shows every call that no longer fits.",
	},
	{
		title: "Form errors by hand",
		text: "Return morph.Invalid with a field name. The browser gets a typed error that knows its field.",
	},
	{
		title: "A second server",
		text: "Go runs inside your Next.js app. You keep one repository, one dev command and one build.",
	},
	{
		title: "Glue you cannot read",
		text: "The generated files are plain Go and TypeScript in your repository. Open them, review them, commit them.",
	},
];

export default function HomePage() {
	return (
		<>
			<Hero />
			<Watcher />
			<Cli />
			<Usage />
			<Benchmarks />

			<section className="landing-container landing-section">
				<h2 className="display text-4xl sm:text-[3.25rem]">What you stop writing.</h2>
				<dl className="mt-12 grid gap-x-12 gap-y-10 sm:mt-14 sm:grid-cols-2 lg:grid-cols-3">
					{facts.map(({ title, text }) => (
						<div key={title}>
							<dt className="text-lg font-semibold tracking-tight">{title}</dt>
							<dd className="mt-2 text-pretty text-muted-foreground">{text}</dd>
						</div>
					))}
				</dl>
			</section>

			<section className="landing-container landing-section pb-28 sm:pb-36">
				<h2 className="display text-4xl sm:text-[3.25rem]">Start with one route.</h2>
				<Terminal
					className="mt-10 rounded-[2rem_5px_5px_2rem] px-7 py-6 sm:text-[0.9375rem]"
					text={"$ go tool morph init\n$ go tool morph add GET '/posts/[id]'\n$ go tool morph dev"}
				/>
				<Link href="/docs/quick-start" className={cn(buttonVariants(), "mt-7 h-11 px-5 text-[0.9375rem]")}>
					Read the quick start
				</Link>
			</section>

			<footer className="border-t text-sm text-muted-foreground">
				<div className="landing-container flex flex-wrap gap-x-6 gap-y-3 py-8 [&_a]:hover:text-foreground">
					<span className="me-auto">{site.name}</span>
					<Link href="/docs">Docs</Link>
					<Link href="/llms.txt" prefetch={false}>
						llms.txt
					</Link>
					<a href={site.github}>GitHub</a>
					<a href={`mailto:${site.email}`}>{site.email}</a>
				</div>
			</footer>
		</>
	);
}
