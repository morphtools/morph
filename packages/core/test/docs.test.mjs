import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

const script = join(import.meta.dirname, "../scripts/docs.mjs");
const source = join(import.meta.dirname, "../../../apps/docs/content/docs");

test("bundles every docs page as plain Markdown", (t) => {
	const out = mkdtempSync(join(tmpdir(), "morph-docs-"));
	t.after(() => rmSync(out, { recursive: true, force: true }));
	const run = spawnSync(process.execPath, [script, source, out], { encoding: "utf8" });
	assert.equal(run.status, 0, run.stderr);

	const { pages } = JSON.parse(readFileSync(join(source, "meta.json"), "utf8"));
	const expected = pages.filter((page) => !page.startsWith("---") && page !== "benchmarks").map((page) => `${page}.md`);
	assert.deepEqual(readdirSync(out).toSorted(), ["README.md", ...expected].toSorted());

	const index = readFileSync(join(out, "README.md"), "utf8");
	for (const file of expected) assert.match(index, new RegExp(`\\]\\(${file}\\): `));

	for (const file of expected) {
		const text = readFileSync(join(out, file), "utf8");
		assert.match(text, /^# .+\n\n.+\n\n/, file);
		// Outside code blocks, no MDX component or site link is left.
		const prose = text.replace(/^(`{3,})[^\n]*\n[\s\S]*?^\1\s*$/gm, "");
		assert.doesNotMatch(prose, /<\/?(Steps?|Callout)\b/, file);
		assert.doesNotMatch(prose, /\]\(\/docs/, file);
		assert.doesNotMatch(text, /```(package-install|npm)\b/, file);
	}
	assert.match(readFileSync(join(out, "middleware.md"), "utf8"), /\]\(diagnostics\.md#routes\)/);
	assert.match(readFileSync(join(out, "how-it-works.md"), "utf8"), /^> \*\*Go variables are not shared in dev\*\*$/m);
	// A package-install block gives the npm command and the same command for the other package managers.
	assert.match(
		readFileSync(join(out, "installation.md"), "utf8"),
		/^npm install --save-exact @morphtools\/core\n# pnpm: pnpm add --save-exact @morphtools\/core\n# Bun: bun add --exact @morphtools\/core$/m
	);
	// npx --no and a bare command name run the installed command; a package with a version is downloaded.
	assert.match(
		readFileSync(join(out, "installation.md"), "utf8"),
		/^ {3}npx --no morph upgrade\n {3}# pnpm: pnpm exec morph upgrade\n {3}# Bun: bun run morph upgrade$/m
	);
	assert.match(
		readFileSync(join(out, "installation.md"), "utf8"),
		/^npx @morphtools\/core@latest init\n# pnpm: pnpm dlx @morphtools\/core@latest init\n# Bun: bunx @morphtools\/core@latest init$/m
	);
	const agents = readFileSync(join(out, "ai-agents.md"), "utf8");
	assert.match(agents, /^npx --no -- tsc --noEmit\n# pnpm: pnpm exec tsc --noEmit\n# Bun: bun run tsc --noEmit$/m);
	assert.match(
		agents,
		/^npx -y @morphtools\/core@latest init --json\n# pnpm: pnpm --silent dlx @morphtools\/core@latest init --json\n# Bun: bunx --silent @morphtools\/core@latest init --json$/m
	);
	assert.match(
		readFileSync(join(out, "quick-start.md"), "utf8"),
		/^npm run dev\n# pnpm: pnpm dev\n# Bun: bun run dev$/m
	);
	assert.match(readFileSync(join(out, "cli.md"), "utf8"), /^npx morph watch\n# pnpm: pnpm exec morph watch\n/m);
});
