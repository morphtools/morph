import Link from "next/link";
import { buttonVariants } from "@/components/ui/button";
import { site } from "@/lib/site";
import { cn } from "@/lib/utils";
import { AgentPromptButton } from "./agent-prompt";
import { InstallCommand } from "./install-command";
import { Playground } from "./playground";

export function Hero() {
	return (
		<section className="landing-container pt-10 text-center sm:pt-12">
			<Link
				href="/docs/limits#status"
				className="mb-5 inline-flex items-center gap-2 rounded-full border border-border px-3 py-1 text-[0.8125rem] text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
			>
				<span className="font-medium text-foreground">Beta</span>
				The API can change before 1.0
			</Link>
			<h1 className="display text-[clamp(2.75rem,8vw,4rem)] leading-[1]">
				Write it in Go, <br />
				call it in TypeScript
			</h1>
			<p className="mx-auto mt-5 max-w-[34em] text-lg leading-relaxed text-pretty text-muted-foreground">
				Morph turns a Go function into a Next.js API route and a typed TypeScript function. You save the file. Morph
				writes the code in between.
			</p>
			<div className="relative mt-7 flex flex-wrap justify-center gap-2.5">
				<Link href="/docs/quick-start" className={cn(buttonVariants(), "h-11 px-5 text-[0.9375rem]")}>
					Get started
				</Link>
				<AgentPromptButton className="h-11 px-5 text-[0.9375rem]" />
			</div>
			<InstallCommand className="mt-4" />
			<p className="mt-2.5 text-[0.8125rem] text-muted-foreground">
				Requires Next.js {site.minNext} or later, with experimental Go routes
			</p>
			<Playground />
		</section>
	);
}
