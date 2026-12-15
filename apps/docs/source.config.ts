import { remarkNpm } from "fumadocs-core/mdx-plugins";
import { defineConfig } from "fumadocs-mdx/config";

export default defineConfig({
	mdxOptions: {
		remarkPlugins: [remarkNpm],
		rehypeCodeOptions: {
			themes: { light: "github-light", dark: "github-dark" },
			langs: ["bash", "diff", "go", "json", "ts", "tsx"],
		},
	},
});
