import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import {
	chmodSync,
	copyFileSync,
	existsSync,
	mkdirSync,
	mkdtempSync,
	readFileSync,
	realpathSync,
	rmSync,
	writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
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

// The Morph CLI among the children of `go tool`. Before it, `go tool` can run the compiler and the linker.
const cliOf = (tool) =>
	children(tool).find(
		(pid) => basename(spawnSync("ps", ["-o", "comm=", "-p", pid], { encoding: "utf8" }).stdout.trim()) === "morph"
	);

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

// npmEnv is the environment of a launcher that npm or npx started.
const npmEnv = () => {
	const env = { ...process.env };
	delete env.npm_config_user_agent;
	return env;
};

test("explains how to set up Morph outside a module that declares the tool", (t) => {
	const cwd = tempDir(t);
	const env = npmEnv();
	const result = morph(["check"], { cwd, env });
	assert.equal(result.status, 2);
	// `npx morph` without @morphtools/core installed can run an unrelated npm package named morph.
	assert.ok(result.stderr.includes("\n  npx @morphtools/core@latest init\n"), result.stderr);
	assert.equal(result.stdout, "");

	// With --json, standard output has the JSON report of the command.
	const check = morph(["check", "--json"], { cwd, env });
	assert.equal(check.status, 2);
	assert.ok(check.stderr.includes("npx @morphtools/core@latest init"), check.stderr);
	// The keys and their order are those of a Go diagnostic.
	assert.deepEqual(Object.keys(JSON.parse(check.stdout).diagnostics[0]), [
		"source",
		"line",
		"column",
		"code",
		"message",
		"fix",
	]);
	assert.deepEqual(JSON.parse(check.stdout), {
		version: 1,
		operations: [],
		diagnostics: [
			{
				source: "",
				line: 0,
				column: 0,
				code: "MORPH500",
				message: "The Morph tool is not declared here.",
				fix: "Run morph from the root of the Next.js app. To set up Morph there, run npx @morphtools/core@latest init.",
			},
		],
	});
	for (const command of ["add", "generate", "routes", "openapi"]) {
		const report = JSON.parse(morph([command, "--json"], { cwd, env }).stdout);
		assert.equal(report.diagnostics[0].message, "The Morph tool is not declared here.", command);
	}
	// upgrade gives the fields of its own report.
	const upgrade = JSON.parse(morph(["upgrade", "--dry-run", "--json"], { cwd, env }).stdout);
	assert.deepEqual(
		{ ...upgrade, app: "" },
		{
			version: 1,
			app: "",
			dryRun: true,
			from: "",
			to: "",
			changes: [],
			warnings: [],
			error: "The Morph tool is not declared here.",
		}
	);
});

test("gives the setup command of the package manager that runs the launcher", (t) => {
	const cwd = tempDir(t);
	for (const [agent, command] of [
		["pnpm/10.20.0 npm/? node/v26.0.0 darwin arm64", "pnpm dlx @morphtools/core@latest init"],
		["yarn/4.10.0 npm/? node/v26.0.0 darwin arm64", "yarn dlx @morphtools/core@latest init"],
		["bun/1.3.0 npm/? node/v26.0.0 darwin arm64", "bunx @morphtools/core@latest init"],
		["npm/11.6.0 node/v26.0.0 darwin arm64 workspaces/false", "npx @morphtools/core@latest init"],
	]) {
		const env = { ...process.env, npm_config_user_agent: agent };
		const result = morph(["check"], { cwd, env });
		assert.ok(result.stderr.includes(`\n  ${command}\n`), result.stderr);
		const report = JSON.parse(morph(["check", "--json"], { cwd, env }).stdout);
		assert.ok(report.diagnostics[0].fix.endsWith(`run ${command}.`), report.diagnostics[0].fix);
	}
});

test("explains a Go workspace that does not use the app module", (t) => {
	// A go.work in a parent folder lists only the Go backend, and the app module declares the tool.
	const root = tempDir(t);
	const cwd = join(root, "web");
	mkdirSync(cwd);
	writeFileSync(join(root, "go.mod"), "module example.test/backend\n\ngo 1.27\n");
	writeFileSync(join(root, "go.work"), "go 1.27\n\nuse .\n");
	writeFileSync(
		join(cwd, "go.mod"),
		`module example.test/web\n\ngo 1.27\n\nrequire github.com/morphtools/morph v${version} // indirect\n\ntool (\n\tgithub.com/morphtools/morph/cmd/morph\n)\n`
	);
	const env = { ...npmEnv(), GOWORK: "", GOFLAGS: "" };
	const work = spawnSync("go", ["env", "GOWORK"], { cwd, env, encoding: "utf8" }).stdout.trim();
	assert.ok(work.endsWith("go.work"), work);
	const result = morph(["check"], { cwd, env });
	assert.equal(result.status, 2);
	assert.ok(result.stderr.includes(work), result.stderr);
	assert.match(result.stderr, /go work use \./);
	assert.match(result.stderr, /GOWORK=off/);
	assert.doesNotMatch(result.stderr, /not declared|init/);

	const check = morph(["check", "--json"], { cwd, env });
	assert.equal(check.status, 2);
	const [diagnostic] = JSON.parse(check.stdout).diagnostics;
	assert.equal(diagnostic.code, "MORPH500");
	assert.ok(diagnostic.message.includes(work), diagnostic.message);
	assert.match(diagnostic.fix, /go work use \..*GOWORK=off/);

	// init cannot help: it finds the tool in go.mod and reports that Morph is already set up.
	const init = morph(["init", "--json"], { cwd, env });
	assert.equal(init.status, 2);
	assert.ok(JSON.parse(init.stdout).error.includes(work), init.stdout);
});

test("runs init from the Morph release when the app does not declare the tool", (t) => {
	// GOPROXY=off stops go install before it downloads anything, and the error names the module it wanted.
	const env = { ...process.env, GOPROXY: "off", GOFLAGS: "" };
	const result = morph(["init", "--dry-run"], { cwd: tempDir(t), env });
	assert.notEqual(result.status, 0);
	// Inside the repository the version is 0.0.0, and the Version Packages pull request sets the release.
	const release = version === "0.0.0" ? "latest" : `v${version}`;
	assert.ok(result.stderr.includes(`github.com/morphtools/morph/cmd/morph@${release}`), result.stderr);
	assert.doesNotMatch(result.stderr, /not declared/);
});

test("runs the init release without the exit status line of go run", (t) => {
	// A fake go: the app does not declare the tool, and go install puts a CLI that fails with exit
	// code 2 into GOBIN.
	const path = tempDir(t);
	const cli = '#!/bin/sh\necho "init failed" >&2\nexit 2\n';
	const go = `#!/bin/sh
case "$1" in
tool) exit 1 ;;
install) printf '%s' '${cli}' > "$GOBIN/morph" && chmod +x "$GOBIN/morph" && echo "$GOBIN" > "${path}/gobin" ;;
*) exit 3 ;;
esac
`;
	writeFileSync(join(path, "go"), go);
	chmodSync(join(path, "go"), 0o755);
	const result = morph(["init", "--json"], { cwd: tempDir(t), env: { ...process.env, PATH: `${path}:/bin:/usr/bin` } });
	assert.equal(result.status, 2, result.stderr);
	assert.equal(result.stderr, "init failed\n");
	const gobin = readFileSync(join(path, "gobin"), "utf8").trim();
	assert.equal(existsSync(gobin), false, "the temporary GOBIN is still there");
});

// fakeGo puts a go command into a new folder: `go tool` fails, as in an app that does not declare the
// tool, and `go install` runs the given shell code.
function fakeGo(t, install) {
	const path = tempDir(t);
	writeFileSync(
		join(path, "go"),
		`#!/bin/sh\ncase "$1" in\ntool) exit 1 ;;\ninstall) ${install} ;;\n*) exit 3 ;;\nesac\n`
	);
	chmodSync(join(path, "go"), 0o755);
	return { path, env: { ...process.env, PATH: `${path}:/bin:/usr/bin` } };
}

test("hides the output of go install for init --json when it succeeds", (t) => {
	const cli = '#!/bin/sh\necho "{}"\n';
	const { env } = fakeGo(
		t,
		`echo "go: downloading example.com/x v1.0.0" >&2; printf '%s' '${cli}' > "$GOBIN/morph" && chmod +x "$GOBIN/morph"`
	);
	const cwd = tempDir(t);
	const result = morph(["init", "--json"], { cwd, env });
	assert.equal(result.status, 0, result.stderr);
	assert.equal(result.stderr, "");
	assert.equal(result.stdout, "{}\n");

	// Without --json, the progress lines show.
	const plain = morph(["init"], { cwd, env });
	assert.equal(plain.status, 0, plain.stderr);
	assert.equal(plain.stderr, "go: downloading example.com/x v1.0.0\n");
});

test("prints the JSON report of init when go install fails", (t) => {
	const message = "go: github.com/morphtools/morph/cmd/morph@v9.9.9: module lookup disabled by GOPROXY=off";
	const { path, env } = fakeGo(
		t,
		`echo "$GOBIN" > "$(dirname "$0")/gobin"; echo "go: downloading example.com/x v1.0.0" >&2; echo "${message}" >&2; exit 1`
	);
	const cwd = tempDir(t);
	const result = morph(["init", "--json"], { cwd, env });
	assert.equal(result.status, 1, result.stderr);
	assert.ok(result.stderr.includes(message), result.stderr);
	assert.ok(result.stderr.includes("go: downloading example.com/x v1.0.0"), result.stderr);
	const report = JSON.parse(result.stdout);
	assert.deepEqual(
		{ ...report, app: "" },
		{ version: 1, app: "", dryRun: false, changes: [], manual: [], warnings: [], error: message }
	);
	assert.equal(
		existsSync(readFileSync(join(path, "gobin"), "utf8").trim()),
		false,
		"the temporary GOBIN is still there"
	);

	// Without --json, standard output stays empty.
	const plain = morph(["init"], { cwd, env });
	assert.equal(plain.status, 1);
	assert.equal(plain.stdout, "");
});

test("stops go install on a signal and removes the temporary GOBIN", async (t) => {
	const { path, env } = fakeGo(
		t,
		`echo $$ > "$(dirname "$0")/pid"; echo "$GOBIN" > "$(dirname "$0")/gobin"; exec sleep 30`
	);
	const child = spawn(process.execPath, [bin, "init"], { cwd: tempDir(t), env, stdio: "ignore" });
	const exited = new Promise((resolve) => child.on("exit", (code, signal) => resolve({ code, signal })));
	const started = Date.now();
	while (!existsSync(join(path, "gobin"))) {
		assert.ok(Date.now() - started < 10_000, "go install did not start");
		await delay(50);
	}
	const pid = Number(readFileSync(join(path, "pid"), "utf8"));
	t.after(() => {
		try {
			process.kill(pid, "SIGKILL");
		} catch {}
	});
	await delay(100);
	child.kill("SIGTERM");
	assert.deepEqual(await exited, { code: null, signal: "SIGTERM" });
	assert.equal(
		existsSync(readFileSync(join(path, "gobin"), "utf8").trim()),
		false,
		"the temporary GOBIN is still there"
	);
	assert.throws(() => process.kill(pid, 0), { code: "ESRCH" }, "go install is still running");
});

test("runs init with the declared tool", () => {
	const result = morph(["init", "--dry-run", "--json"], { cwd: app });
	assert.equal(result.status, 0, result.stderr);
	assert.equal(JSON.parse(result.stdout).dryRun, true);
});

test("explains that Go is missing", (t) => {
	const env = { ...process.env, PATH: tempDir(t) };
	const result = morph(["check"], { cwd: app, env });
	assert.equal(result.status, 1);
	assert.match(result.stderr, /Go is not installed or not on PATH/);
	assert.equal(result.stdout, "");

	// With --json, standard output has the JSON report of the command.
	const error = "Go is not installed or not on PATH. Install Go from https://go.dev/dl/";
	const check = morph(["check", "--json"], { cwd: app, env });
	assert.equal(check.status, 1);
	assert.match(check.stderr, /Go is not installed or not on PATH/);
	// The keys and their order are those of a Go diagnostic.
	assert.deepEqual(Object.keys(JSON.parse(check.stdout).diagnostics[0]), [
		"source",
		"line",
		"column",
		"code",
		"message",
		"fix",
	]);
	assert.deepEqual(JSON.parse(check.stdout), {
		version: 1,
		operations: [],
		diagnostics: [
			{
				source: "",
				line: 0,
				column: 0,
				code: "MORPH500",
				message: error,
				fix: "Install Go from https://go.dev/dl/ and open a new terminal.",
			},
		],
	});
	const cwd = tempDir(t);
	const init = morph(["init", "--dry-run", "--json"], { cwd, env });
	assert.equal(init.status, 1);
	const report = JSON.parse(init.stdout);
	assert.equal(realpathSync(report.app), realpathSync(cwd));
	assert.deepEqual(
		{ ...report, app: "" },
		{ version: 1, app: "", dryRun: true, changes: [], manual: [], warnings: [], error }
	);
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
	while (!children(child.pid).some(cliOf)) {
		assert.ok(Date.now() - started < 30_000, "the CLI did not start");
		await delay(100);
	}
	// Give the CLI time to install its signal handlers.
	await delay(300);
	child.kill("SIGTERM");
	assert.deepEqual(await exited, { code: 0, signal: null }, stderr);
});

// alive reports whether a process is running.
function alive(pid) {
	try {
		process.kill(pid, 0);
		return true;
	} catch {
		return false;
	}
}

// waitFor polls until check returns a truthy value and returns it.
async function waitFor(check, message, timeout = 30_000) {
	const started = Date.now();
	for (;;) {
		const value = check();
		if (value) return value;
		assert.ok(Date.now() - started < timeout, message);
		await delay(100);
	}
}

test("stops the CLI when the parent of the launcher dies", async (t) => {
	// A shell starts the launcher, as npm does, and gets SIGKILL.
	const parent = spawn("sh", ["-c", `"${process.execPath}" "${bin}" watch & wait`], { cwd: app, stdio: "ignore" });
	const exited = new Promise((resolve) => parent.on("exit", resolve));
	t.after(() => parent.kill("SIGKILL"));
	const launcher = Number(await waitFor(() => children(parent.pid)[0], "the launcher did not start"));
	const cli = Number(await waitFor(() => children(launcher).map(cliOf).find(Boolean), "the CLI did not start"));
	t.after(() => {
		for (const pid of [launcher, cli]) if (alive(pid)) process.kill(pid, "SIGKILL");
	});
	parent.kill("SIGKILL");
	await exited;
	await waitFor(() => !alive(launcher) && !alive(cli), "the launcher or the CLI is still running");
});

test("gives the CLI a pipe, and the CLI stops when the launcher dies", async (t) => {
	const child = spawn(process.execPath, [bin, "watch"], { cwd: app, stdio: "ignore" });
	const exited = new Promise((resolve) => child.on("exit", resolve));
	t.after(() => child.kill("SIGKILL"));
	const tool = Number(await waitFor(() => children(child.pid)[0], "go tool did not start"));
	const cli = Number(await waitFor(() => cliOf(tool), "the CLI did not start"));
	t.after(() => {
		for (const pid of [tool, cli]) if (alive(pid)) process.kill(pid, "SIGKILL");
	});
	child.kill("SIGKILL");
	await exited;
	await waitFor(() => !alive(tool) && !alive(cli), "go tool or the CLI is still running");
});

// fakeTool puts a go command into a new folder that runs the given shell code for `go tool morph`.
function fakeTool(t, code) {
	const path = tempDir(t);
	writeFileSync(join(path, "go"), `#!/bin/sh\n${code}\n`);
	chmodSync(join(path, "go"), 0o755);
	return { path, env: { ...process.env, PATH: `${path}:/bin:/usr/bin` } };
}

test("gives the pipe only to dev and watch", (t) => {
	const { env } = fakeTool(t, 'echo "${MORPH_LAUNCHER_FD-unset}"; [ -S /dev/fd/3 ] && echo socket; true');
	// A variable from elsewhere, such as the environment of the launcher, does not reach the CLI.
	const inherited = { ...env, MORPH_LAUNCHER_FD: "9" };
	for (const command of ["dev", "watch"]) {
		const result = morph([command], { cwd: tempDir(t), env: inherited });
		assert.equal(result.stdout, "3\nsocket\n", command);
	}
	for (const command of ["check", "generate", "init", "routes", "add"]) {
		const result = morph([command], { cwd: tempDir(t), env: inherited });
		assert.equal(result.stdout, "unset\n", command);
	}
});

test("exits like the CLI when more copies of a stop signal come while it exits", async (t) => {
	// A terminal sends Ctrl-C to the whole process group, and npm forwards its copy too, so the
	// launcher can get the signal again after the CLI has stopped.
	const dir = tempDir(t);
	const { env } = fakeTool(t, `trap 'exit 0' INT; echo ready > "${dir}/ready"; while :; do sleep 0.01; done`);
	for (let run = 0; run < 5; run++) {
		const child = spawn(process.execPath, [bin, "watch"], { cwd: dir, env, stdio: "ignore" });
		t.after(() => child.kill("SIGKILL"));
		let result;
		child.on("exit", (code, signal) => (result = { code, signal }));
		await waitFor(() => existsSync(join(dir, "ready")), "the CLI did not start");
		rmSync(join(dir, "ready"));
		while (!result) {
			child.kill("SIGINT");
			await new Promise(setImmediate);
		}
		assert.deepEqual(result, { code: 0, signal: null }, `run ${run}`);
	}
});

test("lets a short command finish when the parent of the launcher dies", async (t) => {
	const dir = tempDir(t);
	const { env } = fakeTool(t, `echo $$ > "${dir}/pid"; sleep 1; echo finished > "${dir}/finished"`);
	const parent = spawn("sh", ["-c", `"${process.execPath}" "${bin}" check & wait`], { cwd: dir, env, stdio: "ignore" });
	const exited = new Promise((resolve) => parent.on("exit", resolve));
	t.after(() => parent.kill("SIGKILL"));
	await waitFor(() => existsSync(join(dir, "pid")), "the CLI did not start");
	parent.kill("SIGKILL");
	await exited;
	await waitFor(() => existsSync(join(dir, "finished")), "the CLI did not finish", 10_000);
});

test("stops the CLI when the CLI has not started yet and the launcher dies", async (t) => {
	// go tool can take a while to build the CLI: the launcher dies before the CLI starts.
	const go = spawnSync("sh", ["-c", "command -v go"], { encoding: "utf8" }).stdout.trim();
	const dir = tempDir(t);
	const { path } = fakeTool(t, `echo $$ > "${dir}/pid"; sleep 1; exec "${go}" "$@"`);
	const env = { ...process.env, PATH: `${path}:${process.env.PATH}` };
	const child = spawn(process.execPath, [bin, "watch"], { cwd: app, env, stdio: "ignore" });
	const exited = new Promise((resolve) => child.on("exit", resolve));
	t.after(() => child.kill("SIGKILL"));
	const tool = Number(
		await waitFor(() => existsSync(join(dir, "pid")) && readFileSync(join(dir, "pid"), "utf8"), "go did not start")
	);
	t.after(() => {
		const cli = cliOf(tool);
		for (const pid of [tool, cli]) if (pid && alive(Number(pid))) process.kill(Number(pid), "SIGKILL");
	});
	child.kill("SIGKILL");
	await exited;
	// go tool ends when the CLI ends.
	await waitFor(() => !alive(tool), "go tool or the CLI is still running", 60_000);
});

test("stops the CLI when a package manager with a shell between it and the launcher dies", async (t) => {
	// As npm runs `sh -c 'morph watch; echo done'`: the shell does not exec the launcher, and stays
	// alive when npm dies.
	const script = `"${process.execPath}" "${bin}" watch; echo done`;
	const manager = spawn(
		process.execPath,
		[
			"-e",
			`require("node:child_process").spawn("sh", ["-c", ${JSON.stringify(script)}], { stdio: "inherit" }); setInterval(() => {}, 60_000);`,
		],
		{ cwd: app, stdio: "ignore" }
	);
	const exited = new Promise((resolve) => manager.on("exit", resolve));
	t.after(() => manager.kill("SIGKILL"));
	const shell = Number(await waitFor(() => children(manager.pid)[0], "the shell did not start"));
	const launcher = Number(await waitFor(() => children(shell)[0], "the launcher did not start"));
	const cli = Number(await waitFor(() => children(launcher).map(cliOf).find(Boolean), "the CLI did not start"));
	t.after(() => {
		for (const pid of [shell, launcher, cli]) if (alive(pid)) process.kill(pid, "SIGKILL");
	});
	manager.kill("SIGKILL");
	await exited;
	await waitFor(
		() => !alive(launcher) && !alive(cli) && !alive(shell),
		"the shell, the launcher or the CLI is still running"
	);
});

test("stops the CLI when the launcher dies and its parent does not collect it", async (t) => {
	// The launcher stays a zombie while its parent, here perl, does not wait for it, and kill(pid, 0)
	// still succeeds for a zombie. A zombie has closed its files, so the pipe of the CLI reaches EOF.
	const parent = spawn(
		"perl",
		[
			"-e",
			'my $pid = fork; if (!$pid) { exec @ARGV; exit 1 } $| = 1; print "$pid\\n"; sleep 60',
			process.execPath,
			bin,
			"watch",
		],
		{ cwd: app, stdio: ["ignore", "pipe", "ignore"] }
	);
	t.after(() => parent.kill("SIGKILL"));
	let output = "";
	parent.stdout.on("data", (chunk) => (output += chunk));
	const launcher = Number(await waitFor(() => output.trim(), "perl did not start the launcher"));
	const cli = Number(await waitFor(() => children(launcher).map(cliOf).find(Boolean), "the CLI did not start"));
	t.after(() => {
		if (alive(cli)) process.kill(cli, "SIGKILL");
	});
	const zombie = () =>
		spawnSync("ps", ["-o", "stat=", "-p", String(launcher)], { encoding: "utf8" })
			.stdout.trim()
			.startsWith("Z");
	process.kill(launcher, "SIGKILL");
	await waitFor(zombie, "the launcher is not a zombie");
	await waitFor(() => !alive(cli), "the CLI is still running");
	assert.ok(zombie(), "perl collected the launcher");
});

test("stops the CLI when a package manager behind a shell dies and its parent does not collect it", async (t) => {
	// The package manager stays a zombie while its parent, here perl, does not wait for it, and
	// kill(pid, 0) still succeeds for a zombie.
	const script = `"${process.execPath}" "${bin}" watch; echo done`;
	const manager = `require("node:child_process").spawn("sh", ["-c", ${JSON.stringify(script)}], { stdio: "inherit" }); setInterval(() => {}, 60_000);`;
	const parent = spawn(
		"perl",
		[
			"-e",
			'my $pid = fork; if (!$pid) { exec @ARGV; exit 1 } $| = 1; print "$pid\\n"; sleep 60',
			process.execPath,
			"-e",
			manager,
		],
		{ cwd: app, stdio: ["ignore", "pipe", "ignore"] }
	);
	t.after(() => parent.kill("SIGKILL"));
	let output = "";
	parent.stdout.on("data", (chunk) => (output += chunk));
	const pid = Number(await waitFor(() => output.trim(), "perl did not start the package manager"));
	const shell = Number(await waitFor(() => children(pid)[0], "the shell did not start"));
	const launcher = Number(await waitFor(() => children(shell)[0], "the launcher did not start"));
	const cli = Number(await waitFor(() => children(launcher).map(cliOf).find(Boolean), "the CLI did not start"));
	t.after(() => {
		for (const child of [shell, launcher, cli]) if (alive(child)) process.kill(child, "SIGKILL");
	});
	const zombie = () =>
		spawnSync("ps", ["-o", "stat=", "-p", String(pid)], { encoding: "utf8" })
			.stdout.trim()
			.startsWith("Z");
	process.kill(pid, "SIGKILL");
	await waitFor(zombie, "the package manager is not a zombie");
	await waitFor(() => !alive(launcher) && !alive(cli), "the launcher or the CLI is still running");
	assert.ok(zombie(), "perl collected the package manager");
});

// launcherOf copies the launcher into a new package folder with the given version, and returns a
// function that runs it.
function launcherOf(t, packageVersion) {
	const pkg = tempDir(t);
	mkdirSync(join(pkg, "bin"));
	copyFileSync(bin, join(pkg, "bin/morph.mjs"));
	writeFileSync(join(pkg, "package.json"), JSON.stringify({ name: "@morphtools/core", version: packageVersion }));
	return (args, options) =>
		spawnSync(process.execPath, [join(pkg, "bin/morph.mjs"), ...args], { encoding: "utf8", ...options });
}

// appWith returns a new folder with the given go.mod.
function appWith(t, goMod) {
	const dir = tempDir(t);
	writeFileSync(join(dir, "go.mod"), goMod);
	return dir;
}

const toolLine = "tool github.com/morphtools/morph/cmd/morph\n";
// requiring is a go.mod that requires the given Morph version and declares the tool.
const requiring = (required) =>
	`module web\n\ngo 1.27\n\nrequire github.com/morphtools/morph ${required}\n\n${toolLine}`;

test("leaves other Go errors to Go when the workspace lists the app module", (t) => {
	// go.work lists the app, but its go line is older than the go line of the app module, so Go fails
	// for a reason that has nothing to do with the use directives.
	const root = tempDir(t);
	const cwd = join(root, "web");
	mkdirSync(cwd);
	writeFileSync(join(root, "go.work"), "go 1.21\n\nuse ./web\n");
	writeFileSync(
		join(cwd, "go.mod"),
		`module example.test/web\n\ngo 1.27\n\nrequire github.com/morphtools/morph v${version} // indirect\n\ntool github.com/morphtools/morph/cmd/morph\n`
	);
	const env = { ...npmEnv(), GOWORK: "", GOFLAGS: "", GOTOOLCHAIN: "local", GOPROXY: "off" };
	for (const command of ["check", "init"]) {
		const result = morph([command], { cwd, env });
		assert.notEqual(result.status, 0, command);
		assert.doesNotMatch(result.stderr, /does not list this module|not declared/, command);
	}
});

test("stops with MORPH502 when the npm package is newer than the Go tool in go.mod", (t) => {
	// The Go tool of an older release may not compare the versions, so the launcher does it before
	// it runs Go. The fake go reports that it ran.
	const { env: fake } = fakeTool(t, "echo go ran");
	const env = { ...fake };
	delete env.npm_config_user_agent;
	const run = launcherOf(t, "0.1.7");
	const cwd = appWith(
		t,
		`module web\n\ngo 1.27\n\nrequire github.com/morphtools/morph v0.1.6 // indirect\n\n${toolLine}`
	);
	const message = "@morphtools/core 0.1.7 is installed, but go.mod requires Morph v0.1.6.";
	const fix =
		"Run npx --no morph init to install @morphtools/core@0.1.6. Or run go get -tool github.com/morphtools/morph/cmd/morph@v0.1.7 to update the Go tool.";
	for (const command of ["dev", "watch", "generate", "check", "routes", "openapi", "add"]) {
		const result = run([command], { cwd, env });
		assert.equal(result.status, 1, command);
		assert.equal(result.stdout, "", command);
		assert.equal(result.stderr, `MORPH502 ${message}\n${fix}\n`, command);
	}
	// The JSON report of a command with diagnostics has the diagnostic of the Go CLI.
	const check = run(["check", "--json"], { cwd, env });
	assert.equal(check.status, 1);
	assert.deepEqual(JSON.parse(check.stdout), {
		version: 1,
		operations: [],
		diagnostics: [{ source: "", line: 0, column: 0, code: "MORPH502", message, fix }],
	});
	// init aligns the versions, and help and version do not use them.
	for (const args of [["init"], ["version"], ["--version"], ["help"], ["--help"], ["check", "--help"], []]) {
		assert.equal(run(args, { cwd, env }).stdout, "go ran\n", args.join(" "));
	}
	// The fix uses the package manager of the app.
	writeFileSync(join(cwd, "pnpm-lock.yaml"), "");
	assert.match(run(["dev"], { cwd, env }).stderr, /^Run pnpm exec morph init to install/m);
});

test("leaves other version differences to the Go tool", (t) => {
	const { env } = fakeTool(t, "echo go ran");
	for (const [launcher, goMod] of [
		// The same release.
		["0.1.6", requiring("v0.1.6")],
		// The Go tool is newer and reports MORPH502 itself, with the adapters too.
		["0.1.6", requiring("v0.1.7")],
		["0.1.7-rc.1", requiring("v0.1.7")],
		// A pseudo version, a local replacement and a module without the require have no release to compare.
		["0.1.7", requiring("v0.1.7-0.20260101120000-0123456789ab")],
		["0.1.7", `${requiring("v0.1.6")}\nreplace github.com/morphtools/morph => ../morph\n`],
		["0.1.7", `${requiring("v0.1.6")}\nreplace (\n\tgithub.com/morphtools/morph v0.1.6 => ../morph\n)\n`],
		["0.1.7", `module web\n\ngo 1.27\n\n${toolLine}`],
		// The version of the package inside the Morph repository.
		["0.0.0", requiring("v0.1.6")],
	]) {
		const result = launcherOf(t, launcher)(["dev"], { cwd: appWith(t, goMod), env });
		assert.equal(result.stdout, "go ran\n", `${launcher}: ${goMod}`);
	}
	// Without go.mod in the folder, Go explains the problem.
	assert.equal(launcherOf(t, "0.1.7")(["check"], { cwd: tempDir(t), env }).stdout, "go ran\n");
});

test("compares prereleases and require blocks as Go does", (t) => {
	const { env } = fakeTool(t, "echo go ran");
	for (const [launcher, required] of [
		["0.1.7-rc.1", "v0.1.6"],
		["0.1.7", "v0.1.7-rc.1"],
		["0.1.7-rc.10", "v0.1.7-rc.9"],
		["0.1.7-rc.1", "v0.1.7-1"],
		["0.1.7-rc.1.1", "v0.1.7-rc.1"],
	]) {
		const goMod = `module web\n\ngo 1.27\n\nrequire (\n\texample.com/other v1.0.0\n\tgithub.com/morphtools/morph ${required} // indirect\n)\n\n${toolLine}`;
		const result = launcherOf(t, launcher)(["check"], { cwd: appWith(t, goMod), env });
		assert.equal(result.status, 1, `${launcher} ${required}`);
		assert.match(result.stderr, new RegExp(`^MORPH502 @morphtools/core ${launcher} is installed`), launcher);
	}
	// Go also accepts a block without a space before the parenthesis.
	const goMod = `module web\n\ngo 1.27\n\nrequire(\n\tgithub.com/morphtools/morph v0.1.6 // indirect\n)\n\n${toolLine}`;
	assert.equal(launcherOf(t, "0.1.7")(["check"], { cwd: appWith(t, goMod), env }).status, 1);
});
