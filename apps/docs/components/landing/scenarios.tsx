"use client";

import { Tabs } from "@base-ui/react/tabs";
import { type ReactNode, useEffect, useRef, useState } from "react";

/** A vertical list of things to try. The first one plays when it scrolls into view, the others when selected. */
export function Scenarios({ items }: { items: { title: string; summary: string; content: ReactNode }[] }) {
	const root = useRef<HTMLDivElement>(null);
	const [seen, setSeen] = useState(false);

	useEffect(() => {
		const observer = new IntersectionObserver(([entry]) => entry?.isIntersecting && setSeen(true), { threshold: 0.35 });
		if (root.current) observer.observe(root.current);
		return () => observer.disconnect();
	}, []);

	return (
		<Tabs.Root
			ref={root}
			defaultValue={0}
			orientation="vertical"
			data-seen={seen || undefined}
			className="scenarios mt-12 grid gap-x-14 gap-y-6 sm:mt-14 lg:grid-cols-[21rem_1fr]"
		>
			<Tabs.List className="grid content-start gap-1 sm:grid-cols-2 lg:grid-cols-1">
				{items.map(({ title, summary }, index) => (
					<Tabs.Tab
						key={title}
						value={index}
						className="rounded-[1.625rem] px-5.5 py-4 text-start text-[0.9375rem] leading-normal text-muted-foreground transition-colors outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50 data-active:bg-muted"
					>
						<span className="block text-[1.0625rem] font-medium text-foreground">{title}</span>
						{summary}
					</Tabs.Tab>
				))}
			</Tabs.List>
			<div className="min-w-0 lg:min-h-[32rem]">
				{items.map(({ title, content }, index) => (
					<Tabs.Panel key={title} value={index} className="grid min-w-0 gap-3 outline-none">
						{content}
					</Tabs.Panel>
				))}
			</div>
		</Tabs.Root>
	);
}
