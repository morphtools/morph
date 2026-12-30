import { Heart, Plus } from "lucide-react";
import { EmptyPlace, SponsorLogo, SponsorPlace } from "@/components/sponsor-card";
import { buttonVariants } from "@/components/ui/button";
import { getSponsors } from "@/lib/github-sponsors";
import { site } from "@/lib/site";
import { emptyPlaces, places } from "@/lib/sponsors";
import { cn } from "@/lib/utils";

/**
 * Each tier has its own size and shape: premier and special places are round on the Go side and square on the TypeScript
 * side, like the logo. Special places alternate the two colors of the logo. Past sponsors come last: in color for those
 * who gave $100 or more, small and grey for the others.
 */
const tiers = [
	{
		key: "premier",
		size: places.premier,
		className: "h-20 w-56 rounded-[2.5rem_6px_6px_2.5rem] sm:h-24 sm:w-74",
		empty: "",
	},
	{
		key: "special",
		size: places.special,
		className: "h-16 w-44 rounded-[2rem_6px_6px_2rem] sm:h-19 sm:w-58",
		empty:
			"border-go/55 text-go-ink hover:border-go hover:text-go-ink even:border-ts/65 even:text-ts-ink even:hover:border-ts even:hover:text-ts-ink",
	},
	{ key: "partner", size: places.partner, className: "h-13 w-37.5 rounded-full", empty: "" },
	{ key: "sponsor", size: places.sponsor, className: "h-9.5 w-24 rounded-[5px]", empty: "" },
] as const;

export async function Sponsors() {
	const sponsors = await getSponsors();
	const people = [
		...sponsors.backer.map((person) => ({ person, backer: true })),
		...sponsors.supporter.map((person) => ({ person, backer: false })),
	];

	return (
		<section aria-label="Sponsors" className="landing-container flex flex-col items-center gap-3.5 pb-24 sm:pb-28">
			<p className="mb-4.5 inline-flex items-center gap-1.75 text-sm text-muted-foreground">
				<Heart className="size-3.5 fill-current text-pink-500" aria-hidden="true" />
				Sponsors
			</p>
			<h2 className="display -mt-3 text-center text-4xl sm:text-[2.75rem]">Keep Morph going</h2>
			<p className="max-w-[33em] text-center text-[1.0625rem] leading-relaxed text-pretty text-muted-foreground">
				Morph is free and MIT licensed. Sponsors pay for the time that goes into new features, fixes and docs. Your
				company logo can be here, in the docs and in the READMEs.
			</p>
			<a href={site.sponsors} className={cn(buttonVariants(), "mt-2.5 mb-6 h-11 gap-2 px-5 text-[0.9375rem]")}>
				<Heart className="size-4 fill-current text-pink-400" aria-hidden="true" />
				Become a sponsor
			</a>
			{tiers.map((tier) => {
				const companies = sponsors[tier.key];
				if (companies.length === 0 && tier.size === 0) return null;
				return (
					<div key={tier.key} className="flex flex-wrap items-start justify-center gap-3">
						{companies.map((company) => (
							// The place sets the width, so that a long tagline wraps below it.
							<div key={company.login} className="flex w-min flex-col items-center gap-1.5">
								<SponsorPlace
									sponsor={company}
									tier={tier.key}
									className={cn(
										"grid grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] place-items-center border bg-card",
										tier.className
									)}
								>
									<SponsorLogo sponsor={company} />
								</SponsorPlace>
								{tier.key !== "sponsor" && company.tagline && (
									<p className="text-center text-xs text-balance text-muted-foreground">{company.tagline}</p>
								)}
							</div>
						))}
						{Array.from({ length: emptyPlaces(companies.length, tier.size) }, (_, index) => (
							<EmptyPlace
								key={index}
								tiers={[tier.key]}
								className={cn(
									"grid place-items-center border-[1.5px] border-dashed border-foreground/16 text-foreground/30 transition-colors hover:border-foreground/40 hover:text-foreground/60",
									tier.className,
									tier.empty
								)}
							>
								<Plus className="size-4 stroke-[1.5]" aria-hidden="true" />
							</EmptyPlace>
						))}
					</div>
				);
			})}
			<div className="mt-1.5 flex flex-wrap items-center justify-center gap-2">
				{people.map(({ person, backer }) => (
					<SponsorPlace
						key={person.login}
						sponsor={person}
						tier={backer ? "backer" : "supporter"}
						className="flex items-center gap-2"
					>
						<img
							src={person.image}
							alt={person.showName ? "" : person.name}
							className={cn("rounded-full bg-muted", backer ? "size-8" : "size-6.5")}
						/>
						{person.showName && <span className="mr-1.5 max-w-48 truncate text-sm">{person.name}</span>}
					</SponsorPlace>
				))}
				{Array.from({ length: emptyPlaces(people.length, places.people) }, (_, index) => (
					<EmptyPlace
						key={index}
						tiers={["backer", "supporter"]}
						className="size-6.5 rounded-full border-[1.5px] border-dashed border-foreground/16 transition-colors hover:border-foreground/40"
					/>
				))}
			</div>
			{sponsors.notable.length + sponsors.past.length > 0 && (
				<p className="mt-8 text-[0.8125rem] text-muted-foreground">Past and one-time sponsors</p>
			)}
			{sponsors.notable.length > 0 && (
				<div className="mt-1.5 flex flex-wrap justify-center gap-2.5">
					{sponsors.notable.map((person) => (
						<SponsorPlace key={person.login} sponsor={person} tier="past">
							<img
								src={person.image}
								alt={person.name}
								className="size-10 rounded-full bg-muted opacity-80 transition-opacity hover:opacity-100"
							/>
						</SponsorPlace>
					))}
				</div>
			)}
			{sponsors.past.length > 0 && (
				<div className="mt-1.5 flex flex-wrap justify-center gap-1.5">
					{sponsors.past.map((person) => (
						<SponsorPlace key={person.login} sponsor={person} tier="past">
							<img
								src={person.image}
								alt={person.name}
								className="size-5 rounded-full bg-muted opacity-50 grayscale transition hover:opacity-100 hover:grayscale-0"
							/>
						</SponsorPlace>
					))}
				</div>
			)}
		</section>
	);
}
