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
			</>
		),
		url: "/",
	},
};
