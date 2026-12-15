#!/usr/bin/env node
// Prints the GitHub release notes for one Morph version: the install commands
// and the matching section of every published package's CHANGELOG.md.
// Usage: node scripts/release-notes.mjs 0.1.0
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const version = process.argv[2];
if (!version) {
	console.error("Usage: node scripts/release-notes.mjs <version>");
	process.exit(1);
}

const packagesDir = join(import.meta.dirname, "..", "packages");
const sections = [];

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
	const body = lines
		.slice(start + 1, end === -1 ? undefined : end)
		.join("\n")
		.replaceAll(/^### /gm, "#### ")
		.trim();
	sections.push(`### ${manifest.name}\n\n${body}`);
}

console.log(`## Install

\`\`\`sh
go get -tool github.com/morphtools/morph/cmd/morph@v${version}
npm install @morphtools/core@${version}
\`\`\`

## Changes

${sections.join("\n\n")}
`);
