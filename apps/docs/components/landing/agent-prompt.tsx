"use client";

import { Check, Copy } from "lucide-react";
import { useRef, useState } from "react";
import { buttonVariants } from "@/components/ui/button";
import { site } from "@/lib/site";
import { cn } from "@/lib/utils";

/** A prompt for coding agents. It sends them to llms.txt, which lists the setup steps and the Markdown pages. */
export const agentPrompt = `Set up Morph (${site.url}) in this Next.js project. Read ${site.url}/llms.txt first and follow its setup steps.`;

type Status = "idle" | "copied" | "failed";

const notes: Record<Status, string> = {
	idle: "Click to copy, then paste it into Claude Code, Codex, or Cursor.",
	copied: "Copied. Paste it into Claude Code, Codex, or Cursor.",
	failed: "Copy is not available here. Select the text and copy it.",
};

/**
 * A button that copies the agent prompt. Hover or focus shows the prompt in a card below the
 * button, so visitors can read it before they copy it. On small screens the card centers on the
 * button row, which is the nearest positioned parent there. After a click the card stays open
 * for a moment, which also shows the prompt on touch screens.
 */
export function AgentPromptButton({ className }: { className?: string }) {
	const [status, setStatus] = useState<Status>("idle");
	const timer = useRef<number>(undefined);

	async function copy() {
		window.clearTimeout(timer.current);
		let next: Status = "copied";
		try {
			await navigator.clipboard.writeText(agentPrompt);
		} catch {
			next = "failed";
		}
		setStatus(next);
		timer.current = window.setTimeout(() => setStatus("idle"), next === "failed" ? 6000 : 2500);
	}

	return (
		<span className="sm:relative">
			<button
				type="button"
				onClick={copy}
				aria-describedby="agent-prompt"
				className={cn(buttonVariants({ variant: "outline" }), "peer gap-2", className)}
			>
				{status === "copied" ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
				Copy agent prompt
			</button>
			<div
				id="agent-prompt"
				data-open={status === "idle" ? undefined : ""}
				className={cn(
					"absolute top-full left-1/2 z-20 mt-3 w-[min(24rem,calc(100vw-2rem))] -translate-x-1/2 rounded-[5px] border bg-popover p-4 text-left text-popover-foreground shadow-lg",
					"invisible translate-y-1 opacity-0 transition-[opacity,translate,visibility] duration-150",
					"peer-hover:visible peer-hover:translate-y-0 peer-hover:opacity-100",
					"peer-focus-visible:visible peer-focus-visible:translate-y-0 peer-focus-visible:opacity-100",
					"motion-reduce:transition-none data-open:visible data-open:translate-y-0 data-open:opacity-100"
				)}
			>
				<p className="font-mono text-[0.8125rem] leading-relaxed text-pretty select-all">{agentPrompt}</p>
				<p
					aria-live="polite"
					className={cn(
						"mt-3 flex items-center gap-1.5 border-t pt-3 text-[0.8125rem] text-muted-foreground",
						status === "copied" && "text-foreground"
					)}
				>
					{status === "copied" && <Check className="size-3.5 text-(--go-ink)" aria-hidden="true" />}
					{notes[status]}
				</p>
			</div>
		</span>
	);
}
