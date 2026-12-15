#!/usr/bin/env node
// Writes the docs site pages as plain Markdown into dist/docs, so every app has the docs of the
// Morph version that it installs. Coding agents read them there: the Morph section that `morph init`
// writes to AGENTS.md points at node_modules/@morphtools/core/dist/docs.
//
// Usage: node scripts/docs.mjs [source folder] [output folder]
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const here = import.meta.dirname;
const source = process.argv[2] ?? join(here, "../../../apps/docs/content/docs");
const out = process.argv[3] ?? join(here, "../dist/docs");
const { version } = JSON.parse(readFileSync(join(here, "../package.json"), "utf8"));
// Benchmark numbers do not help an agent write code.
const skip = new Set(["benchmarks"]);

/** Splits the YAML front matter of a page into its fields and the body. */
function frontMatter(text, name) {
	const match = /^---\n([\s\S]*?)\n---\n/.exec(text);
	if (!match) throw new Error(`${name}.mdx has no front matter`);
	const fields = {};
	for (const line of match[1].split("\n")) {
		const field = /^(\w+):\s*(.*)$/.exec(line);
		if (field) fields[field[1]] = field[2].replace(/^(["'])(.*)\1$/, "$2");
	}
	if (!fields.title || !fields.description) throw new Error(`${name}.mdx needs a title and a description`);
	return { ...fields, body: text.slice(match[0].length) };
}

/** Turns the MDX of the docs site into plain Markdown. Code blocks stay as they are. */
function markdown(body) {
	const lines = [];
	let fence = "";
	let callout = false;
	for (const line of body.split("\n")) {
		const marker = /^\s*(`{3,}|~{3,})/.exec(line)?.[1];
		if (fence) {
			if (marker && marker[0] === fence[0] && marker.length >= fence.length && !line.trim().slice(marker.length))
				fence = "";
			lines.push(callout ? `> ${line}`.trimEnd() : line);
			continue;
		}
		if (marker) {
			fence = marker;
			// The docs site shows a package-install block as npm, pnpm, yarn and bun tabs.
			const opened = line.replace(/^(\s*`{3,})package-install\b/, "$1bash");
			lines.push(callout ? `> ${opened}`.trimEnd() : opened);
			continue;
		}
		if (/^\s*<\/?Steps?>\s*$/.test(line)) continue;
		// Keep one blank line where the removed tags leave more.
		if (!line.trim() && !lines.at(-1)?.trim()) continue;
		const open = /^\s*<Callout\b([^>]*)>\s*$/.exec(line);
		if (open) {
			const title = /\btitle="([^"]*)"/.exec(open[1])?.[1];
			const type = /\btype="(\w+)"/.exec(open[1])?.[1];
			lines.push(`> **${title ?? (type === "warn" ? "Warning" : "Note")}**`, ">");
			callout = true;
			continue;
		}
		if (/^\s*<\/Callout>\s*$/.test(line)) {
			callout = false;
			continue;
		}
		if (/<\/?Callout\b/.test(line)) throw new Error(`unsupported Callout: ${line.trim()}`);
		const text = line
			.replace(/\]\(\/docs\/([\w-]+)(#[\w-]+)?\)/g, (_, page, hash = "") =>
				skip.has(page) ? `](https://morphtools.dev/docs/${page}${hash})` : `](${page}.md${hash})`
			)
			.replace(/\]\(\/docs\)/g, "](README.md)");
		// The docs indent the content of a Callout by two spaces.
		lines.push(callout ? `> ${text.replace(/^ {2}/, "")}`.trimEnd() : text);
	}
	return lines.join("\n").trim();
}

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
	const page = frontMatter(readFileSync(join(source, `${entry}.mdx`), "utf8").replaceAll("\r\n", "\n"), entry);
	writeFileSync(join(out, `${entry}.md`), `# ${page.title}\n\n${page.description}\n\n${markdown(page.body)}\n`);
	index.push(`- [${page.title}](${entry}.md): ${page.description}`);
}
writeFileSync(join(out, "README.md"), `${index.join("\n")}\n`);
