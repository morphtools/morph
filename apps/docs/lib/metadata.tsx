import type { Metadata } from "next";
import { site } from "@/lib/site";

/**
 * Open Graph fields that every page shares. A page that sets openGraph replaces the parent's
 * object instead of merging it, so pages spread this into their own.
 */
export const sharedOpenGraph = {
	siteName: site.name,
	locale: "en_US",
} satisfies Metadata["openGraph"];

/** Structured data for search engines, as a JSON-LD script tag. */
export function JsonLd({ data }: { data: Record<string, unknown> }) {
	// Escape "<" so that no text in the data can close the script tag.
	const json = JSON.stringify({ "@context": "https://schema.org", ...data }).replace(/</g, "\\u003c");
	return <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: json }} />;
}

export const websiteLd = { "@type": "WebSite", "@id": `${site.url}/#website`, "name": site.name, "url": site.url };

export const authorLd = { "@type": "Person", "name": site.author };
