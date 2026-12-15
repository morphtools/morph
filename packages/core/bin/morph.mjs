#!/usr/bin/env node
// `morph <args>` runs `go tool morph <args>`. The app's go.mod pins the Morph CLI together with the
// Morph Go library it generates code for, so this launcher never picks a version of its own.
import { spawn, spawnSync } from "node:child_process";

const goDownload = "https://go.dev/dl/";
const addTool = "go get -tool github.com/morphtools/morph/cmd/morph@latest";

const child = spawn("go", ["tool", "morph", ...process.argv.slice(2)], { stdio: "inherit" });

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
	if (code === 2 && spawnSync("go", ["tool", "-n", "morph"], { stdio: "ignore" }).status !== 0) {
		console.error(
			`morph: the Morph tool is not declared here. Run morph from the folder that contains go.mod. To declare the tool, run there:\n  ${addTool}`
		);
	}
	process.exit(code ?? 1);
});
