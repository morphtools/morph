---
"@morphtools/core": patch
---

`init` saves the exact version of each Morph package in `package.json`, such as `"@morphtools/core": "0.1.8"`, not `^0.1.8`. Before, an install without the lockfile or an update of the dependencies could install a newer npm package than the Go tool in `go.mod`, and the commands stopped with MORPH502. `init` now also prints the output of the package manager only when it fails. On success, its warnings were about the other dependencies of the app, such as the ESLint peer ranges of a new `create-next-app` project, and looked like a Morph error.

Docs and the AGENTS.md section:

- The AGENTS.md section says to put a Server Component that calls a route inside `<Suspense>`, because with Cache Components `next build` fails without it. Calling routes explains this under the Server Component example.
- llms.txt says that the setup is complete after `morph check`, and that the agent adds routes only when the user asks.
- Behavior to know and the `dev` command say that a route file that you create yourself can answer 404 for about a second in `next dev`, and that a route with a Go compile error answers with the HTML error page of Next.js and status 500. All error responses says how the client reports it.
- The CLI page says which paths its commands print in an app without a `src` folder.
