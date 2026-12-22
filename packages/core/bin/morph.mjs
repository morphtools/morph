#!/usr/bin/env node
// `morph <args>` runs `go tool morph <args>`. The app's go.mod pins the Morph CLI together with the
// Morph Go library it generates code for, so this launcher never picks a version of its own.
// The one exception is `morph init` in an app that does not declare the tool yet: it builds the Morph
// release of this package with `go install` into a temporary folder and runs it from there, and init
// then declares that same version in go.mod. `go run` would print "exit status 1" after every failing
// init and change every exit code to 1.
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";

const goDownload = "https://go.dev/dl/";
const modulePath = "github.com/morphtools/morph";
const toolPath = `${modulePath}/cmd/morph`;
// The CLI uses Unix process and file APIs, so on Windows `go install` and `go tool` fail with a compile error.
if (process.platform === "win32") {
	console.error(
		"morph: Morph supports macOS and Linux. On Windows, run it inside WSL: https://learn.microsoft.com/windows/wsl/"
	);
	process.exit(1);
}
const args = process.argv.slice(2);
const wantsJSON = args.includes("--json") || args.includes("-json");

// printReport prints the JSON report of the command with an error on standard output for --json,
// so scripts can always parse it.
function printReport(error, fix, code = "MORPH500") {
	if (!wantsJSON) return;
	let report = { version: 1, error };
	if (args[0] === "init") {
		report = {
			version: 1,
			app: process.cwd(),
			dryRun: args.includes("--dry-run") || args.includes("-dry-run"),
			changes: [],
			manual: [],
			warnings: [],
			error,
		};
	} else if (args[0] === "upgrade") {
		report = {
			version: 1,
			app: process.cwd(),
			dryRun: args.includes("--dry-run") || args.includes("-dry-run"),
			from: "",
			to: "",
			changes: [],
			warnings: [],
			error,
		};
	} else if (["add", "adapter", "generate", "routes", "openapi", "check"].includes(args[0])) {
		// The same fields as a diagnostic of the Go CLI. An error without a location has empty ones.
		const diagnostic = { source: "", line: 0, column: 0, code, message: error, fix };
		report = { version: 1, operations: [], diagnostics: [diagnostic] };
	}
	console.log(JSON.stringify(report));
}

// goMissing explains that Go is missing.
function goMissing() {
	const error = `Go is not installed or not on PATH. Install Go from ${goDownload}`;
	console.error(`morph: ${error}`);
	printReport(error, `Install Go from ${goDownload} and open a new terminal.`);
	process.exit(1);
}

// A terminal sends Ctrl+C to the whole process group, so the child already receives it. A signal sent
// only to this process (a process manager, `kill`) must reach the child too, which stops `morph dev`
// and its `next dev` cleanly. The CLI and this launcher ignore a repeated signal while they shut down.
const signals = ["SIGINT", "SIGTERM", "SIGHUP"];

// dev and watch run until they are stopped. Other commands end by themselves, and must finish even
// when their parent dies, as in a build script.
const runsUntilStopped = args[0] === "dev" || args[0] === "watch";
const shells = new Set(["sh", "bash", "dash", "zsh", "ksh", "ash"]);
// A ps that does not answer in time counts as no usable ps.
const psTimeout = 2000;

// watchedParents returns the PID of the parent of this process and, while that process is a shell,
// the PIDs of the processes above it, up to the first one that is not a shell. A package manager
// can run `sh -c 'morph watch; echo done'`, and that shell stays alive when the package manager dies.
function watchedParents() {
	const parents = [process.ppid];
	const ps = spawnSync("ps", ["-A", "-o", "pid=,ppid=,comm="], { encoding: "utf8", timeout: psTimeout });
	if (ps.status !== 0) return parents;
	const table = new Map();
	for (const line of ps.stdout.split("\n")) {
		const match = /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(line);
		// A login shell has a name such as -zsh.
		if (match)
			table.set(Number(match[1]), { ppid: Number(match[2]), name: basename(match[3].trim()).replace(/^-/, "") });
	}
	let pid = process.ppid;
	while (shells.has(table.get(pid)?.name)) {
		pid = table.get(pid).ppid;
		if (pid <= 1 || parents.includes(pid)) break;
		parents.push(pid);
	}
	return parents;
}

// alive reports whether a process runs. A process of another user gives EPERM.
function alive(pid) {
	try {
		process.kill(pid, 0);
		return true;
	} catch (error) {
		return error.code === "EPERM";
	}
}

// anyZombie reports whether ps shows one of pids as a zombie: a process that ended, but that its
// parent has not collected yet. kill(pid, 0) still succeeds for it. Without a usable ps, it
// reports false.
function anyZombie(pids) {
	const ps = spawnSync("ps", ["-o", "stat=", "-p", pids.join(",")], { encoding: "utf8", timeout: psTimeout });
	return ps.stdout?.split("\n").some((stat) => stat.trim().startsWith("Z")) ?? false;
}

// start runs a child process with the signals forwarded to it, and calls done once with
// { code, signal } when it exits or with { error } when it cannot start. "close" comes after
// "exit", when a piped standard error has no more data.
//
// A SIGKILL cannot be forwarded. For dev and watch, when a watched parent of this launcher dies, as
// after a SIGKILL of npm, the launcher stops the child as on SIGTERM. The child also gets a pipe on
// file descriptor 3, named in MORPH_LAUNCHER_FD, whose other end only this process holds: `morph
// dev` and `morph watch` stop when it reaches EOF, so when the launcher dies, even as a zombie.
// `go tool` runs between them, passes the pipe on, and stays alive. Other commands never get it.
function start(program, command, options, done) {
	const env = { ...(options.env ?? process.env) };
	delete env.MORPH_LAUNCHER_FD;
	if (runsUntilStopped) env.MORPH_LAUNCHER_FD = "3";
	const stdio = runsUntilStopped ? ["inherit", "inherit", "inherit", "pipe"] : "inherit";
	const child = spawn(program, command, { stdio, ...options, env });
	// A process that the child started and that kept the pipe must not keep this process waiting.
	child.on("exit", () => child.stdio[3]?.destroy());
	let finished = false;
	// The handlers stay until this process exits, so a copy of the signal that comes after the child
	// ended, as from npm or the terminal, cannot kill this process with the default action.
	const forward = (signal) => {
		if (!finished) child.kill(signal);
	};
	for (const signal of signals) process.on(signal, forward);
	let orphaned;
	if (runsUntilStopped) {
		const [parent, ...ancestors] = watchedParents();
		// When the parent of this process ends, this process gets a new parent at once. An ancestor
		// above a shell can end and stay a zombie, so ps checks its state, once a second because ps
		// costs more than the other checks.
		let ticks = 0;
		orphaned = setInterval(() => {
			const checkZombies = ancestors.length > 0 && ++ticks % 5 === 0;
			if (process.ppid === parent && ancestors.every(alive) && !(checkZombies && anyZombie(ancestors))) return;
			clearInterval(orphaned);
			child.kill("SIGTERM");
		}, 200);
		orphaned.unref();
	}
	const finish = (result) => {
		if (finished) return;
		finished = true;
		clearInterval(orphaned);
		done(result);
	};
	child.on("error", (error) => finish({ error }));
	child.on("close", (code, signal) => finish({ code, signal }));
	return child;
}

// exit ends the launcher like the child ended. With the same signal, the caller sees how it stopped.
function exit({ code, signal }) {
	if (signal) {
		process.removeAllListeners(signal);
		process.kill(process.pid, signal);
		return;
	}
	process.exit(code ?? 1);
}

const declared = () => spawnSync("go", ["tool", "-n", "morph"], { stdio: "ignore" }).status === 0;
const { version } = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8"));
// The package manager that started the launcher, or undefined for npm and for none.
const agent = ["pnpm", "yarn", "bun"].find((name) => process.env.npm_config_user_agent?.startsWith(`${name}/`));

// setupCommand sets up Morph with the package manager that started the launcher, as the docs write it.
// It names the package: without @morphtools/core installed, `npx morph` can run an unrelated npm
// package named morph.
function setupCommand() {
	const runners = { pnpm: "pnpm dlx", yarn: "yarn dlx", bun: "bunx" };
	return `${runners[agent] ?? "npx"} @morphtools/core@latest init`;
}

// directives returns the directives of go.mod in the current folder as [verb, ...fields], with the
// verb of a block on each of its lines, or [] without go.mod.
function directives(file = "go.mod") {
	let text;
	try {
		text = readFileSync(file, "utf8");
	} catch {
		return [];
	}
	const result = [];
	let block;
	for (const line of text.split("\n")) {
		const fields = line
			.replace(/\/\/.*/, "")
			// Go also accepts a block without a space before the parenthesis, as in require(.
			.replace(/^(\s*\w+)\(\s*$/, "$1 (")
			.trim()
			.split(/\s+/)
			.filter(Boolean)
			.map((field) => field.replace(/^"(.*)"$/, "$1"));
		if (fields.length === 0) continue;
		if (block && fields[0] === ")") block = undefined;
		else if (block) result.push([block, ...fields]);
		else if (fields[1] === "(") block = fields[0];
		else result.push(fields);
	}
	return result;
}

// declaresTool reports whether go.mod in the current folder declares the Morph tool.
const declaresTool = () => directives().some(([verb, path]) => verb === "tool" && path === toolPath);

// hidingWorkspace returns the go.work file that hides the Morph tool: go.mod in the current folder
// declares the tool, but Go uses a workspace whose use directives do not list this folder. It
// returns "" otherwise, also when the workspace lists this folder and Go fails for another reason.
function hidingWorkspace() {
	if (!declaresTool()) return "";
	const work = spawnSync("go", ["env", "GOWORK"], { encoding: "utf8" }).stdout?.trim() ?? "";
	if (work === "" || work === "off") return "";
	const here = realpathSync(process.cwd());
	const listed = directives(work).some(([verb, dir]) => {
		if (verb !== "use" || !dir) return false;
		try {
			return realpathSync(resolve(dirname(work), dir)) === here;
		} catch {
			return false;
		}
	});
	return listed ? "" : work;
}

// explainWorkspace explains a go.work that hides the Morph tool and exits like `go tool`.
function explainWorkspace(work) {
	const error = `Go uses the workspace ${work}, which does not list this module, so Go does not see the Morph tool that go.mod declares.`;
	const fix = "Run go work use . here to add this module to the workspace, or set GOWORK=off for Morph.";
	console.error(`morph: ${error} ${fix}`);
	printReport(error, fix);
	process.exit(2);
}

// The lockfiles of the package managers, in the order of the Go CLI.
const lockfiles = [
	["pnpm-lock.yaml", "pnpm"],
	["yarn.lock", "yarn"],
	["bun.lock", "bun"],
	["bun.lockb", "bun"],
	["package-lock.json", "npm"],
];

// initCommand runs the installed morph init with the package manager of the app, as the Go CLI
// chooses it: the nearest lockfile, then the package manager that started the launcher, then npm.
function initCommand() {
	let manager;
	for (let dir = process.cwd(); !manager; dir = dirname(dir)) {
		manager = lockfiles.find(([file]) => existsSync(join(dir, file)))?.[1];
		if (dirname(dir) === dir) break;
	}
	manager ??= agent;
	const commands = { pnpm: "pnpm exec morph init", yarn: "yarn morph init", bun: "bun run morph init" };
	return commands[manager] ?? "npx --no morph init";
}

// newer reports whether release a comes after release b. Both are X.Y.Z with an optional prerelease,
// compared as semantic versions.
function newer(a, b) {
	const [mainA, preA] = a.split(/-(.*)/s);
	const [mainB, preB] = b.split(/-(.*)/s);
	const numbersA = mainA.split(".").map(Number);
	const numbersB = mainB.split(".").map(Number);
	for (let i = 0; i < 3; i++) if (numbersA[i] !== numbersB[i]) return numbersA[i] > numbersB[i];
	if (!preA || !preB) return Boolean(preB);
	const idsA = preA.split(".");
	const idsB = preB.split(".");
	for (let i = 0; i < Math.min(idsA.length, idsB.length); i++) {
		const [x, y] = [idsA[i], idsB[i]];
		if (x === y) continue;
		const [numericX, numericY] = [/^\d+$/.test(x), /^\d+$/.test(y)];
		// Numeric identifiers sort before text and compare as numbers.
		if (numericX && numericY && x.length !== y.length) return x.length > y.length;
		if (numericX !== numericY) return numericY;
		return x > y;
	}
	return idsA.length > idsB.length;
}

const releaseVersion = /^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/;
const pseudoVersion = /\d{14}-[0-9a-f]{12}$/;

// checkVersions stops with MORPH502 when this package is newer than the Morph release that go.mod
// requires. The Go tool of an older release may not compare the versions in every command, and the
// launcher runs it without a check of its own. When go.mod is newer, the Go tool reports MORPH502
// itself, for every Morph package, so the launcher leaves that case to it. A local replacement, a
// pseudo version or a missing require skip the check, as in the Go CLI. The version 0.0.0 inside the
// Morph repository is never newer.
function checkVersions() {
	const mod = directives();
	if (mod.some(([verb, path]) => verb === "replace" && path === modulePath)) return;
	const required = mod.find(([verb, path]) => verb === "require" && path === modulePath)?.[2] ?? "";
	if (!releaseVersion.test(required) || pseudoVersion.test(required) || !newer(version, required.slice(1))) return;
	const message = `@morphtools/core ${version} is installed, but go.mod requires Morph ${required}.`;
	const fix = `Run ${initCommand()} to install @morphtools/core@${required.slice(1)}. Or run go get -tool ${toolPath}@v${version} to update the Go tool.`;
	console.error(`MORPH502 ${message}\n${fix}`);
	printReport(message, fix, "MORPH502");
	process.exit(1);
}

// Help, version, init and upgrade do not need matching versions: init and upgrade are the fix. The editor runs `go tool
// morph packages` without the launcher. Arguments after -- belong to next dev.
const own = args.includes("--") ? args.slice(0, args.indexOf("--")) : args;
const wantsHelp = own.some((arg) => ["-h", "-help", "--help"].includes(arg));
if (["add", "adapter", "generate", "routes", "openapi", "check", "watch", "dev"].includes(args[0]) && !wantsHelp)
	checkVersions();

if (args[0] === "init" && !declared()) {
	const work = hidingWorkspace();
	if (work) explainWorkspace(work);
	// 0.0.0 is the version inside the Morph repository, which has no matching release.
	const release = version === "0.0.0" ? "latest" : `v${version}`;
	const bin = mkdtempSync(join(tmpdir(), "morph-"));
	const cleanup = () => rmSync(bin, { recursive: true, force: true });
	// Without --json, the output of go install reaches the terminal at once, so a slow first download
	// shows its `go: downloading` lines. With --json, it reaches the terminal only when it fails: init
	// --json must print nothing but its JSON object, also to a tool that reads both streams. A JSON
	// report gets the error lines of Go.
	let stderr = "";
	const install = start(
		"go",
		["install", `github.com/morphtools/morph/cmd/morph@${release}`],
		{ stdio: ["inherit", "inherit", "pipe"], env: { ...process.env, GOBIN: bin } },
		(result) => {
			if (result.error || result.signal || result.code !== 0) {
				cleanup();
				if (result.error?.code === "ENOENT") goMissing();
				if (wantsJSON) process.stderr.write(stderr);
				if (result.signal) return exit(result);
				let error = stderr
					.split("\n")
					.filter((line) => line.trim() && !line.startsWith("go: downloading "))
					.join("\n");
				if (result.error) {
					error = `cannot start Go: ${result.error.message}`;
					console.error(`morph: ${error}`);
				}
				printReport(error || `go install exited with code ${result.code}`);
				return exit({ code: result.error ? 1 : result.code });
			}
			start(join(bin, "morph"), args, {}, (cli) => {
				cleanup();
				if (cli.error) {
					console.error(`morph: cannot start the Morph CLI: ${cli.error.message}`);
					return exit({ code: 1 });
				}
				exit(cli);
			});
		}
	);
	install.stderr?.on("data", (chunk) => {
		if (!wantsJSON) process.stderr.write(chunk);
		stderr += chunk;
	});
} else {
	start("go", ["tool", "morph", ...args], {}, (result) => {
		if (result.error) {
			if (result.error.code === "ENOENT") goMissing();
			console.error(`morph: cannot start Go: ${result.error.message}`);
			return exit({ code: 1 });
		}
		// Go exits with 2 when go.mod does not declare the tool, and the CLI exits with 2 on a usage error.
		// `go tool -n` tells the two apart without running the CLI.
		if (result.code === 2 && !declared()) {
			const work = hidingWorkspace();
			if (work) explainWorkspace(work);
			// go.mod declares the tool, so Go failed for another reason and its own error explains it.
			if (declaresTool()) return exit(result);
			console.error(
				`morph: the Morph tool is not declared here. Run morph from the root of the Next.js app. To set up Morph there, run:\n  ${setupCommand()}`
			);
			printReport(
				"The Morph tool is not declared here.",
				`Run morph from the root of the Next.js app. To set up Morph there, run ${setupCommand()}.`
			);
		}
		exit(result);
	});
}
