import { RootProvider } from "fumadocs-ui/provider/next";
import type { Metadata, Viewport } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import type { ReactNode } from "react";
import { UmamiScripts } from "@/components/analytics/umami-scripts";
import { sharedOpenGraph } from "@/lib/metadata";
import { site } from "@/lib/site";
import { cn } from "@/lib/utils";
import "./global.css";

const geist = Geist({ subsets: ["latin"], variable: "--font-sans" });
const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-mono" });

export const metadata: Metadata = {
	metadataBase: new URL(site.url),
	title: { template: `%s | ${site.title}`, default: site.title },
	description: site.description,
	applicationName: site.name,
	keywords: site.keywords,
	authors: [{ name: site.author }],
	creator: site.author,
	publisher: site.author,
	category: "technology",
	openGraph: { ...sharedOpenGraph, type: "website" },
	twitter: { card: "summary_large_image" },
};

export const viewport: Viewport = {
	themeColor: [
		{ media: "(prefers-color-scheme: light)", color: "#ffffff" },
		{ media: "(prefers-color-scheme: dark)", color: "#0a0a0a" },
	],
};

export default function RootLayout({ children }: { children: ReactNode }) {
	return (
		<html lang="en" className={cn("font-sans", geist.variable, geistMono.variable)} suppressHydrationWarning>
			<body className="flex min-h-screen flex-col">
				<RootProvider>{children}</RootProvider>
				<UmamiScripts />
			</body>
		</html>
	);
}
