"use client";

import { type CSSProperties, type ReactNode, useEffect, useRef, useState } from "react";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Bridge } from "./bridge";
import { Pane } from "./pane";

/** The part of the Go struct that the visitor can change. */
type Draft = { name: string; likes: boolean };

const start: Draft = { name: "Title", likes: false };

/** About the time morph dev takes to catch up after a small change. */
const syncDelay = 800;

/** The JSON name a Go field usually gets: a lowercase first letter, or all lowercase for an acronym. */
function jsonName(name: string) {
	return name === name.toUpperCase() ? name.toLowerCase() : name.charAt(0).toLowerCase() + name.slice(1);
}

/** Why the Go code cannot build, or null. Meanwhile the TypeScript side keeps the last good version. */
function problem({ name, likes }: Draft) {
	if (!name) return "The field needs a name";
	if (name === "ID" || (likes && name === "Likes")) return `Post has two ${name} fields`;
	return null;
}

/** Keeps what a Go field name can hold. The capital first letter exports the field, so JSON can see it. */
function clean(value: string) {
	const name = value
		.replace(/[^A-Za-z0-9]/g, "")
		.replace(/^[0-9]+/, "")
		.slice(0, 14);
	return name.charAt(0).toUpperCase() + name.slice(1);
}

/** The spaces gofmt puts after a field name, so that the types line up. */
function pad(text: string, width: number) {
	return " ".repeat(Math.max(1, width - text.length + 1));
}

function same(a: Draft, b: Draft) {
	return a.name === b.name && a.likes === b.likes;
}

/**
 * A small version of morph dev. The visitor edits the Go struct, and shortly after each change the TypeScript
 * side follows: the completion list changes, and a call to a field that is gone gets the error TypeScript shows.
 */
export function Playground() {
	const [draft, setDraft] = useState(start);
	const [synced, setSynced] = useState(start);
	const timers = useRef<number[]>([]);
	const touched = useRef(false);

	useEffect(() => {
		const timer = window.setTimeout(() => {
			if (!problem(draft)) setSynced(draft);
		}, syncDelay);
		return () => window.clearTimeout(timer);
	}, [draft]);

	// Shows one change by itself, for visitors who only watch. It never runs after the visitor acts.
	useEffect(() => {
		const list = timers;
		const timer = window.setTimeout(() => {
			if (touched.current || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
			setDraft((current) => ({ ...current, likes: true }));
		}, 2400);
		return () => {
			window.clearTimeout(timer);
			for (const id of list.current) window.clearTimeout(id);
		};
	}, []);

	function stop() {
		touched.current = true;
		for (const id of timers.current) window.clearTimeout(id);
		timers.current = [];
	}

	/** Types each step after the one before, like a person at a keyboard. */
	function play(steps: Draft[]) {
		stop();
		const shown = matchMedia("(prefers-reduced-motion: reduce)").matches ? steps.slice(-1) : steps;
		timers.current = shown.map((step, index) => window.setTimeout(() => setDraft(step), index * 110));
	}

	function rename() {
		const target = draft.name === "Name" ? "Headline" : "Name";
		play(Array.from(target, (_, index) => ({ ...draft, name: target.slice(0, index + 1) })));
	}

	function reset() {
		stop();
		setDraft(start);
		setSynced(start);
	}

	const error = problem(draft);
	const waiting = !error && !same(draft, synced);
	const field = jsonName(synced.name);
	const broken = field !== "title";
	const width = Math.max(2, draft.name.length, draft.likes ? 5 : 0);
	const likesLine = `Likes${pad("Likes", width)}int32  \`json:"likes"\``;

	let tsStatus: ReactNode = "Typed";
	if (waiting) tsStatus = "Updating";
	else if (broken) tsStatus = <span className="text-destructive">1 problem</span>;

	return (
		<div className="playground mt-10 text-start sm:mt-12">
			<div className="grid lg:grid-cols-[1fr_10rem_1fr]">
				<Pane
					kind="go"
					title="You write"
					file="api/posts/[id]/byId.go"
					status={error ? <span className="text-destructive">{error}</span> : "Saved"}
				>
					<pre className="landing-code" data-lang="go">
						<code>
							<Line>
								<Muted>type</Muted> <Ink>Post</Ink> <Muted>struct</Muted> {"{"}
							</Line>
							<Line>
								{"\t"}ID{pad("ID", width)}
								<Ink>string</Ink> <Literal>`json:&quot;id&quot;`</Literal>
							</Line>
							<Line>
								{"\t"}
								<input
									className="field-name"
									value={draft.name}
									onChange={(event) => {
										stop();
										setDraft({ ...draft, name: clean(event.target.value) });
									}}
									style={{ width: `${Math.max(draft.name.length, 1)}ch` }}
									aria-label="Name of the Go field"
									spellCheck={false}
									autoComplete="off"
								/>
								{pad(draft.name, width)}
								<Ink>string</Ink> <Literal>{`\`json:"${draft.name ? jsonName(draft.name) : ""}"\``}</Literal>
							</Line>
							{draft.likes && (
								<Line mark="add">
									{"\t"}
									<span className="typed" style={{ "--chars": likesLine.length } as CSSProperties}>
										Likes{pad("Likes", width)}
										<Ink>int32</Ink>
										{"  "}
										<Literal>`json:&quot;likes&quot;`</Literal>
									</span>
								</Line>
							)}
							<Line>{"}"}</Line>
							<Line />
							<Line className="bg-go-soft text-go-ink font-medium">{"// morph:GET"}</Line>
							<Line>
								<Muted>func</Muted> byId(r *<Ink>http.Request</Ink>, in <Ink>ByIdInput</Ink>) (<Ink>Post</Ink>,{" "}
								<Ink>error</Ink>) {"{"}
							</Line>
							<Line>
								{"\t"}
								<Muted>return</Muted> findPost(r.Context(), in.ID)
							</Line>
							<Line>{"}"}</Line>
							{/* Keeps the room of the Likes line, so the pane does not grow when it comes in. */}
							{!draft.likes && <Line />}
						</code>
					</pre>
				</Pane>

				<Bridge />

				<Pane
					kind="ts"
					title="You call"
					file="app/posts/[id]/page.tsx"
					status={<span aria-live="polite">{tsStatus}</span>}
				>
					<pre className="landing-code" data-lang="tsx">
						<code>
							<Line>
								<Muted>import</Muted> {"{ "}
								<Ink>serverApi</Ink>
								{" }"} <Muted>from</Muted> <Literal>&quot;@/lib/server-api&quot;</Literal>;
							</Line>
							<Line />
							<Line>
								<Muted>export default async function</Muted> <Ink>Page</Ink>({"{"}
							</Line>
							<Line>{"  "}params,</Line>
							<Line>
								{"}"}: <Ink>PageProps</Ink>&lt;<Literal>&quot;/posts/[id]&quot;</Literal>&gt;) {"{"}
							</Line>
							<Line>
								{"  "}
								<Muted>const</Muted> api = <Muted>await</Muted> <Ink>serverApi</Ink>();
							</Line>
							<Line>
								{"  "}
								<Muted>const</Muted> post = <Muted>await</Muted> api.posts.<Ink>byId</Ink>(<Muted>await</Muted> params);
							</Line>
							<Line>{"  "}post.</Line>
							<Completion field={field} likes={synced.likes} />
							<Line>
								{"  "}
								<Muted>return</Muted> <Muted>&lt;h1&gt;</Muted>
								{"{"}post.<span className={cn(broken && "squiggle")}>title</span>
								{"}"}
								<Muted>&lt;/h1&gt;</Muted>;
							</Line>
							{/* The error takes the place of an empty line, so the pane keeps its height. */}
							{broken ? (
								<Line className="diagnostic">Property &apos;title&apos; does not exist on type &apos;Post&apos;.</Line>
							) : (
								<Line />
							)}
							<Line>{"}"}</Line>
						</code>
					</pre>
				</Pane>
			</div>

			<div className="mt-5 flex flex-wrap items-center justify-center gap-2.5 text-sm text-muted-foreground">
				<span className="me-1 w-full sm:w-auto">Click Title and rename it, or try a change:</span>
				<button type="button" className={cn(buttonVariants({ variant: "outline" }))} onClick={rename}>
					Rename a field
				</button>
				<button
					type="button"
					className={cn(buttonVariants({ variant: "outline" }))}
					onClick={() => play([{ ...draft, likes: !draft.likes }])}
				>
					{/* Both labels share one cell, so the button keeps the width of the longer one. */}
					<span className="grid">
						<span className={cn("col-start-1 row-start-1", draft.likes && "invisible")}>Add a field</span>
						<span className={cn("col-start-1 row-start-1", !draft.likes && "invisible")}>Remove the field</span>
					</span>
				</button>
				<button
					type="button"
					className={cn(buttonVariants({ variant: "ghost" }))}
					onClick={reset}
					disabled={same(draft, start) && same(synced, start)}
				>
					Reset
				</button>
			</div>
		</div>
	);
}

/**
 * The fields an editor suggests after "post.", taken from the Go struct as Morph last wrote it. It sits in the
 * code like an editor widget, and holds room for three suggestions so the pane does not grow when a field is added.
 */
function Completion({ field, likes }: { field: string; likes: boolean }) {
	const fields = [["id", "string"], [field, "string"], ...(likes ? [["likes", "number"]] : [])];
	const active = likes ? "likes" : field;
	return (
		<span className="line min-h-[calc(3*(1.625em+0.25rem)+0.5rem+2px+0.75rem)]! ps-[calc(1.5rem+2ch)]! pt-1 pb-2 max-sm:ps-[calc(1rem+2ch)]!">
			<span className="inline-block w-56 max-w-full rounded-[4px] border bg-popover py-1 leading-relaxed shadow-[0_0.75rem_2rem_-0.75rem_rgb(0_0_0/0.25)]">
				{fields.map(([name, type]) => (
					<span
						key={name}
						data-active={name === active || undefined}
						className="data-active:bg-ts-soft flex justify-between px-3 py-0.5"
					>
						{name}
						<span className="text-ts-ink">{type}</span>
					</span>
				))}
			</span>
		</span>
	);
}

function Line({ mark, className, children }: { mark?: "add"; className?: string; children?: ReactNode }) {
	return (
		<span className={cn("line", className)} data-mark={mark}>
			{children}
		</span>
	);
}

function Muted({ children }: { children: ReactNode }) {
	return <span className="text-muted-foreground">{children}</span>;
}

/** Types in a Go file, and functions in a TypeScript file, in the ink of their language. */
function Ink({ children }: { children: ReactNode }) {
	return <span className="ink">{children}</span>;
}

function Literal({ children }: { children: ReactNode }) {
	return <span className="text-(--literal)">{children}</span>;
}
