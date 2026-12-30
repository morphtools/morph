import { ImageResponse } from "next/og";
import { markPath } from "@/components/logo";
import { getSponsors } from "@/lib/github-sponsors";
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

/** The image types that Satori draws. */
const drawable = ["image/svg+xml", "image/png", "image/jpeg"];

/**
 * The premier and special sponsors, with their symbol as data. It is not the logo, which can already say "Sponsored by".
 * A sponsor whose symbol cannot be read is left out, because Satori would fail and the card with it.
 */
async function loadLargestSponsors() {
	const { premier, special } = await getSponsors();
	const sponsors = await Promise.all(
		[...premier, ...special].map(async ({ login, name, image }) => {
			try {
				const response = await fetch(image);
				const type = response.headers.get("content-type")?.split(";")[0] ?? "";
				if (!response.ok || !drawable.includes(type)) throw new Error(`HTTP ${response.status}, ${type}`);
				const data = Buffer.from(await response.arrayBuffer()).toString("base64");
				return [{ login, name, src: `data:${type};base64,${data}` }];
			} catch (error) {
				console.error(`Could not read the symbol of ${login}:`, error);
				return [];
			}
		})
	);
	return sponsors.flat();
}

/**
 * The social card of every page: a title, a description, a dashed rule, and the white Morph mark at the bottom, with
 * the premier and special sponsors or else the site address. More than three sponsors show without their names. A title
 * array sets the title lines; a string wraps.
 */
export async function ogCard({ title, description }: { title: string | string[]; description: string }) {
	const titleLines = typeof title === "string" ? wrap(title, 23) : title.map((l) => l.replaceAll(" ", " "));
	const [sponsors, fonts] = await Promise.all([loadLargestSponsors(), loadGeist()]);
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
				<div
					style={{
						display: "flex",
						alignItems: "center",
						gap: 28,
						marginLeft: "auto",
						fontSize: sponsors.length > 0 ? 24 : 32,
						color: "rgba(240,240,240,0.55)",
					}}
				>
					{sponsors.length > 0 ? "Sponsored by" : "morphtools.dev"}
					{sponsors.map(({ login, name, src }) => (
						<div key={login} style={{ display: "flex", alignItems: "center", gap: 12 }}>
							<img src={src} alt="" width={44} height={44} style={{ borderRadius: 10, objectFit: "contain" }} />
							{sponsors.length <= 3 && (
								<span style={{ fontSize: 30, fontWeight: 600, color: "white" }}>{name.replaceAll(" ", "\u00a0")}</span>
							)}
						</div>
					))}
				</div>
			</div>
		</div>,
		{ ...ogSize, fonts }
	);
}
