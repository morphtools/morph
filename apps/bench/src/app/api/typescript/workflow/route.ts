import { setTimeout as delay } from "node:timers/promises";

export async function GET(request: Request) {
	const query = 5;
	const values: number[] = [];
	switch (new URL(request.url).searchParams.get("mode")) {
		case "db":
			values.push(await delay(query, 1));
			break;
		case "serial":
			for (let i = 1; i <= 3; i++) values.push(await delay(query, i));
			break;
		case "parallel":
			values.push(...(await Promise.all([1, 2, 3].map((i) => delay(query, i)))));
			break;
		case "api":
			values.push(await delay(40, 1));
			break;
		default:
			return new Response(null, { status: 400 });
	}
	return Response.json({ values });
}
