import Link from "next/link";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Playground } from "./playground";

export function Hero() {
	return (
		<section className="landing-container pt-14 text-center sm:pt-20">
			<h1 className="display text-[clamp(2.75rem,8vw,4.75rem)] leading-[1]">
				Write it in Go, <br />
				call it in TypeScript
			</h1>
			<p className="mx-auto mt-6 max-w-[34em] text-lg leading-relaxed text-pretty text-muted-foreground">
				Morph turns a Go function into a Next.js API route and a typed TypeScript function. You save the file. Morph
				writes the code in between.
			</p>
			<div className="mt-8 flex flex-wrap justify-center gap-2.5">
				<Link href="/docs/quick-start" className={cn(buttonVariants(), "h-11 px-5 text-[0.9375rem]")}>
					Get started
				</Link>
				<a href="#how-it-works" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-5 text-[0.9375rem]")}>
					See how it works
				</a>
			</div>
			<p className="mt-4 text-sm text-muted-foreground">
				Early release. Runs on Next.js 16.5 with its experimental Go routes.
			</p>
			<Playground />
		</section>
	);
}
