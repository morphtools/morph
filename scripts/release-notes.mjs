#!/usr/bin/env node
// Prints the GitHub release notes for one Morph version: the install commands and the
// entries from every published package's CHANGELOG.md section for that version.
// Packages share changesets, so each entry appears once, and "Updated dependencies" entries are dropped.
// Usage: node scripts/release-notes.mjs 0.1.0
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const version = process.argv[2];
if (!version) {
	console.error("Usage: node scripts/release-notes.mjs <version>");
	process.exit(1);
}

const packagesDir = join(import.meta.dirname, "..", "packages");
// Heading ("Minor Changes", ...) -> unique entries, in the order they first appear.
const groups = new Map();

for (const entry of readdirSync(packagesDir, { withFileTypes: true })) {
	if (!entry.isDirectory()) continue;
	const dir = join(packagesDir, entry.name);
	const manifest = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
	const changelog = join(dir, "CHANGELOG.md");
	if (manifest.private || !existsSync(changelog)) continue;

	const lines = readFileSync(changelog, "utf8").split("\n");
	const start = lines.findIndex((line) => line.trim() === `## ${version}`);
	if (start === -1) continue;
	const end = lines.findIndex((line, index) => index > start && line.startsWith("## "));

	let heading = "Changes";
	let item = null;
	const flush = () => {
		if (item === null) return;
		const text = item.join("\n").trimEnd();
		if (!text.startsWith("- Updated dependencies")) {
			if (!groups.has(heading)) groups.set(heading, new Set());
			groups.get(heading).add(text);
		}
		item = null;
	};
	for (const line of lines.slice(start + 1, end === -1 ? undefined : end)) {
		if (line.startsWith("### ")) {
			flush();
			heading = line.slice(4).trim();
		} else if (line.startsWith("- ")) {
			flush();
			item = [line];
		} else if (item !== null) {
			item.push(line);
		}
	}
	flush();
}

const changes = [...groups]
	.filter(([, items]) => items.size > 0)
	.map(([heading, items]) => `### ${heading}\n\n${[...items].join("\n")}`)
	.join("\n\n");

console.log(`## Install

Set up a Next.js app:

\`\`\`sh
npx @morphtools/core@${version} init
\`\`\`

Update an app that uses Morph:

\`\`\`sh
go get -tool github.com/morphtools/morph/cmd/morph@v${version}
npm install --save-exact @morphtools/core@${version}
\`\`\`

## Changes

${changes || "No user-facing changes."}
`);
