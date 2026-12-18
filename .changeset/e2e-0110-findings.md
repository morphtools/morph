---
"@morphtools/core": patch
---

`npx @morphtools/core init --json` now prints the output of `go install` only when it fails. Without `--json`, the output still shows while `go install` runs. Before, the first run on a machine printed `go: downloading github.com/morphtools/morph` on standard error, so a tool that read both streams of `init --json` got text before the JSON object.

When `add` refuses a route that conflicts with an existing route, its diagnostic now points to the function of the existing route, not to line 1 of its file.

`morph check` now fails with `MORPH500` when `basePath` or `trailingSlash` in `next.config` and in `morph.config.json` are surely different. Before, it only warned, so `morph check && next build` shipped a client whose calls all failed. `add`, `generate`, `dev` and `watch` still only warn.

A `MORPH105` conflict between two TypeScript names of the client now says that it is about the client name or namespace, such as `The client namespace posts.details of posts.details.details conflicts with details at ...`, because the URLs of the two routes can differ. The `MORPH401` texts of `add` are clearer too: a conflict with the same method and URL names the existing operation, and a name conflict names the client name of the new route.

With a `basePath`, the messages of `add`, `generate`, `check` and `dev` show route URLs with the base path, as Next.js serves them. `morph add --help` explains `METHOD`, `PATH`, the options and the field types. A decode error for a large integer names the JSON field in its Go tag hint, such as `json:"count,string"`.

The Morph section that `init` writes to AGENTS.md now uses the package manager of the lockfile, such as `pnpm exec morph routes --json` in a pnpm app. Before, it always used `npx`.

Docs:

- After you delete the last Go file of a folder, the terminal can show other errors than `PageNotFoundError`, and the warning `Could not map nextjs.org/go` of Next.js.
- After you delete a route file or change the signature of a route function, the other routes in the folder can answer 500 for a short time. After a rename, Next.js can rarely print a Turbopack `FATAL` error and keep running.
- While a route has a Go compile error, Next.js can show its error page for a page in dev too.
- In production, route folders share in-memory data only through one variable in a package that they all import, such as a package in `internal/`. The Morph section of AGENTS.md says this too.
- The `%ZZ` status 500 in production also happens with Next.js 16.5.3.
- Installation shows the init command for scripts and coding agents, with `-y` and `--json`.
- The install commands of `@morphtools/swr` and `@morphtools/tanstack` use `--save-exact`, and the pnpm, Yarn and Bun variants of the docs use the exact flag of each package manager.
- After you delete the client folder in dev, Next.js can print `Module not found: Can't resolve '@/morph'` until Morph writes it again.
- In dev, a new or renamed `Middleware` takes effect one or two seconds after the save. Production is not affected.
- A header such as `Location` needs the base path, because Morph does not add it. A route file should not have the name of its folder.
- A test that imports the client needs a runner such as Vitest, which reads TypeScript and the `@/` alias.
- llms.txt says that `init` adds `@AGENTS.md` to CLAUDE.md, and that VS Code users run "Go: Restart Language Server" once.
- A rename also renames the result type whose name comes from the old function name, such as `ByIdResult`.
- `add` accepts a lower-case method, and `npx --no morph --help` prints the help of npm: use `npx --no morph help`.
