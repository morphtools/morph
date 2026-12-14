import type { MetadataRoute } from "next";
import { site } from "@/lib/site";
import { source } from "@/lib/source";

export default function sitemap(): MetadataRoute.Sitemap {
	return [
		{ url: site.url, priority: 1 },
		...source.getPages().map((page) => ({ url: `${site.url}${page.url}`, priority: 0.8 })),
	];
}
