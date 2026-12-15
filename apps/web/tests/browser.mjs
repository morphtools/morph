import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";
import { counters, origin, request } from "./fixture.mjs";

test("hydrate once and update the browser cache through a Server Action", async () => {
	const browser = await chromium.launch();
	try {
		const context = await browser.newContext();
		await context.addCookies([{ name: "morph_session", value: "alice", url: origin }]);
		const page = await context.newPage();
		const calls = [];
		page.on("request", (req) => {
			if (req.url().startsWith(origin + "/api/posts/")) calls.push(req.url());
		});
		const before = await counters();
		await page.goto(origin + "/morph-test");
		const heading = page.getByRole("heading", { level: 1 });
		const previous = await heading.innerText();
		async function rename(title) {
			await page.getByLabel("Title").fill(title);
			await page.getByRole("button", { name: "Rename" }).click();
		}
		// Chromium sends Sec-Fetch-Site: same-origin, so the write reaches input validation.
		const sameOrigin = await page.evaluate(async () => {
			const response = await fetch("/api/posts/p1", {
				method: "PATCH",
				headers: { "Content-Type": "application/json" },
				body: "{}",
			});
			return { status: response.status, body: await response.json() };
		});
		assert.equal(sameOrigin.status, 400);
		assert.equal(sameOrigin.body.error.code, "INVALID_INPUT");
		calls.length = 0;
		await rename("  ");
		await page.getByRole("alert").filter({ hasText: "Enter a title" }).waitFor();
		assert.equal((await counters()).reads, before.reads + 1);
		const title = "Action " + crypto.randomUUID();
		try {
			await rename(title);
			await page.getByRole("heading", { name: title }).waitFor();
			assert.deepEqual(calls, []);
			assert.deepEqual(
				(await context.cookies()).filter((cookie) => cookie.name.startsWith("morph_")).map((cookie) => cookie.name),
				["morph_session"]
			);
			const post = await (await request("/api/posts/p1", "alice")).json();
			assert.equal(post.title, title);
		} finally {
			await rename(previous);
			await page.getByRole("heading", { name: previous }).waitFor();
		}
		await page.route("**/api/posts/p1", (route) => route.fulfill({ json: { id: "p1", title: 42 } }));
		await page.getByRole("button", { name: "Reload" }).click();
		await page.getByRole("alert").filter({ hasText: "Incompatible response" }).waitFor();
		assert.equal(await heading.innerText(), previous);
	} finally {
		await browser.close();
	}
});
