import { remarkNpm } from "fumadocs-core/mdx-plugins";
import { defineConfig } from "fumadocs-mdx/config";
import { convert, managers } from "./lib/markdown";

// A package-install or npm code block shows a tab for each package manager. The commands come from
// lib/markdown.ts, so the site and the Markdown docs for agents give the same commands.
const packageManagers = [
	{ name: "npm", command: (code: string) => code },
	...managers.map((manager) => ({
		name: manager.name.toLowerCase(),
		command: (code: string) =>
			code
				.split("\n")
				.map((line) => convert(line, manager) ?? line)
				.join("\n"),
	})),
];

export default defineConfig({
	mdxOptions: {
		remarkPlugins: [[remarkNpm, { persist: { id: "package-manager" }, packageManagers }]],
		rehypeCodeOptions: {
			themes: { light: "github-light", dark: "github-dark" },
			langs: ["bash", "diff", "go", "json", "ts", "tsx"],
		},
	},
});
