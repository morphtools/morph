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
			index.filter(Boolean).join("\n").trim(),
		].join("\n\n")
	);
}
