"use client";

import { useState } from "react";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import type { Comparison } from "@/lib/benchmarks";
import { cn } from "@/lib/utils";

type Workload = { name: string; job: string; results: (Comparison & { clients: number })[] };

const number = new Intl.NumberFormat("en-US", { maximumFractionDigits: 0 });

export function BenchmarkChart({ workloads }: { workloads: Workload[] }) {
	const [workloadIndex, setWorkload] = useState(0);
	const [clientsIndex, setClients] = useState(0);
	const workload = workloads[workloadIndex];
	const result = workload?.results[clientsIndex];
	if (!workload || !result) return null;

	return (
		<div className="mt-12 border-t pt-7">
			<div className="mb-4 flex flex-wrap gap-3">
				<Choice
					label="Workload"
					options={workloads.map(({ name }) => name)}
					value={workloadIndex}
					onChange={setWorkload}
				/>
				<Choice
					label="Concurrent clients"
					options={workload.results.map(
						({ clients }, index) => `${number.format(clients)}${index === 0 ? " clients" : ""}`
					)}
					value={clientsIndex}
					onChange={setClients}
				/>
			</div>
			<p className="mb-8 text-[0.9375rem] text-muted-foreground">{workload.job}</p>
			<div className="grid gap-x-[4.5rem] gap-y-9 lg:grid-cols-[1.35fr_1fr]" aria-live="polite">
				<Metric
					title="Requests per second, higher is better"
					go={result.go.rps}
					ts={result.ts.rps}
					format={(value) => number.format(value)}
				/>
				<Metric
					title="Slowest 1% of responses, lower is better"
					go={result.go.p99}
					ts={result.ts.p99}
					format={(value) => `${value < 100 ? value.toFixed(1) : number.format(value)} ms`}
				/>
			</div>
		</div>
	);
}

function Choice({
	label,
	options,
	value,
	onChange,
}: {
	label: string;
	options: string[];
	value: number;
	onChange: (value: number) => void;
}) {
	return (
		<ToggleGroup
			aria-label={label}
			spacing={0.5}
			size="sm"
			className="max-w-full overflow-x-auto rounded-full bg-muted p-1"
			value={[String(value)]}
			// Selecting the active option again clears the group. Keep it selected instead.
			onValueChange={([next]) => next && onChange(Number(next))}
		>
			{options.map((option, index) => (
				<ToggleGroupItem
					key={option}
					value={String(index)}
					className="text-muted-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-xs dark:aria-pressed:bg-input"
				>
					{option}
				</ToggleGroupItem>
			))}
		</ToggleGroup>
	);
}

function Metric(props: { title: string; go: number; ts: number; format: (value: number) => string }) {
	const bars = [
		{ name: "Go", value: props.go, className: "bg-go rounded-e-full" },
		{ name: "TypeScript", value: props.ts, className: "bg-ts" },
	];
	return (
		<div>
			<h3 className="mb-4 text-[0.9375rem] font-medium">{props.title}</h3>
			<dl className="grid gap-2.5 text-[0.9375rem]">
				{bars.map(({ name, value, className }) => (
					<div key={name} className="grid grid-cols-[5.5rem_1fr] items-center">
						<dt>{name}</dt>
						{/* The right padding keeps room for the value after the longest bar. */}
						<dd className="flex items-center gap-3 pe-20">
							<span
								className={cn(
									"h-6 shrink-0 transition-[width] duration-500 ease-out motion-reduce:transition-none",
									className
								)}
								style={{ width: `${(value / Math.max(props.go, props.ts)) * 100}%` }}
							/>
							<span className="font-medium whitespace-nowrap tabular-nums">{props.format(value)}</span>
						</dd>
					</div>
				))}
			</dl>
		</div>
	);
}
