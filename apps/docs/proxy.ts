import { isMarkdownPreferred } from "fumadocs-core/negotiation";
import { NextResponse, type NextRequest } from "next/server";

export const config = { matcher: "/docs/:path*" };

// Agents that send "Accept: text/markdown" get the Markdown version of the same URL.
export function proxy(request: NextRequest) {
	const { pathname } = request.nextUrl;
	if (!isMarkdownPreferred(request) || pathname === "/docs" || pathname.endsWith(".md")) return NextResponse.next();

	return NextResponse.rewrite(new URL(`/llms.mdx${pathname}`, request.nextUrl), { headers: { Vary: "Accept" } });
}
