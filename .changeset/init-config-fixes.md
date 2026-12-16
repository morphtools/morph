---
"@morphtools/core": patch
---

Fixes for `morph init`, `morph dev` and agent files from the tests of 0.1.5.

next.config:

- `init` now reads `experimental.goRoutes` only in the object that the config file exports, and adds it only there. Before, another object in the file, such as `const sample = { experimental: { goRoutes: true } }`, counted as enabled, and `init` could add the setting to an object that Next.js never reads.
- A spread after the setting, a condition around `module.exports` or a second export now gives the step by hand. Before, `export default { ...shared }` got a setting that the spread overrode, and `if (x) module.exports = ...; else ...` got it in one branch only.
- A config passed to a plugin as a const now gets the setting when the const is the only argument of the plugin call, as in `withX(config)`, `withA(withB(config))` or `withX(options)(config)`, and not only for `nextConfig`. Any other call gives the step by hand, which now says why and what to write: a config written inside the plugin call, as in `withBundleAnalyzer({ ... })`, more than one argument, as in `withSentryConfig(config, options)` or `Object.assign({}, base, { ... })`, or a const passed to a plugin factory, as in `withPlugin(options)({ ... })`. Before, `init` could add the setting to the plugin options.
- An exported function, a template literal with a substitution or a call of `eval` anywhere in the file now gives the step by hand. Before, `init` could add the setting to a const that the function does not return, or that a substitution such as `${delete config.experimental}` changes.
- `goRoutes` in a string, a template literal, a regular expression or a comment no longer hides the step by hand. Only `goRoutes` as a property key or a property access in code, as in `goRoutes: true`, `{ goRoutes }` or `config.experimental.goRoutes`, turns the step into a warning, and not in a file with a division, which Morph does not tell from a regular expression for sure.
- Next to the export, a config can now have only imports and `const`, `type` and `interface` declarations as top-level statements. Any other statement, such as `if`, a `function` declaration, `let` or a call, gives the step by hand and makes the settings unknown. Before, `init` changed the export of a CommonJS config that a `return` inside `if` can skip. A statement keyword such as `if`, `return` or `function` and `++` or `--` outside brackets, and a `return` outside a function, count wherever they are, so a line break after a property such as `require("x").default` cannot hide them.
- `goRoutes` in a regular expression or an array no longer hides the step by hand, also after an import without a semicolon, `if (...)`, `break` or a function declaration. A `/` right after a `}` makes the file unreadable, because Morph does not tell a division from a regular expression there.
- A trailing comma after the only argument of a plugin call, as in `withPlugin(nextConfig,)`, no longer gives the step by hand.
- `init` warns when the app folder, or the folder of the config file that Next.js reads, has `next.config.cjs` or `next.config.cts`, which Next.js does not read.
- With `next.config.mts` and a config file in a parent folder, `init` now also asks to add `goRoutes` to the parent file by hand when that file does not set it. Next.js reads the parent file when Node.js runs without TypeScript support, as on Node.js 20. Before, `init` changed only `next.config.mts` and reported success, and `next build` failed.
- A `/` right after `of`, `await` or `yield` that is not a property name now makes the file unreadable, as after a `}`. These words can be the names of variables, so the `/` can be a division, and Morph read it as the start of a regular expression that could hide an early `return`.
- A name in the braces of an import or an export, as in `import { goRoutes } from "./flags.mjs"`, a block label, braces that can be a block and a TypeScript type no longer count as a `goRoutes` property, so they no longer turn the step by hand into a warning.
- `import type` with the braces on the next line is now read like the other multi-line imports.
- When `next.config.mts` and a parent config set different `basePath` values, `init`, `generate` and `check` now give one warning, which names the real reason: Next.js reads `next.config.mts` only when Node.js supports TypeScript. When Morph cannot read the value in the parent config, the warning says so and does not say that the files differ.

CLI:

- `init` now generates the bindings also when it leaves a step by hand, so `morph check` passes.
- `init` removes the generated files of the last deleted route, as `morph generate` does. Before, it said "already set up" and `morph check` failed with MORPH301.
- `morph dev` and `morph watch` now create a generated file again when it is removed while a run writes the generated files. Before, the watcher could take in the removal as its own output and not create the file again until a source changed.
- `morph dev` and `morph watch` now stop with MORPH502 at start when the npm package and the Go tool have different versions, as `morph generate` does.

Agent files:

- A `CLAUDE.md` link to a file outside the app is accepted only when that file has the Morph section or imports the `AGENTS.md` of the app by its relative path. Claude Code reads a bare `@AGENTS.md` there from the other folder.
- A code fence or raw HTML block on a later line of a list item now belongs to the item, also in a list in a quote, and a fence in a quote or list item ends with it. A tab in the indent counts as four columns. Before, these cases could hide the import or give a false "unclosed" step.
- An HTML block such as `<div>` or `</pre>` now holds its lines until a blank line or the end of its quote or list item, also lines such as `> quote` or `- item`. Before, an import in such a line counted.
- The step for a `CLAUDE.md` link to a file in a subfolder of the app no longer says that the file is outside the app.
- `init --dry-run` now accepts a link to `agents.md` on a volume that ignores letter case, as the real run does.
- A `/` right after a `!`, as in the TypeScript `n! / 2`, makes the file unreadable. `goRoutes` in a type with generics or optional properties, or in a destructured parameter, does not count as a key, and an object after `??=`, `||=` or `&&=` counts again.
