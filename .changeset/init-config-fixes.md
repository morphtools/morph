---
"@morphtools/core": patch
---

Fixes for `morph init`, `morph dev` and agent files from the tests of 0.1.5.

next.config:

- `init` now reads `experimental.goRoutes` only in the object that the config file exports, and adds it only there. Before, another object in the file, such as `const sample = { experimental: { goRoutes: true } }`, counted as enabled, and `init` could add the setting to an object that Next.js never reads.
- A spread after the setting, a condition around `module.exports` or a second export now gives the step by hand. Before, `export default { ...shared }` got a setting that the spread overrode, and `if (x) module.exports = ...; else ...` got it in one branch only.
- A config passed to a plugin as a const, such as `withX(config)`, now gets the setting too, not only `nextConfig`. A config written inside the plugin call, as in `withBundleAnalyzer({ ... })`, still gets the step by hand, which now says why and what to write.
- `goRoutes` in a string or comment of a file that Morph cannot read no longer hides the step by hand.
- `init` warns when the only config file is `next.config.cjs`, which Next.js does not read.
- When `next.config.mts` and a parent config set different `basePath` values, the warning now names the real reason: Next.js reads `next.config.mts` only when Node.js supports TypeScript.

CLI:

- `init` now generates the bindings also when it leaves a step by hand, so `morph check` passes.
- `init` removes the generated files of the last deleted route, as `morph generate` does. Before, it said "already set up" and `morph check` failed with MORPH301.
- `morph dev` and `morph watch` now stop with MORPH502 at start when the npm package and the Go tool have different versions, as `morph generate` does.

Agent files:

- A `CLAUDE.md` link to a file outside the app is accepted only when that file has the Morph section or imports the `AGENTS.md` of the app by its relative path. Claude Code reads a bare `@AGENTS.md` there from the other folder.
- A code fence or raw HTML block on a later line of a list item now belongs to the item, and a fence in a quote or list item ends with it. Before, both could hide the import or give a false "unclosed" step.
- `init --dry-run` now accepts a link to `agents.md` on a volume that ignores letter case, as the real run does.
