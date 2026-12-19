import { Heart, Mail } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { Benchmarks } from "@/components/landing/benchmarks";
import { Cli } from "@/components/landing/cli";
import { Hero } from "@/components/landing/hero";
import { HowItWorks } from "@/components/landing/how-it-works";
import { Terminal } from "@/components/landing/pane";
import { Sponsors } from "@/components/landing/sponsors";
import { Usage } from "@/components/landing/usage";
import { Logo } from "@/components/logo";
import { buttonVariants } from "@/components/ui/button";
import { authorLd, JsonLd, sharedOpenGraph, websiteLd } from "@/lib/metadata";
import { site } from "@/lib/site";
import { cn } from "@/lib/utils";
import "./landing.css";

export const metadata: Metadata = {
	alternates: { canonical: "/" },
	openGraph: { ...sharedOpenGraph, type: "website", url: "/" },
};

const structuredData = {
	"@graph": [
		websiteLd,
		{
			"@type": "SoftwareSourceCode",
			"name": site.name,
			"description": site.description,
			"url": site.url,
			"codeRepository": site.github,
			"programmingLanguage": ["Go", "TypeScript"],
			"runtimePlatform": "Next.js",
			"license": "https://opensource.org/licenses/MIT",
			"author": authorLd,
		},
	],
};

const facts = [
	{
		title: "Request parsing",
		text: "The path, the query and the JSON body arrive in one Go struct. Bad input is rejected before your function runs.",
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

/** The page is static, so the year is the year of the last build. */
const year = new Date().getFullYear();

export default function HomePage() {
	return (
		<>
			<JsonLd data={structuredData} />
			<Hero />
			<HowItWorks />
			<Cli />
			<Usage />
			<Benchmarks />

			<section className="landing-container landing-section">
				<h2 className="display text-4xl sm:text-[3.25rem]">What you stop writing</h2>
				<dl className="mt-12 grid gap-x-12 gap-y-10 sm:mt-14 sm:grid-cols-2 lg:grid-cols-3">
					{facts.map(({ title, text }) => (
						<div key={title}>
							<dt className="text-lg font-semibold tracking-tight">{title}</dt>
							<dd className="mt-2 text-pretty text-muted-foreground">{text}</dd>
						</div>
					))}
				</dl>
			</section>

			<section className="landing-container landing-section grid items-center gap-x-[4.5rem] gap-y-10 pb-28 sm:pb-36 lg:grid-cols-2">
				<div>
					<h2 className="display text-4xl sm:text-[3.25rem]">Start with one route</h2>
					<p className="lede">
						Three commands in your Next.js app: set up Morph, add a Go route, start the watcher. Then call the route
						from React, with types.
					</p>
					<div className="mt-8 flex flex-wrap gap-2.5">
						<Link href="/docs/quick-start" className={cn(buttonVariants(), "h-11 px-5 text-[0.9375rem]")}>
							Read the quick start
						</Link>
						<Link
							href="/docs/ai-agents"
							className={cn(buttonVariants({ variant: "outline" }), "h-11 px-5 text-[0.9375rem]")}
						>
							Set up your agent
						</Link>
					</div>
				</div>
				<Terminal
					className="rounded-[2rem_5px_5px_2rem] px-7 py-6 sm:text-[0.9375rem]"
					text={"$ npx @morphtools/core@latest init\n$ npx morph add GET '/posts/[id]'\n$ npm run dev"}
				/>
			</section>

			<Sponsors />

			<footer className="border-t text-sm text-muted-foreground">
				<div className="landing-container flex flex-wrap items-center gap-x-6 gap-y-3 py-8 [&_a]:hover:text-foreground">
					<p className="me-auto flex items-center gap-2.5">
						<Logo className="w-6 text-foreground" />
						<span>
							&copy; {year} {site.author}.{" "}
							<a href={`${site.github}/blob/main/LICENSE`} className="underline underline-offset-4">
								MIT License
							</a>
						</span>
					</p>
					<Link href="/docs">Docs</Link>
					<Link href="/llms.txt" prefetch={false}>
						llms.txt
					</Link>
					<a href={site.github}>GitHub</a>
					<a href={site.sponsors} className="inline-flex items-center gap-1.5">
						<Heart className="size-3.5 fill-current text-pink-500" aria-hidden="true" />
						Sponsor
					</a>
					<a href={`mailto:${site.email}`} aria-label={`Email ${site.email}`} title={site.email}>
						<Mail className="size-4.5" aria-hidden="true" />
					</a>
				</div>
			</footer>
		</>
	);
}
