---
"@morphtools/core": patch
---

`morph init` no longer skips the Next.js version check. When `next` is not installed and `package.json` has a range that `init` cannot read, such as `*`, `latest`, `catalog:`, a git spec or a URL, `init` stops with exit code 1 before it changes anything and asks you to install the dependencies first. The package manager now runs before `init` creates or changes `go.mod`, so a failing install leaves no Go files behind. The error for a prerelease of 16.5.0 says that prereleases are older than 16.5.0, the error in a subfolder of the app names the app folder, and with `--json` the error is only in the JSON report.
