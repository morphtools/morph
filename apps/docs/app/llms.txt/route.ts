import { site } from "@/lib/site";
import { source } from "@/lib/source";

export const revalidate = false;

export function GET() {
	const pages = source
		.getPages()
		.map((page) => `- [${page.data.title}](${site.url}${page.url}.md): ${page.data.description}`);
	return new Response(
		[
			`# ${site.name}`,
			`> ${site.description}`,
			`Every page below is Markdown. The full documentation in one file: ${site.url}/llms-full.txt`,
			"## Docs",
			pages.join("\n"),
		].join("\n\n")
	);
}
