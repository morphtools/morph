"use client";

import { RotateCcw } from "lucide-react";
import { type ReactNode, useState } from "react";
import { Button } from "@/components/ui/button";

/** Runs the CSS animations of its children again, by mounting them again. */
export function Replay({ className, children }: { className?: string; children: ReactNode }) {
	const [run, setRun] = useState(0);
	return (
		<div className={className}>
			<div key={run}>{children}</div>
			<Button
				variant="ghost"
				size="sm"
				className="mt-3 text-muted-foreground motion-reduce:hidden"
				onClick={() => setRun(run + 1)}
			>
				<RotateCcw /> Play again
			</Button>
		</div>
	);
}
