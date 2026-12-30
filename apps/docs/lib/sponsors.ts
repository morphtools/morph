/** One sponsor as the site shows it, from sponsors-data. */
export type Sponsor = {
	login: string;
	name: string;
	url: string;
	/** The GitHub avatar, or a symbol that the sponsor chose. */
	image: string;
	/** The full logo with the name in it. The dark one is for the dark theme. */
	logo?: string;
	logoDark?: string;
	/** A few words for below the logo, for partners and higher. */
	tagline?: string;
	/** True when the name shows next to the avatar, as for backers. */
	showName?: boolean;
	/** A longer text about the sponsor, such as the GitHub bio or the organization description. */
	description?: string;
	/** The website the sponsor shows on GitHub. */
	website?: string;
	/** When the current sponsorship started, as an ISO date. Only current sponsors have it. */
	since?: string;
	/** True for a past sponsor who only paid once. */
	oneTime?: boolean;
};

/** The tiers on GitHub Sponsors. */
export type Tier = "premier" | "special" | "partner" | "sponsor" | "backer" | "supporter";

/** What each tier costs and gives, highest first. A sponsor goes in the highest tier that their monthly amount reaches. */
export const tiers: Record<Tier, { name: string; price: number; perk: string }> = {
	premier: {
		name: "Premier sponsor",
		price: 1000,
		perk: "Your logo in its own row, larger and above every other sponsor, and a private chat channel with the maintainer.",
	},
	special: {
		name: "Special sponsor",
		price: 500,
		perk: "A larger logo, above the partners, here and in the READMEs, in the sidebar of every docs page, and on the social images of the site.",
	},
	partner: {
		name: "Partner",
		price: 250,
		perk: "A large logo with a link and a tagline, here and in the sidebar of the docs.",
	},
	sponsor: { name: "Sponsor", price: 100, perk: "Your company logo here and in the READMEs." },
	backer: { name: "Backer", price: 25, perk: "A larger avatar with your name, and a first reply to your issues." },
	supporter: { name: "Supporter", price: 5, perk: "Your avatar here and in the READMEs." },
};

/**
 * The public sponsors by tier, then the public sponsors who stopped or paid once: "notable" for those who gave $100 or
 * more, "past" for the others.
 */
export type Sponsors = Record<Tier | "notable" | "past", Sponsor[]>;

/**
 * The number of places each row shows. A place with no sponsor stays empty and links to GitHub Sponsors.
 * The premier row has no empty places, so it only shows when it has a sponsor.
 */
export const places = { premier: 0, special: 3, partner: 3, sponsor: 6, people: 16 };

/** How many empty places a row needs after its sponsors, to reach its size. */
export function emptyPlaces(filled: number, size: number) {
	return Math.max(size - filled, 0);
}
