import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";

const bin = join(import.meta.dirname, "../bin/morph.mjs");
// An app module that declares the Morph tool.
const app = join(import.meta.dirname, "../../../apps/web");
const morph = (args, options) => spawnSync(process.execPath, [bin, ...args], { encoding: "utf8", ...options });

function tempDir(t) {
	const dir = mkdtempSync(join(tmpdir(), "morph-bin-"));
	t.after(() => rmSync(dir, { recursive: true, force: true }));
	return dir;
}

test("runs the Go tool that go.mod declares with the given arguments", () => {
	const result = morph(["routes", "--json"], { cwd: app });
	assert.equal(result.status, 0, result.stderr);
	const report = JSON.parse(result.stdout);
	assert.ok(report.operations.some((operation) => operation.name === "posts.byId"));
});

test("keeps the CLI exit code and output of a usage error", () => {
	const result = morph(["unknown-command"], { cwd: app });
	assert.equal(result.status, 2);
	assert.match(result.stderr, /Usage: morph <command>/);
	assert.doesNotMatch(result.stderr, /not declared/);
});

test("explains how to declare the tool outside a module that declares it", (t) => {
	const result = morph(["check"], { cwd: tempDir(t) });
	assert.equal(result.status, 2);
	assert.match(result.stderr, /go get -tool github\.com\/morphtools\/morph\/cmd\/morph@latest/);
});

test("explains that Go is missing", (t) => {
	const result = morph(["check"], { cwd: app, env: { ...process.env, PATH: tempDir(t) } });
	assert.equal(result.status, 1);
	assert.match(result.stderr, /Go is not installed or not on PATH/);
});

test("forwards a termination signal to the CLI", async () => {
	const child = spawn(process.execPath, [bin, "watch"], { cwd: app, stdio: ["ignore", "ignore", "pipe"] });
	let stderr = "";
	child.stderr.on("data", (chunk) => (stderr += chunk));
	const exited = new Promise((resolve) => child.on("exit", (code, signal) => resolve({ code, signal })));
	// Wait until `go tool` has started the CLI as its child, then signal only the launcher.
	const children = (pid) =>
		spawnSync("pgrep", ["-P", String(pid)], { encoding: "utf8" })
			.stdout.split("\n")
			.filter(Boolean);
	const started = Date.now();
	while (children(child.pid).flatMap(children).length === 0) {
		assert.ok(Date.now() - started < 30_000, "the CLI did not start");
		await delay(100);
	}
	// Give the CLI time to install its signal handlers.
	await delay(300);
	child.kill("SIGTERM");
	assert.deepEqual(await exited, { code: 0, signal: null }, stderr);
});
