import { notFound } from "next/navigation";
import { getLLMText } from "@/lib/get-llm-text";
import { source } from "@/lib/source";

export const revalidate = false;

export async function GET(_req: Request, { params }: { params: Promise<{ slug?: string[] }> }) {
	const { slug } = await params;
	const page = source.getPage(slug);
	if (!page) notFound();

	return new Response(await getLLMText(page), {
		// The HTML page is the one to index. This copy is for agents and would be a duplicate in search.
		headers: { "Content-Type": "text/markdown; charset=utf-8", "X-Robots-Tag": "noindex" },
	});
}

export function generateStaticParams() {
	return source.generateParams();
}
