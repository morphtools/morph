import { notFound } from "next/navigation";
import { ogCard } from "@/lib/og";
import { getPageImage, source } from "@/lib/source";

/** The card has the logos of sponsors, so it is made again as often as the site reads them: every 12 hours. */
export const revalidate = 43200;

export async function GET(_req: Request, props: { params: Promise<{ slug: string[] }> }) {
	const { slug } = await props.params;
	const page = source.getPage(slug.slice(0, -1));
	if (!page) notFound();

	return ogCard({ title: page.data.title, description: page.data.description ?? "" });
}

export function generateStaticParams() {
	return source.getPages().map((page) => ({
		slug: getPageImage(page).segments,
	}));
}
