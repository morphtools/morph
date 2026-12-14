export function GET() {
	const items = [];
	for (let id = 0; id < 256; id++) items.push({ id, name: `item-${id}`, price: (id * 17) % 1000 });
	return Response.json({ items });
}
