import type { BaseLayoutProps } from "fumadocs-ui/layouts/shared";
import { Logo } from "@/components/logo";
import { site } from "@/lib/site";

export const baseLayoutOptions: BaseLayoutProps = {
	githubUrl: site.github,
	nav: {
		title: (
			<>
				<Logo className="h-4 w-auto" />
				{site.name}
				<span className="rounded-full border border-border px-1.5 py-px text-[0.625rem] leading-4 font-medium tracking-wide text-muted-foreground uppercase">
					Beta
				</span>
			</>
		),
		url: "/",
	},
};
