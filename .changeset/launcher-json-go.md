---
"@morphtools/core": patch
---

The `morph` launcher now prints a JSON report on standard output when Go is missing and the command has `--json`, in the format of that command, next to the message on standard error. The exit code stays 1. `npx morph init` in an app without the Morph tool now builds the release with `go install` into a temporary folder instead of `go run`, so a failing `init` no longer prints an extra `exit status 1` line and keeps its exit code, for example 2 for a wrong option.
