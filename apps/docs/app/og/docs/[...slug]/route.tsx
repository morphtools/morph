import { generateOGImage } from "fumadocs-ui/og";
import { notFound } from "next/navigation";
import { markPath } from "@/components/logo";
import { loadGeist } from "@/lib/og-fonts";
import { site } from "@/lib/site";
import { getPageImage, source } from "@/lib/source";

export const revalidate = false;

export async function GET(_req: Request, props: { params: Promise<{ slug: string[] }> }) {
	const { slug } = await props.params;
	const page = source.getPage(slug.slice(0, -1));
	if (!page) notFound();

	return generateOGImage({
		title: page.data.title,
		description: page.data.description,
		site: site.name,
		primaryColor: "rgba(0,151,189,0.35)",
		primaryTextColor: "rgb(250,250,250)",
		fonts: await loadGeist(),
		icon: (
			<svg width="74" height="44" viewBox="4 22 88 52">
				<path d={markPath} fill="white" />
			</svg>
		),
	});
}

export function generateStaticParams() {
	return source.getPages().map((page) => ({
		slug: getPageImage(page).segments,
	}));
}
