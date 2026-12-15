"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { site } from "@/lib/site";

/** A prompt for coding agents. It sends them to llms.txt, which lists the setup steps and the Markdown pages. */
export const agentPrompt = `Set up Morph (${site.url}) in this Next.js project. Read ${site.url}/llms.txt first and follow its setup steps.`;

export function AgentPrompt() {
	const [copied, setCopied] = useState(false);

	async function copy() {
		await navigator.clipboard.writeText(agentPrompt);
		setCopied(true);
		window.setTimeout(() => setCopied(false), 2000);
	}

	return (
		<div className="mt-4 rounded-[5px] border bg-card px-6 py-5">
			<div className="flex items-center justify-between gap-4">
				<p className="text-sm font-medium">Or ask your coding agent</p>
				<button
					type="button"
					onClick={copy}
					className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
				>
					{copied ? <Check className="size-4" aria-hidden="true" /> : <Copy className="size-4" aria-hidden="true" />}
					<span aria-live="polite">{copied ? "Copied" : "Copy prompt"}</span>
				</button>
			</div>
			<p className="mt-3 font-mono text-[0.8125rem] leading-relaxed text-pretty text-muted-foreground">{agentPrompt}</p>
		</div>
	);
}
