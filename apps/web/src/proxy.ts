import { NextResponse, type NextRequest } from "next/server";

export const config = { matcher: "/morph-test/rewrite" };

export function proxy(request: NextRequest) {
	if (process.env.MORPH_FIXTURE !== "1") return NextResponse.next();

	const destination = request.nextUrl.clone();
	destination.pathname = "/api/posts/p1";
	const headers = new Headers(request.headers);
	headers.set("x-fixture-proxy", "rewritten");
	return NextResponse.rewrite(destination, { request: { headers } });
}
