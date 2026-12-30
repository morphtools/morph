"use client";

import { Heart, Plus } from "lucide-react";
import { useEffect, useState } from "react";
import { EmptyPlace, SponsorPlace } from "@/components/sponsor-card";
import { site } from "@/lib/site";
import { emptyPlaces, places, type Sponsor } from "@/lib/sponsors";
import { cn } from "@/lib/utils";

/** How long each special sponsor stays in view before the next one. */
const interval = 6000;

/**
 * The sponsors on each docs page: under the table of contents on wide screens, and at the bottom of the sidebar on the
 * others. Premier sponsors always show, above the others. One special sponsor shows at a time. With two or more, they
 * take turns. With one or none, the place does not change.
 */
export function DocsSponsors({
	premier,
	special,
	partner,
	className,
}: {
	premier: Sponsor[];
	special: Sponsor[];
	partner: Sponsor[];
	className?: string;
}) {
	const [current, setCurrent] = useState(0);
	const [paused, setPaused] = useState(false);

	useEffect(() => {
		if (special.length < 2 || paused) return undefined;
		if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return undefined;
		const timer = setInterval(() => setCurrent((index) => (index + 1) % special.length), interval);
		return () => clearInterval(timer);
	}, [paused, special.length]);

	// The list can get shorter after the site reads GitHub again, so the index wraps.
	const shown = special[current % Math.max(special.length, 1)];
	// The same outlines as the places on the home page: dashed while empty, solid with a sponsor.
	// The round side is half the height, not "full": an infinite radius scales the 6px corners down to 0, and then Safari
	// on 3x screens does not draw the right edge of the dashed border.
	const slot =
		"mt-3.5 grid h-21 grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] place-items-center rounded-[2.625rem_6px_6px_2.625rem]";
	const empty = "border-[1.5px] border-dashed transition-colors";

	return (
		<div
			className={cn("text-sm", className)}
			onMouseEnter={() => setPaused(true)}
			onMouseLeave={() => setPaused(false)}
			onFocus={() => setPaused(true)}
			onBlur={() => setPaused(false)}
		>
			<a
				href={site.sponsors}
				className="text-fd-muted-foreground hover:text-fd-foreground mx-auto flex w-fit items-center gap-1.5 text-[0.8125rem] transition-colors"
			>
				<Heart className="size-3.5 fill-current text-pink-500" aria-hidden="true" />
				<span className="underline decoration-foreground/25 underline-offset-4">Sponsors</span>
			</a>
			{premier.map((company) => (
				<SponsorPlace
					key={company.login}
					sponsor={company}
					tier="premier"
					side="left"
					className="bg-fd-card mt-3.5 grid h-26 grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] place-items-center rounded-[3.25rem_6px_6px_3.25rem] border"
				>
					<img
						src={company.image}
						alt={company.name}
						className="max-h-[55%] max-w-[70%] rounded-[4px] object-contain"
					/>
				</SponsorPlace>
			))}
			{shown ? (
				<SponsorPlace
					key={shown.login}
					sponsor={shown}
					tier="special"
					side="left"
					className={cn(slot, "bg-fd-card border")}
				>
					<img src={shown.image} alt={shown.name} className="max-h-[50%] max-w-[65%] rounded-[4px] object-contain" />
				</SponsorPlace>
			) : (
				<EmptyPlace
					tiers={["special"]}
					side="left"
					className={cn(slot, empty, "border-go/55 text-go-ink hover:border-go")}
				>
					<Plus className="size-4 stroke-[1.5]" aria-hidden="true" />
				</EmptyPlace>
			)}
			{special.length > 1 && (
				<div className="mt-2.5 flex justify-center gap-1.5">
					{special.map((company, index) => (
						<button
							key={company.login}
							type="button"
							aria-label={`Show ${company.name}`}
							aria-current={index === current}
							onClick={() => setCurrent(index)}
							className={cn(
								"h-1.5 rounded-full transition-[width,background-color]",
								index === current ? "w-4 bg-foreground/55" : "w-1.5 bg-foreground/20"
							)}
						/>
					))}
				</div>
			)}
			<div className="mt-3 grid grid-cols-3 gap-2">
				{partner.map((company) => (
					<SponsorPlace
						key={company.login}
						sponsor={company}
						tier="partner"
						side="left"
						className="bg-fd-card grid h-8 place-items-center border odd:rounded-full even:rounded-[4px]"
					>
						<img
							src={company.image}
							alt={company.name}
							className="max-h-[55%] max-w-[70%] rounded-[3px] object-contain"
						/>
					</SponsorPlace>
				))}
				{Array.from({ length: emptyPlaces(partner.length, places.partner) }, (_, index) => (
					<EmptyPlace
						key={index}
						tiers={["partner"]}
						side="left"
						className={cn(
							"grid h-8 place-items-center border-foreground/16 text-foreground/30 odd:rounded-full even:rounded-[4px] hover:border-foreground/40 hover:text-foreground/60",
							empty
						)}
					>
						<Plus className="size-3.5 stroke-[1.5]" aria-hidden="true" />
					</EmptyPlace>
				))}
			</div>
		</div>
	);
}
