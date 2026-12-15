import { markPath } from "@/components/logo";
import { cn } from "@/lib/utils";

const mask = `url("data:image/svg+xml,${encodeURIComponent(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="4 22 88 52"><path d="${markPath}"/></svg>`
)}") center / 5rem auto no-repeat`;

/** A line from Go to TypeScript. A monochrome band, gray to full foreground, travels along it, then rests before the next one. */
export function FlowLine({ className }: { className?: string }) {
	return (
		<div className={cn("pointer-events-none", className)} aria-hidden="true">
			<div className="flow-line absolute from-muted-foreground to-foreground max-lg:inset-y-0 max-lg:w-px max-lg:bg-linear-to-b lg:inset-x-0 lg:h-px lg:bg-linear-to-r" />
			<div className="flow-band absolute max-lg:inset-y-0 max-lg:w-0.5 lg:inset-x-0 lg:h-0.5" />
		</div>
	);
}

/**
 * The logo joins the Go pane and the TypeScript pane as a faint shape, and the band lights it as it crosses:
 * the line and the masked layer share one size and one animation, so the band stays in step.
 */
export function Bridge() {
	return (
		<div className="relative flex items-center justify-center max-lg:h-32" aria-hidden="true">
			<FlowLine className="absolute inset-0 flex justify-center lg:items-center" />
			<div className="relative bg-background p-1.5">
				<svg viewBox="4 22 88 52" className="w-20 fill-foreground/12">
					<path d={markPath} />
				</svg>
			</div>
			<div className="flow-band flow-glow absolute inset-0" style={{ mask }} />
		</div>
	);
}
