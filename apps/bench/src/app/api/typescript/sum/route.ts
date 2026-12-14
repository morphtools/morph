export async function POST(request: Request) {
	const { values } = await request.json();
	if (!Array.isArray(values)) return new Response(null, { status: 400 });
	let total = 0;
	for (const value of values) {
		if (!Number.isInteger(value) || value < -2147483648 || value > 2147483647)
			return new Response(null, { status: 400 });
		total += value;
	}
	return Response.json({ total });
}
