import assert from "node:assert/strict";
import { syncBuiltinESMExports } from "node:module";
import { test } from "node:test";
import { setImmediate } from "node:timers/promises";
import { GET } from "../src/app/api/typescript/workflow/route.ts";

test("workflow timers include all serial waits and overlap parallel waits", async (t) => {
	t.mock.timers.enable({ apis: ["setTimeout"] });
	// Refresh the route's named timer import after installing and removing the mock.
	syncBuiltinESMExports();
	t.after(() => {
		t.mock.timers.reset();
		syncBuiltinESMExports();
	});
	for (const [mode, expected] of Object.entries({ db: 5, serial: 15, parallel: 5, api: 40 })) {
		let done = false;
		const response = GET(new Request("http://localhost/api/typescript/workflow?mode=" + mode)).then((result) => {
			done = true;
			return result;
		});
		for (let ms = 1; ms <= expected; ms++) {
			t.mock.timers.tick(1);
			await setImmediate();
			assert.equal(done, ms === expected, `${mode} at ${ms} ms`);
		}
		assert.equal((await response).status, 200);
	}
});
