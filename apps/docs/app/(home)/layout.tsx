import { HomeLayout } from "fumadocs-ui/layouts/home";
import type { ReactNode } from "react";
import { baseLayoutOptions } from "@/lib/shared-layout";

export default function Layout({ children }: { children: ReactNode }) {
	return (
		<HomeLayout
			{...baseLayoutOptions}
			links={[
				{ text: "Docs", url: "/docs" },
				{ text: "CLI", url: "/docs/cli" },
				{ text: "Benchmarks", url: "/docs/benchmarks" },
			]}
			// The navigation lines up with the content, which is 75rem wide with its own padding.
			className="[--fd-layout-width:73rem]"
		>
			{children}
		</HomeLayout>
	);
}
