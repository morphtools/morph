import type { Sponsors } from "@/lib/sponsors";

/**
 * The sponsors that Morph shows, from TheEdoRan/sponsors-data. An action there reads GitHub Sponsors once a day and
 * applies the names, links, tiers and end dates in its overrides.json. The README images come from the same data.
 */
const url = "https://raw.githubusercontent.com/TheEdoRan/sponsors-data/main/generated/morph/sponsors.json";

/** The site reads the sponsors again after this many seconds: 12 hours. */
const revalidate = 43200;

/**
 * The public sponsors by tier, with the longest sponsors first, then the past ones with the largest amount first.
 * When the file cannot be read, every tier is empty and the site still builds.
 */
export async function getSponsors(): Promise<Sponsors> {
	try {
		const response = await fetch(url, { next: { revalidate } });
		if (!response.ok) throw new Error(`HTTP ${response.status}`);
		return (await response.json()) as Sponsors;
	} catch (error) {
		console.error("Could not read the sponsors:", error);
		return { premier: [], special: [], partner: [], sponsor: [], backer: [], supporter: [], notable: [], past: [] };
	}
}
