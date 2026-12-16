#!/usr/bin/env node
// Writes the docs site pages as plain Markdown into dist/docs, so every app has the docs of the
// Morph version that it installs. Coding agents read them there: the Morph section that `morph init`
// writes to AGENTS.md points at node_modules/@morphtools/core/dist/docs.
//
// Usage: node scripts/docs.mjs [source folder] [output folder]
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
// The docs site uses the same conversion for its .md pages.
import { frontMatter, markdown } from "../../../apps/docs/lib/markdown.ts";

const here = import.meta.dirname;
const source = process.argv[2] ?? join(here, "../../../apps/docs/content/docs");
const out = process.argv[3] ?? join(here, "../dist/docs");
const { version } = JSON.parse(readFileSync(join(here, "../package.json"), "utf8"));
// Benchmark numbers do not help an agent write code.
const skip = new Set(["benchmarks"]);

/** Links to a page that the bundle leaves out go to the docs site, all others to the bundled file. */
const link = (page, hash) =>
	!page ? "README.md" : skip.has(page) ? `https://morphtools.dev/docs/${page}${hash}` : `${page}.md${hash}`;

const meta = JSON.parse(readFileSync(join(source, "meta.json"), "utf8"));
rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
const index = [
	`# Morph ${version} docs`,
	"",
	"Morph lets a Next.js app write its API routes as Go functions and call them from TypeScript with full types. These are the docs of the installed version, one Markdown file per page. The newest docs are at https://morphtools.dev/llms.txt.",
];
for (const entry of meta.pages) {
	const heading = /^---(.+)---$/.exec(entry)?.[1];
	if (heading) {
		index.push("", `## ${heading}`, "");
		continue;
	}
	if (skip.has(entry)) continue;
	const page = frontMatter(readFileSync(join(source, `${entry}.mdx`), "utf8"), entry);
	writeFileSync(join(out, `${entry}.md`), `# ${page.title}\n\n${page.description}\n\n${markdown(page.body, link)}\n`);
	index.push(`- [${page.title}](${entry}.md): ${page.description}`);
}
writeFileSync(join(out, "README.md"), `${index.join("\n")}\n`);
