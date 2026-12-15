import { readFile } from "node:fs/promises";
import { join } from "node:path";

const weights = { Regular: 400, SemiBold: 600, Bold: 700 } as const;

/** Geist for images made at build time. Satori needs the TTF files, so they live in assets/fonts. */
export function loadGeist() {
	return Promise.all(
		Object.entries(weights).map(async ([name, weight]) => ({
			name: "Geist",
			data: await readFile(join(process.cwd(), "assets/fonts", `Geist-${name}.ttf`)),
			weight,
			style: "normal" as const,
		}))
	);
}
