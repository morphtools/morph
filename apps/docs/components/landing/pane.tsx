import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/** A code window. Go panes are round and TypeScript panes are square, like the two halves of the logo. */
export function Pane({
	kind,
	title,
	file,
	status,
	className,
	children,
}: {
	kind: "go" | "ts";
	title?: string;
	file?: string;
	status?: ReactNode;
	className?: string;
	children: ReactNode;
}) {
	return (
		<div
			data-kind={kind}
			className={cn(
				"flex min-w-0 flex-col overflow-hidden border bg-card",
				kind === "go" ? "rounded-[2rem]" : "rounded-[5px]",
				className
			)}
		>
			{title && (
				<div className="flex items-baseline gap-x-2.5 border-b px-4 py-3.5 text-[0.8125rem] text-muted-foreground sm:px-6">
					<span className="shrink-0 font-medium text-foreground">{title}</span>
					<span className="truncate font-mono text-xs">{file}</span>
					{status && <span className="pane-status ms-auto shrink-0">{status}</span>}
				</div>
			)}
			{children}
		</div>
	);
}

/** A terminal transcript. Lines that start with "$ " are commands. */
export function Terminal({ text, className }: { text: string; className?: string }) {
	return (
		<pre
			tabIndex={0}
			className={cn(
				"dark bg-band overflow-x-auto rounded-[1.125rem] px-6 py-4 font-mono text-[0.8125rem] leading-[1.75] whitespace-pre-wrap text-foreground",
				className
			)}
		>
			{text.split("\n").map((line, index) => (
				// A transcript never reorders its lines.
				// oxlint-disable-next-line react/no-array-index-key
				<span key={index} className="block min-h-[1lh]">
					{line.startsWith("$ ") ? (
						<>
							<span className="text-muted-foreground select-none">$ </span>
							{line.slice(2)}
						</>
					) : (
						<span className="text-foreground/80">{line}</span>
					)}
				</span>
			))}
		</pre>
	);
}
