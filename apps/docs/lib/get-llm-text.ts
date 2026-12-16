import type { InferPageType } from "fumadocs-core/source";
import { markdown } from "@/lib/markdown";
import { site } from "@/lib/site";
import type { source } from "@/lib/source";

/** Links point to the Markdown version of each page, like the links in the bundled docs. */
const link = (page: string, hash: string) => (page ? `${site.url}/docs/${page}.md${hash}` : `${site.url}/llms.txt`);

/** The page as plain Markdown, with the same conversion as the docs that @morphtools/core bundles. */
export async function getLLMText(page: InferPageType<typeof source>) {
	const raw = await page.data.getText("raw");
	const body = raw.replaceAll("\r\n", "\n").replace(/^---\n[\s\S]*?\n---\n/, "");

	return `# ${page.data.title} (${page.url})\n\n${page.data.description}\n\n${markdown(body, link)}`;
}
