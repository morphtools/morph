import { ImageResponse } from "next/og";
import { markPath } from "@/components/logo";
import { loadGeist } from "@/lib/og-fonts";
import { site } from "@/lib/site";

export const alt = `${site.name}: write it in Go, call it in TypeScript`;
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

export default async function Image() {
	return new ImageResponse(
		<div
			style={{
				width: "100%",
				height: "100%",
				display: "flex",
				flexDirection: "column",
				justifyContent: "space-between",
				padding: 72,
				background: "white",
				color: "#0a0a0a",
			}}
		>
			<svg width="229" height="135" viewBox="4 22 88 52">
				<defs>
					<linearGradient id="mark" x1="0" x2="1" y1="0" y2="0">
						<stop offset="0.3" stopColor="#0097bd" />
						<stop offset="0.62" stopColor="#3a5fcd" />
					</linearGradient>
				</defs>
				<path d={markPath} fill="url(#mark)" />
			</svg>
			<div
				style={{
					display: "flex",
					flexDirection: "column",
					fontSize: 92,
					fontWeight: 600,
					letterSpacing: "-0.045em",
					lineHeight: 1.05,
				}}
			>
				<span>Write it in Go</span>
				<span>Call it in TypeScript</span>
			</div>
			<span style={{ fontSize: 32, color: "#666" }}>Go functions for Next.js, with a typed client. morphtools.dev</span>
		</div>,
		{ ...size, fonts: await loadGeist() }
	);
}
