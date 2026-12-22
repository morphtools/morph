#!/usr/bin/env node
// Checks the pending Changesets release plan against the Morph versioning policy:
// every published package shares one version, and releases stay on 0.x until we decide to ship 1.0.
// Changesets turns a "major" bump of 0.x into 1.0.0, so breaking changes in 0.x must use "minor".
import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const root = join(import.meta.dirname, "..");
const packagesDir = join(root, "packages");

const published = readdirSync(packagesDir, { withFileTypes: true })
	.filter((entry) => entry.isDirectory())
	.map((entry) => JSON.parse(readFileSync(join(packagesDir, entry.name, "package.json"), "utf8")))
	.filter((manifest) => !manifest.private);

const errors = [];
const currentVersions = new Set(published.map((manifest) => manifest.version));
if (currentVersions.size !== 1) {
	errors.push(
		`Published packages have different versions: ${published.map((m) => `${m.name}@${m.version}`).join(", ")}`
	);
}

const dir = mkdtempSync(join(tmpdir(), "morph-release-plan-"));
let releases;
try {
	const output = join(dir, "status.json");
	try {
		execFileSync("pnpm", ["exec", "changeset", "status", "--allow-no-changes", "--output", output], {
			cwd: root,
			stdio: ["ignore", "pipe", "inherit"],
		});
	} catch (error) {
		// Changesets prints its errors to standard output, which is otherwise only noise.
		process.stdout.write(error.stdout ?? "");
		throw error;
	}
	// Changesets writes no file when there are no changesets.
	releases = existsSync(output) ? JSON.parse(readFileSync(output, "utf8")).releases : [];
} finally {
	rmSync(dir, { recursive: true, force: true });
}

const names = new Set(published.map((manifest) => manifest.name));
const planned = releases.filter((release) => names.has(release.name) && release.type !== "none");

if (planned.length > 0) {
	const nextVersions = new Set(planned.map((release) => release.newVersion));
	if (planned.length !== names.size || nextVersions.size !== 1) {
		errors.push(
			`The release plan does not move every package to one version: ${planned.map((r) => `${r.name}@${r.newVersion}`).join(", ")}`
		);
	}
	for (const release of planned) {
		if (!release.newVersion.startsWith("0.")) {
			errors.push(
				`${release.name} would be released as ${release.newVersion}. Morph stays on 0.x: use "minor" for features and breaking changes, and "patch" for the rest.`
			);
		}
	}
}

if (errors.length > 0) {
	for (const error of errors) console.error(`✖ ${error}`);
	process.exit(1);
}

const [version] = currentVersions;
const next = planned[0]?.newVersion;
console.log(
	next
		? `Release plan: ${version} -> ${next} for ${[...names].join(", ")}`
		: `No pending release. Packages are at ${version}.`
);
