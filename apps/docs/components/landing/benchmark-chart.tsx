import { type Comparison, compare } from "@/lib/benchmarks";
import { cn } from "@/lib/utils";

const number = new Intl.NumberFormat("en-US", { maximumFractionDigits: 0 });

export function BenchmarkChart() {
	return (
		<div className="mt-12 border-t pt-7">
			<p className="mb-8 text-[0.9375rem] text-muted-foreground">
				Read 64 rows from PostgreSQL, check them, transform them and return JSON. 100 clients, two CPUs for the app, 10
				rounds.
			</p>
			<div className="grid gap-x-[4.5rem] gap-y-9 lg:grid-cols-2">
				<Metric
					title="Requests per second, higher is better"
					values={compare("RPS")}
					format={(value) => number.format(value)}
					className="lg:col-span-2"
				/>
				<Metric
					title="Slowest 1% of responses, lower is better"
					values={compare("P99ms")}
					format={(value) => `${value.toFixed(1)} ms`}
				/>
				<Metric
					title="CPU time per request, lower is better"
					values={compare("cpuMsPerRequest")}
					format={(value) => `${value.toFixed(3)} ms`}
				/>
			</div>
		</div>
	);
}

function Metric({
	title,
	values,
	format,
	className,
}: {
	title: string;
	values: Comparison;
	format: (value: number) => string;
	className?: string;
}) {
	const bars = [
		{ name: "Go", value: values.go, color: "bg-go rounded-e-full" },
		{ name: "TypeScript", value: values.ts, color: "bg-ts" },
	];
	return (
		<div className={className}>
			<h3 className="mb-4 text-[0.9375rem] font-medium">{title}</h3>
			<dl className="grid gap-2.5 text-[0.9375rem]">
				{bars.map(({ name, value, color }) => (
					<div key={name} className="grid grid-cols-[5.5rem_1fr] items-center">
						<dt>{name}</dt>
						{/* The right padding keeps room for the value after the longest bar. */}
						<dd className="flex items-center gap-3 pe-20">
							<span
								className={cn("h-6 shrink-0", color)}
								style={{ width: `${(value / Math.max(values.go, values.ts)) * 100}%` }}
							/>
							<span className="font-medium whitespace-nowrap tabular-nums">{format(value)}</span>
						</dd>
					</div>
				))}
			</dl>
		</div>
	);
}
