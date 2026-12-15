import { ImageResponse } from "next/og";
import { markPath } from "@/components/logo";
import { loadGeist } from "@/lib/og-fonts";
import { site } from "@/lib/site";

export const ogSize = { width: 1200, height: 630 };

const line = "rgb(64,64,64)";

/**
 * Satori, which renders next/og images, measures some Geist words too wide when it breaks lines
 * at spaces, so the gaps between words become uneven. So the lines break here, and the words of
 * one line are joined with no-break spaces, which Satori measures correctly.
 */
export function wrap(text: string, maxChars: number): string[] {
	const lines: string[] = [];
	let current = "";
	for (const word of text.split(/\s+/)) {
		if (current && current.length + 1 + word.length > maxChars) {
			lines.push(current);
			current = word;
		} else {
			current = current ? `${current} ${word}` : word;
		}
	}
	if (current) lines.push(current);
	return lines.map((l) => l.replaceAll(" ", " "));
}

/**
 * The social card of every page: a title, a description, a dashed rule, and the white Morph mark
 * with the site address at the bottom. A title array sets the title lines; a string wraps.
 */
export async function ogCard({ title, description }: { title: string | string[]; description: string }) {
	const titleLines = typeof title === "string" ? wrap(title, 23) : title.map((l) => l.replaceAll(" ", " "));
	return new ImageResponse(
		<div
			style={{
				display: "flex",
				flexDirection: "column",
				width: "100%",
				height: "100%",
				padding: "4rem",
				color: "white",
				backgroundColor: "#0a0a0a",
				borderBottom: `18px solid ${line}`,
			}}
		>
			<div style={{ display: "flex", flexDirection: "column", fontSize: 82, fontWeight: 700, lineHeight: 1.08 }}>
				{titleLines.map((l) => (
					<span key={l}>{l}</span>
				))}
			</div>
			<div
				style={{
					display: "flex",
					flexDirection: "column",
					marginTop: 16,
					paddingBottom: 28,
					borderBottom: `10px dashed ${line}`,
					fontSize: 48,
					lineHeight: 1.3,
					color: "rgba(240,240,240,0.8)",
				}}
			>
				{wrap(description, 42).map((l) => (
					<span key={l}>{l}</span>
				))}
			</div>
			<div style={{ display: "flex", alignItems: "center", gap: 20, marginTop: "auto" }}>
				<svg width="74" height="44" viewBox="4 22 88 52">
					<path d={markPath} fill="white" />
				</svg>
				<span style={{ fontSize: 56, fontWeight: 600 }}>{site.name}</span>
				<span style={{ marginLeft: "auto", fontSize: 32, color: "rgba(240,240,240,0.55)" }}>morphtools.dev</span>
			</div>
		</div>,
		{ ...ogSize, fonts: await loadGeist() }
	);
}
