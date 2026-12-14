export function GET() {
	let count = 0;
	for (let n = 2; n <= 20000; n++) {
		let prime = true;
		for (let d = 2; d * d <= n; d++) {
			if (n % d === 0) {
				prime = false;
				break;
			}
		}
		if (prime) count++;
	}
	return Response.json({ count });
}
