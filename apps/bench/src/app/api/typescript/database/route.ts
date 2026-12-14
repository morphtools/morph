import { Pool } from "pg";

const lookupSQL = "SELECT id, price, name FROM bench_products WHERE id = $1";
const mixedSQL = "SELECT id, price, name FROM bench_products WHERE id >= $1 ORDER BY id LIMIT 64";

type Product = { id: number; price: number; name: string };
let pool: Pool | undefined;

export async function GET(request: Request) {
	const params = new URL(request.url).searchParams;
	const mode = params.get("mode");
	const raw = params.get("id");
	const id = Number(raw);
	if (
		params.size !== 2 ||
		(mode !== "lookup" && mode !== "mixed") ||
		!Number.isInteger(id) ||
		String(id) !== raw ||
		id < 1 ||
		id > 90000
	) {
		return new Response(null, { status: 400 });
	}

	const connectionString = process.env.MORPH_BENCH_DATABASE_URL;
	if (!connectionString) return new Response(null, { status: 500 });
	pool ??= new Pool({ connectionString, max: 16 });
	const { rows } = await pool.query<Product>({
		name: mode === "lookup" ? "bench-product-by-id" : "bench-products-from-id",
		text: mode === "lookup" ? lookupSQL : mixedSQL,
		values: [id],
	});
	if (mode === "lookup") {
		if (rows.length !== 1) return new Response(null, { status: 500 });
		return Response.json(rows[0]);
	}

	if (rows.length !== 64) return new Response(null, { status: 500 });
	const items = [];
	for (const row of rows) {
		if (row.id !== id + items.length || row.price !== row.id % 1000 || row.name !== `item-${row.id}`) {
			return new Response(null, { status: 500 });
		}
		items.push({ id: row.id, name: row.name.toUpperCase(), total: row.price * 3 });
	}
	return Response.json({ items });
}
