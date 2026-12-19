import { type Sponsor, type Sponsors, type Tier, tiers } from "@/lib/sponsors";

/** The GitHub account that receives the sponsorships. */
const maintainer = "TheEdoRan";

/** The site reads the sponsors from GitHub again after this many seconds: 12 hours. */
const revalidate = 43200;

/** The tiers from the highest price to the lowest. Custom amounts go in the highest tier they reach. */
const tierOrder = (Object.keys(tiers) as Tier[]).toSorted((a, b) => tiers[b].price - tiers[a].price);

/** A past or one-time sponsor who gave at least this many dollars, at once or in a month, gets a larger place. */
const notableAmount = 100;

/**
 * Changes to what GitHub gives for a sponsor, by GitHub login in lower case. Use them when a sponsor asks for a logo
 * instead of the avatar, for a link to their site instead of their GitHub profile, or for a tagline in the hover card.
 * Put logo files in public/sponsors. For example:
 *
 * acme: { image: "/sponsors/acme.svg", url: "https://acme.com", description: "Payments for developers." },
 */
const overrides: Record<string, Partial<Omit<Sponsor, "login">>> = {};

const query = `query ($login: String!, $after: String) {
	user(login: $login) {
		sponsorshipsAsMaintainer(first: 100, after: $after, activeOnly: false, orderBy: { field: CREATED_AT, direction: ASC }) {
			pageInfo { hasNextPage endCursor }
			nodes {
				createdAt
				isActive
				isOneTimePayment
				tier { monthlyPriceInDollars }
				sponsorEntity {
					... on User { login name avatarUrl(size: 160) bio websiteUrl }
					... on Organization { login name avatarUrl(size: 160) description websiteUrl }
				}
			}
		}
	}
}`;

type Entity = {
	login: string;
	name: string | null;
	avatarUrl: string;
	bio?: string | null;
	description?: string | null;
	websiteUrl: string | null;
};

type Sponsorship = {
	createdAt: string;
	isActive: boolean;
	isOneTimePayment: boolean;
	tier: { monthlyPriceInDollars: number } | null;
	sponsorEntity: Entity | null;
};

type Page = {
	data?: {
		user: {
			sponsorshipsAsMaintainer: {
				pageInfo: { hasNextPage: boolean; endCursor: string | null };
				nodes: Sponsorship[];
			};
		} | null;
	};
	errors?: { message: string }[];
};

/** Reads every public sponsorship, current and past, oldest first. GitHub leaves private sponsorships out. */
async function fetchSponsorships(token: string) {
	const sponsorships: Sponsorship[] = [];
	let after: string | null = null;
	do {
		const response = await fetch("https://api.github.com/graphql", {
			method: "POST",
			headers: { "authorization": `bearer ${token}`, "content-type": "application/json" },
			body: JSON.stringify({ query, variables: { login: maintainer, after } }),
			// Next.js caches a POST request only when it is asked to.
			cache: "force-cache",
			next: { revalidate },
		});
		const page = (await response.json()) as Page;
		const connection = page.data?.user?.sponsorshipsAsMaintainer;
		if (!response.ok || page.errors || !connection) {
			throw new Error(page.errors?.map((error) => error.message).join("; ") || `HTTP ${response.status}`);
		}
		sponsorships.push(...connection.nodes);
		after = connection.pageInfo.hasNextPage ? connection.pageInfo.endCursor : null;
	} while (after);
	return sponsorships;
}

/** GitHub keeps the website as the user typed it, so it can come without a protocol. */
function toUrl(value: string | null) {
	if (!value) return undefined;
	try {
		return new URL(/^https?:\/\//i.test(value) ? value : `https://${value}`).href;
	} catch {
		return undefined;
	}
}

function toSponsor(entity: Entity, details: Pick<Sponsor, "since" | "oneTime">): Sponsor {
	const { login, name, avatarUrl, bio, description, websiteUrl } = entity;
	return {
		login,
		name: name || login,
		url: `https://github.com/${login}`,
		image: avatarUrl,
		description: (bio || description)?.trim() || undefined,
		website: toUrl(websiteUrl),
		...details,
		...overrides[login.toLowerCase()],
	};
}

/**
 * The public sponsors of the maintainer, by tier, with the longest sponsors first. A one-time payment counts as a past
 * sponsorship. Past sponsors come with the largest amount first, and the ones who gave $100 or more are notable.
 * Without GITHUB_SPONSORS_TOKEN, or when GitHub fails, every tier is empty and the site still builds.
 */
export async function getSponsors(): Promise<Sponsors> {
	const sponsors: Sponsors = {
		special: [],
		partner: [],
		sponsor: [],
		backer: [],
		supporter: [],
		notable: [],
		past: [],
	};
	const token = process.env.GITHUB_SPONSORS_TOKEN;
	if (!token) return sponsors;

	let sponsorships: Sponsorship[];
	try {
		sponsorships = await fetchSponsorships(token);
	} catch (error) {
		console.error("Could not read the sponsors from GitHub:", error);
		return sponsors;
	}

	const current = sponsorships.filter((sponsorship) => sponsorship.isActive && !sponsorship.isOneTimePayment);
	const seen = new Set<string>();
	for (const { createdAt, tier, sponsorEntity } of current) {
		if (!sponsorEntity || seen.has(sponsorEntity.login)) continue;
		seen.add(sponsorEntity.login);
		const amount = tier?.monthlyPriceInDollars ?? 0;
		const key = tierOrder.find((name) => amount >= tiers[name].price) ?? "supporter";
		sponsors[key].push(toSponsor(sponsorEntity, { since: createdAt }));
	}

	// A past sponsor can have more than one sponsorship. The largest amount counts. "One-time" means that each
	// sponsorship was a single payment.
	const past = new Map<string, { entity: Entity; amount: number; oneTime: boolean }>();
	for (const { isOneTimePayment, tier, sponsorEntity } of sponsorships) {
		if (!sponsorEntity || seen.has(sponsorEntity.login)) continue;
		const before = past.get(sponsorEntity.login);
		past.set(sponsorEntity.login, {
			entity: sponsorEntity,
			amount: Math.max(tier?.monthlyPriceInDollars ?? 0, before?.amount ?? 0),
			oneTime: isOneTimePayment && (before?.oneTime ?? true),
		});
	}
	for (const { entity, amount, oneTime } of [...past.values()].toSorted((a, b) => b.amount - a.amount)) {
		sponsors[amount >= notableAmount ? "notable" : "past"].push(toSponsor(entity, { oneTime }));
	}
	return sponsors;
}
