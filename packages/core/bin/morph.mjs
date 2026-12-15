#!/usr/bin/env node
// `morph <args>` runs `go tool morph <args>`. The app's go.mod pins the Morph CLI together with the
// Morph Go library it generates code for, so this launcher never picks a version of its own.
// The one exception is `morph init` in an app that does not declare the tool yet: it runs the Morph
// release of this package with `go run`, and init then declares that same version in go.mod.
import { spawn, spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";

const goDownload = "https://go.dev/dl/";
// The CLI uses Unix process and file APIs, so on Windows `go run` and `go tool` fail with a compile error.
if (process.platform === "win32") {
	console.error(
		"morph: Morph supports macOS and Linux. On Windows, run it inside WSL: https://learn.microsoft.com/windows/wsl/"
	);
	process.exit(1);
}
const args = process.argv.slice(2);
const declared = () => spawnSync("go", ["tool", "-n", "morph"], { stdio: "ignore" }).status === 0;
const bootstrap = args[0] === "init" && !declared();
let command = ["tool", "morph", ...args];
if (bootstrap) {
	const { version } = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8"));
	// 0.0.0 is the version inside the Morph repository, which has no matching release.
	const release = version === "0.0.0" ? "latest" : `v${version}`;
	command = ["run", `github.com/morphtools/morph/cmd/morph@${release}`, ...args];
}

const child = spawn("go", command, { stdio: "inherit" });

// A terminal sends Ctrl+C to the whole process group, so the CLI already receives it. A signal sent
// only to this process (a process manager, `kill`) must reach the CLI too, which stops `morph dev`
// and its `next dev` cleanly. The CLI ignores a repeated signal while it shuts down.
const signals = ["SIGINT", "SIGTERM", "SIGHUP"];
const forward = (signal) => child.kill(signal);
for (const signal of signals) process.on(signal, forward);

child.on("error", (error) => {
	if (error.code === "ENOENT") {
		console.error(`morph: Go is not installed or not on PATH. Install Go from ${goDownload}`);
	} else {
		console.error(`morph: cannot start Go: ${error.message}`);
	}
	process.exit(1);
});

child.on("exit", (code, signal) => {
	for (const name of signals) process.off(name, forward);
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
