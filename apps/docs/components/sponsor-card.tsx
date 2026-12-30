import { ArrowRight, Globe } from "lucide-react";
import type { ReactNode } from "react";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "@/components/ui/hover-card";
import { site } from "@/lib/site";
import { type Sponsor, type Tier, tiers } from "@/lib/sponsors";
import { cn } from "@/lib/utils";

type Place = {
	className?: string;
	side?: "top" | "bottom" | "left" | "right";
	children?: ReactNode;
};

const open = { delay: 250, closeDelay: 150 };
const since = new Intl.DateTimeFormat("en", { month: "short", year: "numeric", timeZone: "UTC" });

/** The website without the protocol, "www." or the last slash. */
function hostOf(url: string) {
	return url.replace(/^https?:\/\/(www\.)?/, "").replace(/\/$/, "");
}

/** What a company shows in its place: the logo for the current theme, or the avatar when it has no logo. */
export function SponsorLogo({ sponsor: { name, image, logo, logoDark } }: { sponsor: Sponsor }) {
	if (!logo) return <img src={image} alt={name} className="max-h-[55%] max-w-[70%] rounded-[4px] object-contain" />;
	const size = "max-h-[60%] max-w-[80%] object-contain";
	return (
		<>
			<img src={logo} alt={name} className={cn(size, logoDark && "dark:hidden")} />
			{logoDark && <img src={logoDark} alt={name} className={cn(size, "hidden dark:block")} />}
		</>
	);
}

/** A place with a sponsor. On hover it shows who the sponsor is, their tier and their website. */
export function SponsorPlace({
	sponsor,
	tier,
	className,
	side,
	children,
}: Place & { sponsor: Sponsor; tier: Tier | "past" }) {
	const status =
		tier === "past"
			? sponsor.oneTime
				? "One-time sponsor"
				: "Past sponsor"
			: [tiers[tier].name, sponsor.since && `since ${since.format(new Date(sponsor.since))}`]
					.filter(Boolean)
					.join(", ");

	return (
		<HoverCard>
			<HoverCardTrigger
				href={sponsor.url}
				rel="sponsored noopener"
				aria-label={sponsor.name}
				className={className}
				{...open}
			>
				{children}
			</HoverCardTrigger>
			<HoverCardContent side={side} className="flex w-68 flex-col gap-3">
				<div className="flex items-center gap-3">
					<img src={sponsor.image} alt="" className="size-10 shrink-0 rounded-[10px] bg-muted object-contain" />
					<div className="min-w-0">
						<p className="truncate font-medium">{sponsor.name}</p>
						<p className="truncate text-xs text-muted-foreground">{status}</p>
					</div>
				</div>
				{sponsor.tagline && <p>{sponsor.tagline}</p>}
				{sponsor.description && <p className="line-clamp-3 text-muted-foreground">{sponsor.description}</p>}
				<div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
					{sponsor.website && (
						<a
							href={sponsor.website}
							rel="sponsored noopener"
							className="inline-flex min-w-0 items-center gap-1.5 transition-colors hover:text-foreground"
						>
							<Globe className="size-3.5 shrink-0" aria-hidden="true" />
							<span className="truncate">{hostOf(sponsor.website)}</span>
						</a>
					)}
					<a href={`https://github.com/${sponsor.login}`} className="transition-colors hover:text-foreground">
						@{sponsor.login}
					</a>
				</div>
			</HoverCardContent>
		</HoverCard>
	);
}

/** An empty place. On hover it shows what the tiers that fit it cost and give. */
export function EmptyPlace({ tiers: names, className, side, children }: Place & { tiers: Tier[] }) {
	return (
		<HoverCard>
			<HoverCardTrigger
				href={site.sponsors}
				aria-label={`Become a ${names.map((name) => tiers[name].name.toLowerCase()).join(" or a ")}`}
				className={className}
				{...open}
			>
				{children}
			</HoverCardTrigger>
			<HoverCardContent side={side} className="flex w-68 flex-col gap-3">
				{names.map((name) => (
					<div key={name} className="flex flex-col gap-1">
						<p className="flex items-baseline justify-between gap-3">
							<span className="font-medium">{tiers[name].name}</span>
							<span className="text-xs text-muted-foreground tabular-nums">${tiers[name].price} a month</span>
						</p>
						<p className="text-[0.8125rem] text-muted-foreground">{tiers[name].perk}</p>
					</div>
				))}
				<a
					href={site.sponsors}
					className="text-go-ink inline-flex items-center gap-1.5 text-[0.8125rem] font-medium transition-colors hover:text-foreground"
				>
					Claim this spot
					<ArrowRight className="size-3.5" aria-hidden="true" />
				</a>
			</HoverCardContent>
		</HoverCard>
	);
}
