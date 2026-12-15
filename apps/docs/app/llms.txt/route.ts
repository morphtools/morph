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
				`Morph requires Next.js ${site.minNext} or later, the first release with experimental Go routes (\`experimental.goRoutes\`).`,
				"",
				`1. Check the Next.js version first: \`version\` in \`node_modules/next/package.json\`, or the \`next\` range in \`package.json\` if dependencies are not installed. If it is older than ${site.minNext}, stop here. Do not run init and do not upgrade Next.js without the user's approval. Tell the user that Morph requires Next.js ${site.minNext} or later. If init runs anyway, it stops with exit code 1 and an \`error\` in its JSON output, and changes nothing.`,
				`2. In the root of the Next.js app, run \`npx -y @morphtools/core@latest init --json\`. If \`manual\` in the output is not empty, do those steps and run \`npx --no morph init --json\` again. ${site.url}/docs/installation.md explains each change.`,
				`3. Copy the AGENTS.md section from ${site.url}/docs/ai-agents.md into the project's AGENTS.md.`,
				"4. Run `npx --no morph check --json`. Exit code 0 means the setup works.",
				`5. To add a first route and call it from React, follow ${site.url}/docs/quick-start.md.`,
			].join("\n"),
			index.filter(Boolean).join("\n").trim(),
		].join("\n\n")
	);
}
