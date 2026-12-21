// Turns a docs page from MDX into plain Markdown for coding agents. Two places use it: the .md routes
// of the docs site, and packages/core/scripts/docs.mjs, which bundles the pages into dist/docs of
// @morphtools/core. Node runs this file there with type stripping, so it uses only erasable syntax
// and imports nothing.

export type Page = { title: string; description: string; body: string };

/** Gives the Markdown target of a link to a docs page, `page` without `/docs/`, `hash` with its `#`. */
export type Link = (page: string, hash: string) => string;

/** Splits the YAML front matter of a page into its fields and the body. */
export function frontMatter(text: string, name: string): Page {
	text = text.replaceAll("\r\n", "\n");
	const match = /^---\n([\s\S]*?)\n---\n/.exec(text);
	if (!match) throw new Error(`${name}.mdx has no front matter`);
	const fields: Record<string, string> = {};
	for (const line of (match[1] ?? "").split("\n")) {
		const field = /^(\w+):\s*(.*)$/.exec(line);
		if (field?.[1] && field[2] !== undefined) fields[field[1]] = field[2].replace(/^(["'])(.*)\1$/, "$2");
	}
	const { title, description } = fields;
	if (!title || !description) throw new Error(`${name}.mdx needs a title and a description`);
	return { title, description, body: text.slice(match[0].length) };
}

// The docs site shows a package-install or npm block as npm, pnpm and Bun tabs, with the commands
// of convert (source.config.ts). Markdown has no tabs, so the npm command comes first and the others
// follow as comments. `exec` runs a command that the app installed, as `morph init` writes it; `dlx`
// downloads a package and runs it, and `script` does the same without the progress lines on standard error.
export const managers = [
	{
		name: "pnpm",
		install: "pnpm add",
		dev: "-D",
		exact: "--save-exact",
		run: "pnpm",
		exec: "pnpm exec",
		dlx: "pnpm dlx",
		script: "pnpm --silent dlx",
	},
	{
		name: "Bun",
		install: "bun add",
		dev: "--dev",
		exact: "--exact",
		run: "bun run",
		exec: "bun run",
		dlx: "bunx",
		script: "bunx --silent",
	},
];

export type Manager = (typeof managers)[number];

/**
 * Converts one npm command line to the command of another package manager, or gives undefined for a
 * line that is not an npm command. `npx --no` and a bare command name, as in `npx morph`, run the
 * installed command; a package name with an `@`, as in `npx @morphtools/core@latest`, is downloaded.
 * `npx -y` is for scripts and agents, which can read both output streams as one, so it gets `script`.
 */
export function convert(line: string, manager: Manager): string | undefined {
	const command = /^(\s*)(npm install|npm run|npx)\s+(.*)$/.exec(line);
	if (!command) return undefined;
	const [, indent = "", tool, rest = ""] = command;
	if (tool === "npm run") return `${indent}${manager.run} ${rest}`;
	if (tool === "npm install")
		return `${indent}${manager.install} ${rest.replace(/^(-D|--save-dev)\s/, `${manager.dev} `).replace(/^(-E|--save-exact)\s/, `${manager.exact} `)}`;
	const local = /^--no\s+(--\s+)?/.exec(rest);
	if (local) return `${indent}${manager.exec} ${rest.slice(local[0].length)}`;
	const args = rest.replace(/^(-y|--yes)\s+/, "");
	const download = args === rest ? manager.dlx : manager.script;
	return `${indent}${args.split(/\s/, 1)[0]?.includes("@") ? download : manager.exec} ${args}`;
}

/** The same command for pnpm and Bun, as comment lines, or nothing for a line that is not npm. */
function otherManagers(line: string): string[] {
	const indent = /^\s*/.exec(line)?.[0] ?? "";
	return managers.flatMap((manager) => {
		const converted = convert(line, manager);
		return converted === undefined ? [] : [`${indent}# ${manager.name}: ${converted.trimStart()}`];
	});
}

/** Turns the MDX body of a page into plain Markdown. Code blocks stay as they are. */
export function markdown(body: string, link: Link): string {
	const lines: string[] = [];
	let fence = "";
	let install = false;
	let callout = false;
	const push = (line: string) => lines.push(callout ? `> ${line}`.trimEnd() : line);
	for (const line of body.replaceAll("\r\n", "\n").split("\n")) {
		const marker = /^\s*(`{3,}|~{3,})/.exec(line)?.[1];
		if (fence) {
			if (marker && marker[0] === fence[0] && marker.length >= fence.length && !line.trim().slice(marker.length)) {
				fence = "";
				install = false;
				push(line);
			} else {
				push(line);
				if (install) for (const other of otherManagers(line)) push(other);
			}
			continue;
		}
		if (marker) {
			fence = marker;
			install = /^\s*`{3,}(package-install|npm)\b/.test(line);
			push(line.replace(/^(\s*`{3,})(package-install|npm)\b/, "$1bash"));
			continue;
		}
		if (/^\s*<\/?Steps?>\s*$/.test(line)) continue;
		// Keep one blank line where the removed tags leave more.
		if (!line.trim() && !lines.at(-1)?.trim()) continue;
		const open = /^\s*<Callout\b([^>]*)>\s*$/.exec(line);
		if (open) {
			const title = /\btitle="([^"]*)"/.exec(open[1] ?? "")?.[1];
			const type = /\btype="(\w+)"/.exec(open[1] ?? "")?.[1];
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
			.replace(/\]\(\/docs\/([\w-]+)(#[\w-]+)?\)/g, (_, page: string, hash = "") => `](${link(page, hash)})`)
			.replace(/\]\(\/docs\)/g, () => `](${link("", "")})`);
		// The docs indent the content of a Callout by two spaces.
		push(callout ? text.replace(/^ {2}/, "") : text);
	}
	return lines.join("\n").trim();
}
