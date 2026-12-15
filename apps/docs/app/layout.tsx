import { RootProvider } from "fumadocs-ui/provider/next";
import type { Metadata } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import type { ReactNode } from "react";
import { UmamiScripts } from "@/components/analytics/umami-scripts";
import { site } from "@/lib/site";
import { cn } from "@/lib/utils";
import "./global.css";

const geist = Geist({ subsets: ["latin"], variable: "--font-sans" });
const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-mono" });

export const metadata: Metadata = {
	title: { template: `%s | ${site.name}`, default: `${site.name}: Go functions for Next.js` },
	description: site.description,
	metadataBase: new URL(site.url),
	openGraph: { siteName: site.name, type: "website" },
	twitter: { card: "summary_large_image" },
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
