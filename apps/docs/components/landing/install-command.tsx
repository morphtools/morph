"use client";

import { Check, Copy } from "lucide-react";
import { useRef, useState } from "react";
import { cn } from "@/lib/utils";

/** The one command that sets up Morph in a Next.js app. */
export const installCommand = "npx @morphtools/core@latest init";

/** The setup command in a pill. A click copies it. */
export function InstallCommand({ className }: { className?: string }) {
	const [copied, setCopied] = useState(false);
	const timer = useRef<number>(undefined);

	async function copy() {
		window.clearTimeout(timer.current);
		try {
			await navigator.clipboard.writeText(installCommand);
		} catch {
			return;
		}
		setCopied(true);
		timer.current = window.setTimeout(() => setCopied(false), 2000);
	}

	return (
		<button
			type="button"
			onClick={copy}
			aria-label={`Copy the setup command: ${installCommand}`}
			className={cn(
				"group inline-flex max-w-full items-center gap-3 rounded-full border px-4 py-2 font-mono text-[0.8125rem] text-muted-foreground transition-colors hover:text-foreground focus-visible:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
				className
			)}
		>
			<span className="truncate">
				<span aria-hidden="true" className="me-2 opacity-60">
					$
				</span>
				{installCommand}
			</span>
			{copied ? (
				<Check className="size-3.5 shrink-0 text-(--go-ink)" aria-hidden="true" />
			) : (
				<Copy className="size-3.5 shrink-0 opacity-60 group-hover:opacity-100" aria-hidden="true" />
			)}
			<span aria-live="polite" className="sr-only">
				{copied ? "Copied" : ""}
			</span>
		</button>
	);
}
