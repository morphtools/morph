import { HomeLayout } from "fumadocs-ui/layouts/home";
import type { ReactNode } from "react";
import { baseLayoutOptions } from "@/lib/shared-layout";

export default function Layout({ children }: { children: ReactNode }) {
	return <HomeLayout {...baseLayoutOptions}>{children}</HomeLayout>;
}
