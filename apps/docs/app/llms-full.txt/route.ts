import { flattenTree } from "fumadocs-core/page-tree";
import { getLLMText } from "@/lib/get-llm-text";
import { source } from "@/lib/source";

export const revalidate = false;

/** All pages in one file, in the order of the sidebar. */
export async function GET() {
	const pages = flattenTree(source.getPageTree().children).map((item) => source.getNodePage(item));
	const texts = await Promise.all(pages.filter((page) => page !== undefined).map(getLLMText));
	return new Response(texts.join("\n\n"));
}
