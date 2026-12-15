#!/usr/bin/env node
// `morph <args>` runs `go tool morph <args>`. The app's go.mod pins the Morph CLI together with the
// Morph Go library it generates code for, so this launcher never picks a version of its own.
// The one exception is `morph init` in an app that does not declare the tool yet: it builds the Morph
// release of this package with `go install` into a temporary folder and runs it from there, and init
// then declares that same version in go.mod. `go run` would print "exit status 1" after every failing
// init and change every exit code to 1.
import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const goDownload = "https://go.dev/dl/";
// The CLI uses Unix process and file APIs, so on Windows `go run` and `go tool` fail with a compile error.
if (process.platform === "win32") {
	console.error(
		"morph: Morph supports macOS and Linux. On Windows, run it inside WSL: https://learn.microsoft.com/windows/wsl/"
	);
	process.exit(1);
}
const args = process.argv.slice(2);

// goMissing explains that Go is missing. With --json, standard output gets the JSON report of the
// command too, so scripts can always parse it.
function goMissing() {
	const error = `Go is not installed or not on PATH. Install Go from ${goDownload}`;
	console.error(`morph: ${error}`);
	if (args.includes("--json") || args.includes("-json")) {
		let report = { version: 1, error };
		if (args[0] === "init") {
			report = {
				version: 1,
				app: process.cwd(),
				dryRun: args.includes("--dry-run") || args.includes("-dry-run"),
				changes: [],
				manual: [],
				error,
			};
		} else if (["add", "generate", "routes", "check"].includes(args[0])) {
			const fix = `Install Go from ${goDownload} and open a new terminal.`;
			report = { version: 1, operations: [], diagnostics: [{ code: "MORPH500", message: error, fix }] };
		}
		console.log(JSON.stringify(report));
	}
	process.exit(1);
}

const declared = () => spawnSync("go", ["tool", "-n", "morph"], { stdio: "ignore" }).status === 0;
const bootstrap = args[0] === "init" && !declared();
let program = "go";
let command = ["tool", "morph", ...args];
let bin;
if (bootstrap) {
	const { version } = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8"));
	// 0.0.0 is the version inside the Morph repository, which has no matching release.
	const release = version === "0.0.0" ? "latest" : `v${version}`;
	bin = mkdtempSync(join(tmpdir(), "morph-"));
	const install = spawnSync("go", ["install", `github.com/morphtools/morph/cmd/morph@${release}`], {
		stdio: "inherit",
		env: { ...process.env, GOBIN: bin },
	});
	if (install.status !== 0) {
		rmSync(bin, { recursive: true, force: true });
		if (install.error?.code === "ENOENT") goMissing();
		if (install.error) console.error(`morph: cannot start Go: ${install.error.message}`);
		process.exit(install.status ?? 1);
	}
	program = join(bin, "morph");
	command = args;
}
const cleanup = () => bin && rmSync(bin, { recursive: true, force: true });

const child = spawn(program, command, { stdio: "inherit" });

// A terminal sends Ctrl+C to the whole process group, so the CLI already receives it. A signal sent
// only to this process (a process manager, `kill`) must reach the CLI too, which stops `morph dev`
// and its `next dev` cleanly. The CLI ignores a repeated signal while it shuts down.
const signals = ["SIGINT", "SIGTERM", "SIGHUP"];
const forward = (signal) => child.kill(signal);
for (const signal of signals) process.on(signal, forward);

child.on("error", (error) => {
	cleanup();
	if (error.code === "ENOENT" && !bootstrap) goMissing();
	console.error(`morph: cannot start ${bootstrap ? "the Morph CLI" : "Go"}: ${error.message}`);
	process.exit(1);
});

child.on("exit", (code, signal) => {
	for (const name of signals) process.off(name, forward);
	cleanup();
	if (signal) {
		// End with the same signal, so the caller sees how the CLI stopped.
		process.kill(process.pid, signal);
		return;
	}
	// Go exits with 2 when go.mod does not declare the tool, and the CLI exits with 2 on a usage error.
	// `go tool -n` tells the two apart without running the CLI.
	if (code === 2 && !bootstrap && !declared()) {
		console.error(
			"morph: the Morph tool is not declared here. Run morph from the root of the Next.js app. To set up Morph there, run:\n  npx morph init"
		);
	}
	process.exit(code ?? 1);
});
