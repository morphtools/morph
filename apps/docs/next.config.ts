import { createMDX } from "fumadocs-mdx/next";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
	async rewrites() {
		return [{ source: "/docs/:path*.md", destination: "/llms.mdx/docs/:path*" }];
	},
	async redirects() {
		return [{ source: "/docs", destination: "/docs/introduction", permanent: true }];
	},
};

export default createMDX()(nextConfig);
