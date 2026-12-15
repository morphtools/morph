import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as delay } from "node:timers/promises";

const bin = join(import.meta.dirname, "../bin/morph.mjs");
// An app module that declares the Morph tool.
const app = join(import.meta.dirname, "../../../apps/web");
const morph = (args, options) => spawnSync(process.execPath, [bin, ...args], { encoding: "utf8", ...options });
const { version } = JSON.parse(readFileSync(join(import.meta.dirname, "../package.json"), "utf8"));
// The process IDs of the direct children of a process.
const children = (pid) =>
	spawnSync("pgrep", ["-P", String(pid)], { encoding: "utf8" })
		.stdout.split("\n")
		.filter(Boolean);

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

test("explains how to set up Morph outside a module that declares the tool", (t) => {
	const result = morph(["check"], { cwd: tempDir(t) });
	assert.equal(result.status, 2);
	assert.match(result.stderr, /npx morph init/);
});

test("runs init from the Morph release when the app does not declare the tool", (t) => {
	// GOPROXY=off stops go run before it downloads anything, and the error names the module it wanted.
	const env = { ...process.env, GOPROXY: "off", GOFLAGS: "" };
	const result = morph(["init", "--dry-run"], { cwd: tempDir(t), env });
	assert.notEqual(result.status, 0);
	// Inside the repository the version is 0.0.0, and the Version Packages pull request sets the release.
	const release = version === "0.0.0" ? "latest" : `v${version}`;
	assert.ok(result.stderr.includes(`github.com/morphtools/morph/cmd/morph@${release}`), result.stderr);
	assert.doesNotMatch(result.stderr, /not declared/);
});

test("runs init with the declared tool", () => {
	const result = morph(["init", "--dry-run", "--json"], { cwd: app });
	assert.equal(result.status, 0, result.stderr);
	assert.equal(JSON.parse(result.stdout).dryRun, true);
});

test("explains that Go is missing", (t) => {
	const result = morph(["check"], { cwd: app, env: { ...process.env, PATH: tempDir(t) } });
	assert.equal(result.status, 1);
	assert.match(result.stderr, /Go is not installed or not on PATH/);
});

test("explains that Windows is not supported", () => {
	const windows = "data:text/javascript,Object.defineProperty(process, 'platform', { value: 'win32' })";
	const result = spawnSync(process.execPath, ["--import", windows, bin, "init"], { cwd: app, encoding: "utf8" });
	assert.equal(result.status, 1);
	assert.match(result.stderr, /Morph supports macOS and Linux/);
});

test("forwards a termination signal to the CLI", async () => {
	const child = spawn(process.execPath, [bin, "watch"], { cwd: app, stdio: ["ignore", "ignore", "pipe"] });
	let stderr = "";
	child.stderr.on("data", (chunk) => (stderr += chunk));
	const exited = new Promise((resolve) => child.on("exit", (code, signal) => resolve({ code, signal })));
	// Wait until `go tool` has started the CLI as its child, then signal only the launcher.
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
