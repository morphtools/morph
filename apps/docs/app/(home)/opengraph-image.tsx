import { ogCard, ogSize } from "@/lib/og";
import { site } from "@/lib/site";

export const alt = `${site.name}: write it in Go, call it in TypeScript`;
export const size = ogSize;
export const contentType = "image/png";

export default function Image() {
	return ogCard({ title: ["Write it in Go,", "call it in TypeScript"], description: site.tagline });
}
