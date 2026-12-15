import Link from "next/link";
import { markPath } from "@/components/logo";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Code } from "./code";
import { Pane } from "./pane";
import { Replay } from "./replay";

const goCode = `type Post struct {
	ID    string \`json:"id"\`
	Title string \`json:"title"\`
}

// morph:GET
func byId(r *http.Request, in ByIdInput) (Post, error) {
	return findPost(r.Context(), in.ID)
}`;

const tsCode = `import { api } from "@/morph";

const post = await api.posts.byId({ id: "p1" });

post.`;

const written = [
	{ file: "api/posts/[id]/route.go", does: "Serves GET /api/posts/[id]" },
	{ file: "src/morph/operations.ts", does: "Adds api.posts.byId" },
	{ file: "api/posts/[id]/params.go", does: "Gives your function in.ID" },
];

const columns = "grid lg:grid-cols-[1fr_10rem_1fr]";

export function Hero() {
	return (
		<section className="landing-container pt-14 sm:pt-[4.5rem]">
			<div className={columns}>
				<h1 className="display contents text-[clamp(3rem,13.5vw,5.25rem)] leading-[0.98] lg:text-[clamp(4rem,7vw,5.25rem)]">
					<span className="lg:col-start-1">
						Write it <br className="max-lg:hidden" />
						in Go.
					</span>{" "}
					<span className="lg:col-start-3">
						Call it in <br className="max-lg:hidden" />
						TypeScript.
					</span>
				</h1>
				<p className="mt-7 max-w-[31em] text-lg leading-relaxed text-pretty text-muted-foreground lg:col-start-1">
					Morph turns a Go function into a Next.js API route and a typed TypeScript function. You save the file. Morph
					writes the code in between.
				</p>
				<div className="mt-7 flex flex-col items-start gap-3.5 lg:col-start-3">
					<div className="flex flex-wrap gap-2.5">
						<Link href="/docs/quick-start" className={cn(buttonVariants(), "h-11 px-5 text-[0.9375rem]")}>
							Get started
						</Link>
						<a href="#watch" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-5 text-[0.9375rem]")}>
							See how it works
						</a>
					</div>
					<p className="text-sm text-muted-foreground">
						Early release. Runs on Next.js 16.5 with its experimental Go routes.
					</p>
				</div>
			</div>

			<Replay className="hero-stage mt-12 sm:mt-14">
				<div className={columns}>
					<Pane kind="go" title="You write" file="api/posts/[id]/byId.go" status="Saved">
						<Code lang="go" code={goCode} marks={{ 6: "type" }} />
					</Pane>
					<Bridge />
					<Pane kind="ts" title="You call" file="app/posts/post-title.tsx" status="Typed">
						<div className="relative flex-1">
							<Code lang="tsx" code={tsCode} marks={{ 3: "type", 5: "type" }} />
							<Completion />
						</div>
					</Pane>
				</div>
				<div className="mt-5 grid items-center gap-x-8 gap-y-4 rounded-[2rem_5px_5px_2rem] bg-muted px-6 py-5 text-sm lg:grid-cols-[auto_1fr]">
					<p className="font-medium lg:border-e lg:py-2 lg:pe-8">Morph writes</p>
					<ul className="grid gap-x-5 gap-y-3 sm:grid-cols-3">
						{written.map(({ file, does }) => (
							<li key={file} className="hero-file min-w-0 text-muted-foreground">
								<span className="block truncate font-mono text-[0.8125rem] text-foreground">{file}</span>
								{does}
							</li>
						))}
					</ul>
				</div>
			</Replay>
		</section>
	);
}

/**
 * The logo joins both panes. A band of color flows along the line from Go to TypeScript and crosses the logo
 * on its way: both layers share one size and one animation, so the band stays in step.
 */
function Bridge() {
	const mask = `url("data:image/svg+xml,${encodeURIComponent(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="4 22 88 52"><path d="${markPath}"/></svg>`
	)}") center / 5rem auto no-repeat`;
	return (
		<div className="relative flex items-center justify-center max-lg:h-32" aria-hidden="true">
			<div className="hero-line from-go to-ts absolute max-lg:inset-y-0 max-lg:w-px max-lg:bg-linear-to-b lg:inset-x-0 lg:h-px lg:bg-linear-to-r" />
			<div className="hero-flow absolute max-lg:inset-y-0 max-lg:w-0.5 lg:inset-x-0 lg:h-0.5" />
			<div className="relative bg-background p-1.5">
				<svg viewBox="4 22 88 52" className="w-20 fill-foreground/12">
					<path d={markPath} />
				</svg>
				<svg viewBox="4 22 88 52" className="hero-mark absolute inset-1.5 w-20 fill-foreground">
					<path d={markPath} />
				</svg>
			</div>
			<div className="hero-flow absolute inset-0" style={{ mask }} />
		</div>
	);
}

/** The fields an editor suggests after "post.", taken from the Go struct. */
function Completion() {
	return (
		<ul className="hero-completion mx-4 mb-6 w-60 rounded-[4px] border bg-popover py-1 font-mono text-[0.8125rem] leading-relaxed shadow-[0_0.75rem_2rem_-0.75rem_rgb(0_0_0/0.25)] sm:mx-6 lg:ms-16">
			{["id", "title"].map((field) => (
				<li key={field} className="last:bg-ts-soft flex justify-between px-3 py-0.5">
					{field}
					<span className="text-ts-ink">string</span>
				</li>
			))}
		</ul>
	);
}
