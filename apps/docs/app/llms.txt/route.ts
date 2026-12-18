import { site } from "@/lib/site";
import { source } from "@/lib/source";

export const revalidate = false;

/** Lists the pages under the same headings and in the same order as the sidebar. */
export function GET() {
	const index = source.getPageTree().children.map((node) => {
		if (node.type === "separator") return typeof node.name === "string" && `\n## ${node.name}\n`;
		const page = node.type === "page" && source.getNodePage(node);
		return page && `- [${page.data.title}](${site.url}${page.url}.md): ${page.data.description}`;
	});
	return new Response(
		[
			`# ${site.name}`,
			`> ${site.description}`,
			`Every page below is Markdown. The full documentation in one file: ${site.url}/llms-full.txt`,
			[
				"## Set up Morph in a Next.js project",
				"",
				`Morph is in beta: its API can change before 1.0, also when Next.js changes its experimental Go routes. Morph requires Next.js ${site.minNext} or later, the first release with experimental Go routes (\`experimental.goRoutes\`).`,
				"",
				`1. Check the Next.js version first: \`version\` in \`node_modules/next/package.json\`, or the \`next\` range in \`package.json\` if dependencies are not installed. If the range has no version that you can read, such as \`*\`, \`latest\`, a Git or URL address, or \`catalog:\`, install the dependencies first and read \`node_modules/next/package.json\`. If the version is older than ${site.minNext}, stop here. A prerelease of ${site.minNext}, such as \`${site.minNext}-rc.6\`, is older. Do not run init and do not upgrade Next.js without the user's approval. Tell the user that Morph requires Next.js ${site.minNext} or later. If init runs anyway, it stops with exit code 1 and an \`error\` in its JSON output, and changes nothing. It also stops and changes nothing when \`next\` is not installed and it cannot read the range.`,
				`2. If the app already uses Morph (\`@morphtools/core\` is in \`package.json\`), install the app dependencies first. Follow "Upgrade Morph" in ${site.url}/docs/installation.md and use \`npx --no morph init --json\`. Otherwise, in the root of the Next.js app, run \`npx -y @morphtools/core@latest init --json\`. With pnpm, \`pnpm dlx\` can run an older cached release, or the placeholder 0.0.0 while the newest release is younger than \`minimumReleaseAge\`: see "Run init" in ${site.url}/docs/installation.md for the pnpm command. If \`manual\` in the output is not empty, do those steps and run \`npx --no morph init --json\` again. ${site.url}/docs/installation.md explains each change. Manual Go setup can suggest \`go mod tidy\`. Morph hides this suggestion during \`init\`. Do not run \`go mod tidy\` because Go rejects route folders such as \`[id]\`.`,
				`3. By default, \`init\` adds a Morph section to AGENTS.md. Read it before you write Go routes. It points to the installed docs in \`node_modules/@morphtools/core/dist/docs\`. \`init\` also adds the import \`@AGENTS.md\` to CLAUDE.md, or creates CLAUDE.md with it when Claude Code is in use, so you do not need to edit these files. For the rules about creating CLAUDE.md or adding \`@AGENTS.md\`, including the exception for a file with its own Morph section, see ${site.url}/docs/installation.md#write-the-instructions-for-coding-agents.`,
				"4. Run `npx --no morph check --json`. Exit code 0 means that the generated files are current and the Morph versions match. It does not check that `next.config` enables `goRoutes`: the `manual` list of init covers that.",
				`5. The setup is complete after step 4. If the user works in VS Code, tell them to run "Go: Restart Language Server" once, so the editor loads the Go packages driver that init set up. The JSON output of init does not include this hint. Add routes only when the user asks for them. To add a first route and call it from React, follow ${site.url}/docs/quick-start.md.`,
			].join("\n"),
			index.filter(Boolean).join("\n").trim(),
		].join("\n\n")
	);
}
