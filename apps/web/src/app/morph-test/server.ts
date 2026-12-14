import "server-only";
import { cookies } from "next/headers";
import { notFound } from "next/navigation";
import { createServerApi } from "@/morph/tanstack/server";

export function fixtureOrigin() {
	if (process.env.MORPH_FIXTURE !== "1") notFound();
	const origin = process.env.MORPH_ORIGIN;
	if (!origin) throw new Error("Missing MORPH_ORIGIN");

	return origin;
}

export async function serverApi() {
	const origin = fixtureOrigin();
	const session = (await cookies()).get("morph_session")?.value;
	if (session !== "alice" && session !== "bob") notFound();
	return createServerApi({ origin, headers: { cookie: `morph_session=${session}` } });
}
