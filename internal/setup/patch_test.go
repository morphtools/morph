package setup

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNextConfig(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{
			"create-next-app",
			"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  /* config options here */\n};\n\nexport default nextConfig;\n",
			"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  /* config options here */\n  experimental: { goRoutes: true }\n};\n\nexport default nextConfig;\n",
		},
		{
			"existing experimental object",
			"const nextConfig = {\n\treactStrictMode: true,\n\texperimental: {\n\t\tviewTransition: true,\n\t},\n};\nmodule.exports = nextConfig;\n",
			"const nextConfig = {\n\treactStrictMode: true,\n\texperimental: {\n\t\tgoRoutes: true,\n\t\tviewTransition: true,\n\t},\n};\nmodule.exports = nextConfig;\n",
		},
		{"empty experimental object", "export default { experimental: {} };\n", "export default { experimental: { goRoutes: true } };\n"},
		{"inline default export", "export default { reactStrictMode: true };\n", "export default { experimental: { goRoutes: true }, reactStrictMode: true };\n"},
		{"empty CommonJS export", "module.exports = {};\n", "module.exports = { experimental: { goRoutes: true } };\n"},
		{"empty multiline object", "const nextConfig = {\n};\nexport default nextConfig;\n", "const nextConfig = {\n  experimental: { goRoutes: true }\n};\nexport default nextConfig;\n"},
		{"already enabled", "export default { experimental: { goRoutes: true } };\n", "export default { experimental: { goRoutes: true } };\n"},
		{
			"comment mentions goRoutes",
			"const nextConfig = {\n  // goRoutes and experimental: { } go here\n};\nexport default nextConfig;\n",
			"const nextConfig = {\n  // goRoutes and experimental: { } go here\n  experimental: { goRoutes: true }\n};\nexport default nextConfig;\n",
		},
		{"CRLF", "const nextConfig = {\r\n  reactStrictMode: true,\r\n};\r\nexport default nextConfig;\r\n", "const nextConfig = {\r\n  experimental: { goRoutes: true },\r\n  reactStrictMode: true,\r\n};\r\nexport default nextConfig;\r\n"},
		// A comment at the top of the object stays at the top.
		{"CRLF after a comment", "const nextConfig = {\r\n  /* config options here */\r\n  reactStrictMode: true,\r\n};\r\nexport default nextConfig;\r\n", "const nextConfig = {\r\n  /* config options here */\r\n  experimental: { goRoutes: true },\r\n  reactStrictMode: true,\r\n};\r\nexport default nextConfig;\r\n"},
		{"comment on the line of the brace", "const nextConfig = { // options\n  reactStrictMode: true,\n};\nexport default nextConfig;\n", "const nextConfig = { // options\n  experimental: { goRoutes: true },\n  reactStrictMode: true,\n};\nexport default nextConfig;\n"},
		{"comment above experimental options", "export default {\n  experimental: {\n    // flags\n    ppr: true,\n  },\n};\n", "export default {\n  experimental: {\n    // flags\n    goRoutes: true,\n    ppr: true,\n  },\n};\n"},
		// Strings, regular expressions and templates are not code.
		{"string mentions experimental", "module.exports = {env:{TEXT:\"experimental: { example }\"}}", "module.exports = {experimental: { goRoutes: true }, env:{TEXT:\"experimental: { example }\"}}"},
		{"string mentions goRoutes", "const note=\"goRoutes: true\"; module.exports={};", "const note=\"goRoutes: true\"; module.exports={ experimental: { goRoutes: true } };"},
		{"enabled with as const", "import type { NextConfig } from \"next\";\nconst nextConfig = { experimental: { goRoutes: true as const } } satisfies NextConfig;\nexport default nextConfig;\n", "import type { NextConfig } from \"next\";\nconst nextConfig = { experimental: { goRoutes: true as const } } satisfies NextConfig;\nexport default nextConfig;\n"},
		{"string value goRoutes", "module.exports = { env: { MODE: \"goRoutes\" } };\n", "module.exports = { experimental: { goRoutes: true }, env: { MODE: \"goRoutes\" } };\n"},
		{"string value experimental", "module.exports = { env: { MODE: \"experimental\" }, experimental: {} };\n", "module.exports = { env: { MODE: \"experimental\" }, experimental: { goRoutes: true } };\n"},
		{"regular expression mentions goRoutes", "const re = /goRoutes: true/; module.exports={};", "const re = /goRoutes: true/; module.exports={ experimental: { goRoutes: true } };"},
		{"quoted keys", "export default { \"experimental\": { \"ppr\": true } };\n", "export default { \"experimental\": { goRoutes: true, \"ppr\": true } };\n"},
		{"byte order mark", "\ufeffmodule.exports = {};\n", "\ufeffmodule.exports = { experimental: { goRoutes: true } };\n"},
		// Only the exported object counts: other objects and other keys named goRoutes do nothing.
		{"unrelated object enables goRoutes", "const sample = { experimental: { goRoutes: true } };\nconst nextConfig = {};\nexport default nextConfig;\n", "const sample = { experimental: { goRoutes: true } };\nconst nextConfig = { experimental: { goRoutes: true } };\nexport default nextConfig;\n"},
		{"unused object", "const unused = {experimental:{typedEnv:true}}; export default {reactStrictMode:true};", "const unused = {experimental:{typedEnv:true}}; export default {experimental: { goRoutes: true }, reactStrictMode:true};"},
		{"unused const nextConfig", "const a = {};\nconst nextConfig = {};\nexport default {};\n", "const a = {};\nconst nextConfig = {};\nexport default { experimental: { goRoutes: true } };\n"},
		{"goRoutes outside experimental", "export default { goRoutes: true, env: { goRoutes: true } };\n", "export default { experimental: { goRoutes: true }, goRoutes: true, env: { goRoutes: true } };\n"},
		{"nested experimental", "export default { experimental: { ppr: true }, other: { experimental: {} } };\n", "export default { experimental: { goRoutes: true, ppr: true }, other: { experimental: {} } };\n"},
		{"other key named goRoutes", "module.exports = { experimental: { goRoutes: true }, other: { goRoutes: false } };\n", "module.exports = { experimental: { goRoutes: true }, other: { goRoutes: false } };\n"},
		{"repeated experimental", "export default { experimental: { goRoutes: false }, experimental: {} };\n", "export default { experimental: { goRoutes: false }, experimental: { goRoutes: true } };\n"},
		// A plugin call that takes const nextConfig.
		{"plugin", "const nextConfig = {};\nexport default withMDX(nextConfig);\n", "const nextConfig = { experimental: { goRoutes: true } };\nexport default withMDX(nextConfig);\n"},
		{"plugin with another name", "const config = {};\nexport default withX(config);\n", "const config = { experimental: { goRoutes: true } };\nexport default withX(config);\n"},
		// A spread before the setting cannot override it.
		{"spread before experimental", "export default { ...base, experimental: { goRoutes: true } };\n", "export default { ...base, experimental: { goRoutes: true } };\n"},
		{"spread before empty experimental", "export default { ...base, experimental: {} };\n", "export default { ...base, experimental: { goRoutes: true } };\n"},
		{"spread before goRoutes", "export default { experimental: { ...shared.experimental, goRoutes: true } };\n", "export default { experimental: { ...shared.experimental, goRoutes: true } };\n"},
		{"plugin factory", "const nextConfig = {};\nexport default createNextIntlPlugin()(nextConfig);\n", "const nextConfig = { experimental: { goRoutes: true } };\nexport default createNextIntlPlugin()(nextConfig);\n"},
		{"nested plugins", "const nextConfig = {};\nmodule.exports = withA(withB(nextConfig));\n", "const nextConfig = { experimental: { goRoutes: true } };\nmodule.exports = withA(withB(nextConfig));\n"},
		{"plugin factory with options", "const nextConfig = {};\nexport default withBundleAnalyzer({ enabled: process.env.ANALYZE === \"true\" })(nextConfig);\n", "const nextConfig = { experimental: { goRoutes: true } };\nexport default withBundleAnalyzer({ enabled: process.env.ANALYZE === \"true\" })(nextConfig);\n"},
		{"plugin member", "const nextConfig = {};\nexport default plugins.withX(nextConfig);\n", "const nextConfig = { experimental: { goRoutes: true } };\nexport default plugins.withX(nextConfig);\n"},
		{"plugin with a trailing comma", "const withPlugin = config => config;\nconst nextConfig = {};\nexport default withPlugin(\n  nextConfig,\n);\n", "const withPlugin = config => config;\nconst nextConfig = { experimental: { goRoutes: true } };\nexport default withPlugin(\n  nextConfig,\n);\n"},
		{"nested plugins with trailing commas", "const nextConfig = {};\nmodule.exports = withA(\n  withB(nextConfig,),\n);\n", "const nextConfig = { experimental: { goRoutes: true } };\nmodule.exports = withA(\n  withB(nextConfig,),\n);\n"},
		{"use strict and declarations", "\"use strict\";\nconst path = require(\"node:path\");\ntype Env = { a: string };\ninterface Extra { b: number }\nmodule.exports = {};\n", "\"use strict\";\nconst path = require(\"node:path\");\ntype Env = { a: string };\ninterface Extra { b: number }\nmodule.exports = { experimental: { goRoutes: true } };\n"},
		{"create-next-app mjs", "/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  /* config options here */\n  reactCompiler: true,\n};\n\nexport default nextConfig;\n", "/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  /* config options here */\n  experimental: { goRoutes: true },\n  reactCompiler: true,\n};\n\nexport default nextConfig;\n"},
		{"template without substitution", "module.exports = { env: { A: `goRoutes: true` } };", "module.exports = { experimental: { goRoutes: true }, env: { A: `goRoutes: true` } };"},
	} {
		got, state, _ := NextConfig([]byte(tc.in))
		if state != GoRoutesOn || string(got) != tc.want {
			t.Errorf("%s: got %v\n%s", tc.name, state, got)
		}
	}
	for _, tc := range []struct {
		in   string
		want GoRoutes
	}{
		{"export default { experimental: { goRoutes: false } };\n", GoRoutesOff},
		{"const nextConfig = { experimental: { goRoutes: false as const } };\nexport default nextConfig;\n", GoRoutesOff},
		// Morph cannot prove the exported object, or the setting can be overridden.
		{"export default withPlugins([plugin], { output: \"standalone\" });\n", GoRoutesUnknown},
		{"export default withBundleAnalyzer({ basePath: \"/base\" });\n", GoRoutesUnknown},
		{"const experimental = { ppr: true };\nexport default { experimental };\n", GoRoutesUnknown},
		{"const goRoutes = true;\nexport default { experimental: { goRoutes } };\n", GoRoutesUnknown},
		{"module.exports = { experimental: { goRoutes: true && false } };\n", GoRoutesUnknown},
		{"const nextConfig = { experimental: { goRoutes: true } };\nnextConfig.experimental.goRoutes = false;\nexport default nextConfig;\n", GoRoutesUnknown},
		{"const nextConfig = { experimental: {} };\nnextConfig.experimental[\"goRoutes\"] = false;\nexport default nextConfig;\n", GoRoutesUnknown},
		{"const nextConfig = {};\nnextConfig.experimental = { ppr: true };\nexport default nextConfig;\n", GoRoutesUnknown},
		{"const dev = { experimental: { goRoutes: true } };\nconst prod = { experimental: { goRoutes: true, ppr: true } };\nexport default isDev ? dev : prod;\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default withA(dev ? nextConfig : {});\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default dev && withA(nextConfig);\n", GoRoutesUnknown},
		{"let nextConfig = {};\nexport default nextConfig;\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default somethingElse;\n", GoRoutesUnknown},
		{"const nextConfig = {};\n", GoRoutesUnknown},
		// A spread can override experimental or goRoutes.
		{"import shared from \"./shared.mjs\";\nexport default { ...shared };\n", GoRoutesUnknown},
		{"export default { experimental: { goRoutes: true }, ...shared };\n", GoRoutesUnknown},
		{"export default { experimental: { ...shared.experimental } };\n", GoRoutesUnknown},
		{"export default { ...base, reactStrictMode: true };\n", GoRoutesUnknown},
		{"export default { experimental: { goRoutes: true, ...shared } };\n", GoRoutesUnknown},
		{"const a = {};\nconst b = {};\nexport default withX(a, b);\n", GoRoutesUnknown},
		// A plugin call whose config argument Morph cannot tell: other arguments, an object written
		// in the call, or a const passed to the plugin factory, not to the plugin.
		{"const nextConfig = {};\nmodule.exports = withSentryConfig(withNextIntl(nextConfig), { silent: true });\n", GoRoutesUnknown},
		{"const nextConfig = {};\nconst options = { silent: true };\nexport default withSentryConfig(nextConfig, options);\n", GoRoutesUnknown},
		{"const withPlugin = (cfg, opts) => cfg;\nconst options = {};\nexport default withPlugin({reactStrictMode: true}, options);\n", GoRoutesUnknown},
		{"const makePlugin = opts => config => config;\nconst options = {silent: true};\nexport default makePlugin(options)({reactStrictMode: true});\n", GoRoutesUnknown},
		{"const base = {reactStrictMode: true};\nexport default Object.assign({}, base, {experimental: {typedEnv: true}});\n", GoRoutesUnknown},
		{"const withPWAInit = (options) => (config) => ({ ...config });\nconst pwaOptions = { dest: \"public\" };\nexport default withPWAInit(pwaOptions)({ reactStrictMode: true });\n", GoRoutesUnknown},
		{"const analyzer = { enabled: true };\nexport default withBundleAnalyzer(analyzer)({ reactStrictMode: true });\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default withA(nextConfig).b;\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default withA(nextConfig) || {};\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default withA();\n", GoRoutesUnknown},
		// An exported function can return another object.
		{"const withMDX = () => (config) => config;\nconst nextConfig = { reactStrictMode: true };\nexport default function config(phase) {\n  if (phase === \"phase-production-build\") return {};\n  return withMDX()(nextConfig);\n}\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default async function config(phase) {\n  return withMDX()(nextConfig);\n}\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default function (phase) { return nextConfig; }\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default (phase) => withMDX(nextConfig);\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default async (phase) => withMDX(nextConfig);\n", GoRoutesUnknown},
		{"const nextConfig = {};\nmodule.exports = function (phase) { return nextConfig; };\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default class { static x = nextConfig };\n", GoRoutesUnknown},
		// A template substitution or eval can change the object out of sight.
		{"const config = {experimental: {typedEnv: true}};\nconst x = `${delete config.experimental}`;\nexport default config;\n", GoRoutesUnknown},
		{"const x = `${1}`;\nexport default {};\n", GoRoutesUnknown},
		{"module.exports = { env: { A: `goRoutes: true ${x}` } };", GoRoutesUnknown},
		{"const nextConfig = {};\neval(\"delete nextConfig.experimental\");\nexport default nextConfig;\n", GoRoutesUnknown},
		{"export default { experimental: shared.experimental };\n", GoRoutesUnknown},
		{"export default { experimental: {}.x };\n", GoRoutesUnknown},
		{"export default { experimental: {} } || other;\n", GoRoutesUnknown},
		// A condition or a second export.
		{"const c = { basePath: \"/base\" };\nif (process.env.X) module.exports = { basePath: \"/x\" };\nelse module.exports = c;\n", GoRoutesUnknown},
		{"if (dev) { module.exports = {} }\n", GoRoutesUnknown},
		{"module.exports = {};\nmodule.exports = {};\n", GoRoutesUnknown},
		{"if (x) return;\nmodule.exports = {};\n", GoRoutesUnknown},
		// Only imports, const, type and interface declarations and the export can be top-level
		// statements: an early return in a block ends a CommonJS file before the export.
		{"if (process.env.NODE_ENV === \"production\") {\n  return;\n}\nmodule.exports = {};\n", GoRoutesUnknown},
		{"function withPlugin(config) { return config }\nconst nextConfig = {};\nexport default withPlugin(nextConfig);\n", GoRoutesUnknown},
		{"const nextConfig = {};\nconsole.log(nextConfig);\nexport default nextConfig;\n", GoRoutesUnknown},
		{"var x = 1;\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const nextConfig = {};\nexport default withA(nextConfig, ,);\n", GoRoutesUnknown},
		// A statement keyword, ++ or -- outside brackets, or a return outside a function, makes the
		// file unknown however Morph splits it into statements. A property named like a keyword,
		// as in .default, does not go on with the statement on the next line.
		{"const plugin = require(\"node:path\").default\nif (process.env.NODE_ENV === \"production\") { return; }\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const sep = require(\"node:path\").default\nif (process.env.NODE_ENV === \"production\") {\n  return;\n}\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const sep = require(\"node:path\").default\n{ if (process.env.NODE_ENV === \"production\") return }\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = require(\"node:path\").catch\nif (skip) return\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const count = require(\"./count\")\nconst a = count.n++\nif (skip) { return }\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = 1\nx++\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = 1\n--x\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = as\n{ if (skip) return }\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = async\n{ if (skip) return }\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = f()\n{\n  return\n}\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = 1\nlabel: { break label }\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const f = function () { return 1 };\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const A = class {};\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const shared = await import(\"./shared.mjs\");\nexport default {};\n", GoRoutesUnknown},
		{"const a = b\nthrow new Error(\"x\")\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = b\ndelete a.c\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = 1\ndebugger\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const a = 1\nwith (a) {}\nmodule.exports = {};\n", GoRoutesUnknown},
		// of, await and yield can be the names of variables, so a slash after them can be a
		// division and not the start of a regular expression that hides the code up to the next
		// slash.
		{"const of = 1;\nconst value = of / 2; if (process.env.NODE_ENV === \"production\") return; // skip production\nmodule.exports = {};\n", GoRoutesUnknown},
		{"const of = 4, g = 2\nconst half = of / g; if (process.env.NODE_ENV === \"production\") { return } void 0 / 1\nmodule.exports = {}\n", GoRoutesUnknown},
		{"const { await, g } = { await: 4, g: 2 }\nconst half = (await / g); if (process.env.NODE_ENV === \"production\") { return } void (0 / 1)\nmodule.exports = {}\n", GoRoutesUnknown},
		{"const { yield: y } = { yield: 4 }\nconst half = (yield / g); if (skip) { return } void (0 / 1)\nmodule.exports = {}\n", GoRoutesUnknown},
		{"const of = 4\nconst half = (of /= 2); if (skip) { return } void (0 / 1)\nmodule.exports = {}\n", GoRoutesUnknown},
		{"const n = 4 as number | undefined;\nconst half = n! / 2; if (process.env.NODE_ENV === \"production\") { return } void 0 / 1\nmodule.exports = {};\n", GoRoutesUnknown},
		// No export, or a file that the tokens can get wrong.
		{"module.exports = {\u00a0reactStrictMode: true };\n", GoRoutesUnknown},
		{"module.exports = { experim\\u0065ntal: { ppr: true } };\n", GoRoutesUnknown},
		{"module.exports = { // note\u2028experimental: { ppr: true },\n};\n", GoRoutesUnknown},
		{"module.exports = { a: 1,\nexperimental:", GoRoutesUnknown},
		{"a, experimental:", GoRoutesUnknown},
	} {
		if got, state, _ := NextConfig([]byte(tc.in)); state != tc.want || string(got) != tc.in {
			t.Errorf("%q: got %v, want %v\n%s", tc.in, state, tc.want, got)
		}
	}
}

// The config shapes of common real apps and plugins are edited. Each test checks that the file
// gets goRoutes in the object that Next.js receives.
func TestRealWorldConfigs(t *testing.T) {
	const on = "experimental: { goRoutes: true }"
	for _, tc := range []struct{ name, in, want string }{
		{
			"create-next-app 16.5.2 ts",
			"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  /* config options here */\n  cacheComponents: true,\n};\n\nexport default nextConfig;\n",
			"const nextConfig: NextConfig = {\n  /* config options here */\n  " + on + ",\n  cacheComponents: true,",
		},
		{
			"create-next-app 16.5.2 mjs",
			"/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  /* config options here */\n  reactCompiler: true,\n};\n\nexport default nextConfig;\n",
			"const nextConfig = {\n  /* config options here */\n  " + on + ",\n  reactCompiler: true,",
		},
		{
			"next-intl ts",
			"import type { NextConfig } from \"next\";\nimport createNextIntlPlugin from \"next-intl/plugin\";\n\nconst nextConfig: NextConfig = {};\n\nconst withNextIntl = createNextIntlPlugin();\nexport default withNextIntl(nextConfig);\n",
			"const nextConfig: NextConfig = { " + on + " };",
		},
		{
			"next-intl mjs with a request path",
			"import createNextIntlPlugin from 'next-intl/plugin';\n\nconst withNextIntl = createNextIntlPlugin('./src/i18n/request.ts');\n\n/** @type {import('next').NextConfig} */\nconst nextConfig = {};\n\nexport default withNextIntl(nextConfig);\n",
			"const nextConfig = { " + on + " };",
		},
		{
			"bundle analyzer CommonJS",
			"const withBundleAnalyzer = require('@next/bundle-analyzer')({\n  enabled: process.env.ANALYZE === 'true',\n})\n\n/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  reactStrictMode: true,\n}\n\nmodule.exports = withBundleAnalyzer(nextConfig)\n",
			"const nextConfig = {\n  " + on + ",\n  reactStrictMode: true,",
		},
		{
			"bundle analyzer ESM",
			"import bundleAnalyzer from \"@next/bundle-analyzer\";\n\nconst withBundleAnalyzer = bundleAnalyzer({\n  enabled: process.env.ANALYZE === \"true\",\n});\n\nconst nextConfig = {};\n\nexport default withBundleAnalyzer(nextConfig);\n",
			"const nextConfig = { " + on + " };",
		},
		{
			"bundle analyzer factory",
			"import bundleAnalyzer from \"@next/bundle-analyzer\";\n\nconst nextConfig = {};\n\nexport default bundleAnalyzer({ enabled: process.env.ANALYZE === \"true\" })(nextConfig);\n",
			"const nextConfig = { " + on + " };",
		},
		{
			"MDX mjs",
			"import createMDX from '@next/mdx'\n\n/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  pageExtensions: ['js', 'jsx', 'md', 'mdx', 'ts', 'tsx'],\n}\n\nconst withMDX = createMDX({\n  extension: /\\.(md|mdx)$/,\n})\n\nexport default withMDX(nextConfig)\n",
			"const nextConfig = {\n  " + on + ",\n  pageExtensions:",
		},
		{
			"MDX ts with remark options",
			"import createMDX from \"@next/mdx\";\nimport type { NextConfig } from \"next\";\nimport remarkGfm from \"remark-gfm\";\n\nconst nextConfig: NextConfig = {\n  pageExtensions: [\"md\", \"mdx\", \"ts\", \"tsx\"],\n};\n\nconst withMDX = createMDX({\n  options: {\n    remarkPlugins: [remarkGfm],\n    rehypePlugins: [],\n  },\n});\n\nexport default withMDX(nextConfig);\n",
			"const nextConfig: NextConfig = {\n  " + on + ",\n",
		},
		{
			"import type and satisfies",
			"import type { NextConfig } from \"next\";\n\nconst nextConfig = {\n  reactStrictMode: true,\n} satisfies NextConfig;\n\nexport default nextConfig;\n",
			"const nextConfig = {\n  " + on + ",\n",
		},
		{
			"inline satisfies",
			"import type { NextConfig } from \"next\";\n\nexport default {\n  reactStrictMode: true,\n} satisfies NextConfig;\n",
			"export default {\n  " + on + ",\n",
		},
		{
			"CommonJS require and a plugin",
			"// @ts-check\nconst path = require(\"node:path\");\nconst withX = require(\"next-x\")();\n\n/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  turbopack: { root: path.join(__dirname, \"..\") },\n};\n\nmodule.exports = withX(nextConfig);\n",
			"const nextConfig = {\n  " + on + ",\n",
		},
		{
			"use strict, destructuring and nested plugins without semicolons",
			"'use strict'\nconst { withContentlayer } = require('next-contentlayer')\nconst withPWA = require('next-pwa')({ dest: 'public' })\nconst nextConfig = {\n  reactStrictMode: true,\n}\nmodule.exports = withContentlayer(withPWA(nextConfig))\n",
			"const nextConfig = {\n  " + on + ",\n",
		},
		{
			"JSON import",
			"import pkg from \"./package.json\" with { type: \"json\" };\n\nconst nextConfig = {\n  env: { VERSION: pkg.version },\n};\n\nexport default nextConfig;\n",
			"const nextConfig = {\n  " + on + ",\n",
		},
		{
			"side effect import and import.meta",
			"import \"./src/env.js\";\nimport path from \"node:path\";\nimport { fileURLToPath } from \"node:url\";\n\nconst dir = path.dirname(fileURLToPath(import.meta.url));\n\n/** @type {import(\"next\").NextConfig} */\nconst config = {\n  turbopack: { root: dir },\n};\n\nexport default config;\n",
			"const config = {\n  " + on + ",\n",
		},
		{
			"methods with returns",
			"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  async headers(): Promise<{ source: string; headers: never[] }[]> {\n    return [];\n  },\n  async rewrites() {\n    return [{ source: \"/a\", destination: \"/b\" }];\n  },\n  webpack: (config) => {\n    if (!config) return config;\n    return config;\n  },\n};\n\nexport default nextConfig;\n",
			"const nextConfig: NextConfig = {\n  " + on + ",\n",
		},
		{
			"export default object with a typed method",
			"export default {\n  async redirects(): Promise<never[]> {\n    return [];\n  },\n};\n",
			"export default {\n  " + on + ",\n",
		},
		{
			"property named like a keyword",
			"const sep = require(\"node:path\").default\nconst load = import(\"./x.mjs\").catch(() => null).finally(() => {})\nmodule.exports = {}\n",
			"module.exports = { " + on + " }",
		},
		{
			"import split before its module",
			"import type { NextConfig } from\n  \"next\";\nconst config = {} satisfies NextConfig;\nexport default config;\n",
			"const config = { " + on + " } satisfies NextConfig;",
		},
		{
			"interface body on the next line",
			"import type { NextConfig } from \"next\";\ninterface Extra\n{\n  a: string;\n}\nexport interface More extends Extra\n{\n  b: string;\n}\nconst config: NextConfig = {};\nexport default config;\n",
			"const config: NextConfig = { " + on + " };",
		},
		{
			"import type split before its braces",
			"import type\n{ NextConfig } from \"next\";\nconst config = {} satisfies NextConfig;\nexport default config;\n",
			"const config = { " + on + " } satisfies NextConfig;",
		},
		{
			"multi-line named imports",
			"import {\n  PHASE_DEVELOPMENT_SERVER,\n  PHASE_PRODUCTION_BUILD,\n} from \"next/constants\";\nimport type {\n  NextConfig,\n} from \"next\";\nconst config: NextConfig = { env: { PHASE: PHASE_DEVELOPMENT_SERVER + PHASE_PRODUCTION_BUILD } };\nexport default config;\n",
			"const config: NextConfig = { " + on + ", env:",
		},
		{
			"one-argument Sentry",
			"import { withSentryConfig } from \"@sentry/nextjs\";\nimport type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {};\n\nexport default withSentryConfig(nextConfig);\n",
			"const nextConfig: NextConfig = { " + on + " };",
		},
		{
			"next-intl around MDX",
			"import createNextIntlPlugin from \"next-intl/plugin\";\nimport createMDX from \"@next/mdx\";\n\nconst withNextIntl = createNextIntlPlugin();\nconst withMDX = createMDX({});\nconst nextConfig = { pageExtensions: [\"ts\", \"tsx\", \"mdx\"] };\n\nexport default withNextIntl(withMDX(nextConfig));\n",
			"const nextConfig = { " + on + ", pageExtensions:",
		},
		{
			"images and webpack with the brace on the next line",
			"/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  images: {\n    remotePatterns: [new URL(\"https://example.com/**\"), { protocol: \"https\", hostname: \"cdn.example.com\" }],\n  },\n  webpack(config, { isServer })\n  {\n    if (isServer) return config\n    return config\n  },\n}\nmodule.exports = nextConfig\n",
			"const nextConfig = {\n  " + on + ",\n  images:",
		},
		{
			"existing experimental options",
			"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  experimental: { typedRoutes: true, serverActions: { bodySizeLimit: \"2mb\" } },\n};\n\nexport default nextConfig;\n",
			"experimental: { goRoutes: true, typedRoutes: true,",
		},
	} {
		got, state, _ := NextConfig([]byte(tc.in))
		if state != GoRoutesOn || !strings.Contains(string(got), tc.want) {
			t.Errorf("%s: got %v\n%s", tc.name, state, got)
		}
	}
}

// When NextConfig cannot change a file, it names the first thing that it cannot read or follow,
// with its line.
func TestNextConfigReasons(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		// Morph cannot split the file into tokens.
		{"const half = n! / 2;\nexport default {};\n", "the slash after ! on line 1 can be a division or start a regular expression"},
		{"const a = {}\nconst b = {} / 2;\nexport default {};\n", "the slash after } on line 2 can be a division or start a regular expression"},
		{"const of = 4;\nconst h = of / 2;\nexport default {};\n", "the slash after of on line 2 can be a division or start a regular expression"},
		{"const città = 1;\nexport default {};\n", "line 1 has a character that is not ASCII outside strings, template literals, regular expressions and comments"},
		{"export default {\n  a: c\\u0061,\n};\n", "line 2 has a backslash outside strings, template literals and regular expressions"},
		{"export default { a: \"x };\n", "the string, template literal or regular expression on line 1 does not end"},
		{"/* note\nexport default {};\n", "the comment on line 1 does not end"},
		{"export default { a: [1 };\n", "the } on line 1 does not close the [ on line 1"},
		{"export default { a: [1] };\nconst b = (\n", "the ( on line 2 is not closed"},
		{"export default { a: 1 }};\n", "the } on line 1 closes no bracket"},
		// Morph cannot tell which object Next.js receives.
		{"const a = `${x}`;\nexport default {};\n", "the template literal on line 1 has a substitution, whose code can change the object"},
		{"import \"x\";\nif (a) b();\nexport default {};\n", `line 2 has top-level code at "if" that is not an import, the export or a const, type or interface declaration, and such code can skip the export or change the object`},
		{"require(\"dotenv\").config();\nmodule.exports = {};\n", `line 1 has top-level code at "require" that is not an import, the export or a const, type or interface declaration, and such code can skip the export or change the object`},
		{"const a = 1;\n", "it has no export default or module.exports ="},
		{"export default {};\nmodule.exports = {};\n", "line 2 has a second export"},
		{"const c = {};\nexport { c as default };\n", "line 2 exports with export {, which Morph does not follow"},
		{"export default (phase) => ({});\n", "line 1 exports a function, and Morph cannot tell which object it returns"},
		{"export default async function config() { return {} }\n", "line 1 exports a function, and Morph cannot tell which object it returns"},
		{"import shared from \"./shared.mjs\";\nexport default shared;\n", "shared is not a const declared at the top level of the file"},
		{"const c = {};\nconst d = c;\nexport default c;\n", "the file uses c in more places than its declaration and the export, and such a use can change the object"},
		{"const nextConfig = {};\nexport default withSentryConfig(nextConfig, { silent: true });\n", "the plugin call on line 2 has more than one argument, so Morph cannot tell which one is the config"},
		{"export default withBundleAnalyzer({ reactStrictMode: true });\n", "the plugin call on line 1 has the config object written inside it"},
		{"export default { [key]: 1 };\n", "the object on line 1 has a computed key, a getter, a setter or __proto__, which can set any key"},
		{"export default {\n  experimental: { goRoutes: true },\n  ...shared,\n};\n", "the spread on line 3 comes after experimental and can override it"},
		{"export default { ...shared };\n", "the spread on line 1 can set experimental, and a setting before it does not override it"},
		{"export default {\n  experimental: base.experimental,\n};\n", "experimental on line 2 is not an object literal"},
		{"export default { experimental: { goRoutes: process.env.GO === \"1\" } };\n", "goRoutes on line 1 is not set to true or false"},
	} {
		if _, state, why := NextConfig([]byte(tc.in)); state != GoRoutesUnknown || why != tc.want {
			t.Errorf("%q: got %v %q\nwant %q", tc.in, state, why, tc.want)
		}
	}
	if _, state, why := NextConfig([]byte("export default {};\n")); state != GoRoutesOn || why != "" {
		t.Error(state, why)
	}
}

func TestScripts(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		manual         int
	}{
		{
			"create-next-app",
			"{\n  \"name\": \"web\",\n  \"scripts\": {\n    \"dev\": \"next dev\",\n    \"build\": \"next build\",\n    \"start\": \"next start\"\n  }\n}\n",
			"{\n  \"name\": \"web\",\n  \"scripts\": {\n    \"dev\": \"morph dev\",\n    \"build\": \"morph check && next build\",\n    \"start\": \"next start\"\n  }\n}\n",
			0,
		},
		{
			"arguments and reversed order",
			"{\"scripts\":{\"build\":\"next build --debug\",\"dev\":\"next dev --turbopack\"}}",
			"{\"scripts\":{\"build\":\"morph check && next build --debug\",\"dev\":\"morph dev --turbopack\"}}",
			0,
		},
		{
			"missing scripts",
			"{\n\t\"name\": \"web\",\n\t\"scripts\": {\n\t\t\"start\": \"next start\"\n\t}\n}\n",
			"{\n\t\"name\": \"web\",\n\t\"scripts\": {\n\t\t\"dev\": \"morph dev\",\n\t\t\"build\": \"morph check && next build\",\n\t\t\"start\": \"next start\"\n\t}\n}\n",
			0,
		},
		{
			"no scripts object",
			"{\n  \"name\": \"web\",\n  \"version\": \"1.0.0\",\n  \"dependencies\": {}\n}\n",
			"{\n  \"name\": \"web\",\n  \"version\": \"1.0.0\",\n  \"scripts\": {\n    \"dev\": \"morph dev\",\n    \"build\": \"morph check && next build\"\n  },\n  \"dependencies\": {}\n}\n",
			0,
		},
		{
			"no scripts object and no name",
			"{\n\t\"dependencies\": {}\n}\n",
			"{\n\t\"scripts\": {\n\t\t\"dev\": \"morph dev\",\n\t\t\"build\": \"morph check && next build\"\n\t},\n\t\"dependencies\": {}\n}\n",
			0,
		},
		{
			"one line without scripts",
			"{\"name\":\"web\",\"dependencies\":{\"next\":\"16.5.1\"}}",
			"{\"name\":\"web\", \"scripts\": {\"dev\": \"morph dev\", \"build\": \"morph check && next build\"},\"dependencies\":{\"next\":\"16.5.1\"}}",
			0,
		},
		{
			"CRLF",
			"{\r\n  \"name\": \"web\"\r\n}\r\n",
			"{\r\n  \"name\": \"web\",\r\n  \"scripts\": {\r\n    \"dev\": \"morph dev\",\r\n    \"build\": \"morph check && next build\"\r\n  }\r\n}\r\n",
			0,
		},
		{
			"CRLF missing script",
			"{\r\n  \"scripts\": {\r\n    \"dev\": \"morph dev\"\r\n  }\r\n}\r\n",
			"{\r\n  \"scripts\": {\r\n    \"build\": \"morph check && next build\",\r\n    \"dev\": \"morph dev\"\r\n  }\r\n}\r\n",
			0,
		},
		{
			"already set up",
			"{\"scripts\":{\"dev\":\"morph dev\",\"build\":\"morph check && next build\"}}",
			"{\"scripts\":{\"dev\":\"morph dev\",\"build\":\"morph check && next build\"}}",
			0,
		},
		{
			"custom scripts",
			"{\"scripts\":{\"dev\":\"concurrently next-dev\",\"build\":\"turbo build\"}}",
			"{\"scripts\":{\"dev\":\"concurrently next-dev\",\"build\":\"turbo build\"}}",
			2,
		},
	} {
		got, manual, err := Scripts([]byte(tc.in))
		if err != nil || string(got) != tc.want || len(manual) != tc.manual {
			t.Errorf("%s: %v %q\n%s", tc.name, err, manual, got)
		}
		if !json.Valid(got) {
			t.Errorf("%s: invalid JSON", tc.name)
		}
	}
	got, _, err := Scripts([]byte("\xEF\xBB\xBF{\"name\":\"web\"}"))
	if err != nil || string(got) != "\xEF\xBB\xBF{\"name\":\"web\", \"scripts\": {\"dev\": \"morph dev\", \"build\": \"morph check && next build\"}}" {
		t.Errorf("BOM: %v %q", err, got)
	}
}

func TestMorphTrailingSlash(t *testing.T) {
	for in, want := range map[string]string{
		"{\n\t\"basePath\": \"\",\n\t\"adapters\": []\n}\n": "{\n\t\"trailingSlash\": true,\n\t\"basePath\": \"\",\n\t\"adapters\": []\n}\n",
		"{}":                       "{ \"trailingSlash\": true }",
		"{\"trailingSlash\":true}": "{\"trailingSlash\":true}",
		"\xEF\xBB\xBF{}":           "\xEF\xBB\xBF{ \"trailingSlash\": true }",
	} {
		if got, ok := MorphTrailingSlash([]byte(in)); !ok || string(got) != want {
			t.Errorf("MorphTrailingSlash(%q) = %v %q", in, ok, got)
		}
	}
	for _, in := range []string{`{"trailingSlash":false}`, `[]`, `{`} {
		if got, ok := MorphTrailingSlash([]byte(in)); ok || string(got) != in {
			t.Errorf("MorphTrailingSlash(%q) changed the file: %q", in, got)
		}
	}
}

func TestMorphAdapters(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		names    []string
	}{
		{"{\n\t\"adapters\": [],\n\t\"agentFiles\": false\n}\n", "{\n\t\"adapters\": [\"tanstack\", \"swr\"],\n\t\"agentFiles\": false\n}\n", []string{"tanstack", "swr"}},
		{"{\"adapters\":[\"swr\",\"tanstack\"]}", "{\"adapters\":[\"tanstack\"]}", []string{"tanstack"}},
		{"{\r\n  \"basePath\": \"/docs\"\r\n}\r\n", "{\r\n  \"basePath\": \"/docs\",\r\n  \"adapters\": [\"swr\"]\r\n}\r\n", []string{"swr"}},
		{"{\"basePath\": \"\"}", "{\"basePath\": \"\", \"adapters\": []}", nil},
		{"{}", "{ \"adapters\": [\"swr\"] }", []string{"swr"}},
		{"\xEF\xBB\xBF{\"adapters\": []}", "\xEF\xBB\xBF{\"adapters\": [\"swr\"]}", []string{"swr"}},
	} {
		if got, ok := MorphAdapters([]byte(tc.in), tc.names); !ok || string(got) != tc.want {
			t.Errorf("MorphAdapters(%q, %q) = %v %q", tc.in, tc.names, ok, got)
		}
	}
	for _, in := range []string{`[]`, `{`, `null`} {
		if got, ok := MorphAdapters([]byte(in), []string{"swr"}); ok || string(got) != in {
			t.Errorf("MorphAdapters(%q) changed the file: %q", in, got)
		}
	}
}

func TestIgnores(t *testing.T) {
	eslint := "const eslintConfig = defineConfig([\n  ...nextVitals,\n  globalIgnores([\n    // Default ignores of eslint-config-next:\n    \".next/**\",\n  ]),\n]);\n"
	want := "const eslintConfig = defineConfig([\n  ...nextVitals,\n  globalIgnores([\n    \"src/morph/**\",\n    // Default ignores of eslint-config-next:\n    \".next/**\",\n  ]),\n]);\n"
	if got, ok := ESLint([]byte(eslint), "src/morph"); !ok || string(got) != want {
		t.Errorf("eslint: %v\n%s", ok, got)
	}
	if _, ok := ESLint([]byte("export default [{ rules: {} }];\n"), "src/morph"); ok {
		t.Error("eslint: changed a config without globalIgnores")
	}
	for _, in := range []string{
		"// Not src/morph yet.\nexport default [globalIgnores(['src/morphology/**'])];\n",
		"export default [globalIgnores([\"src/morph-old\"])];\n",
	} {
		if got, ok := ESLint([]byte(in), "src/morph"); !ok || !strings.Contains(string(got), `globalIgnores(["src/morph/**", `) {
			t.Errorf("eslint %q: %v %s", in, ok, got)
		}
	}
	for _, in := range []string{"export default [globalIgnores(['./src/morph/'])];\n", "export default [globalIgnores([`src/morph/**`])];\n"} {
		if got, ok := ESLint([]byte(in), "src/morph"); !ok || string(got) != in {
			t.Errorf("eslint %q: %v %s", in, ok, got)
		}
	}
	for in, want := range map[string]string{
		"{}\n":                                             "{ \"ignorePatterns\": [\"src/morph/**\"] }\n",
		"{\n  \"plugins\": [\"react\"]\n}\n":               "{\n  \"ignorePatterns\": [\"src/morph/**\"],\n  \"plugins\": [\"react\"]\n}\n",
		"{\n\t\"ignorePatterns\": [\"dist\"]\n}":           "{\n\t\"ignorePatterns\": [\"src/morph/**\", \"dist\"]\n}",
		"{ \"ignorePatterns\": [] }":                       "{ \"ignorePatterns\": [\"src/morph/**\"] }",
		"{ \"ignorePatterns\": [\"src/morph\"] }":          "{ \"ignorePatterns\": [\"src/morph\"] }",
		"// { \"src/morph\" }\n{\n  \"plugins\": [],\n}\n": "// { \"src/morph\" }\n{\n  \"ignorePatterns\": [\"src/morph/**\"],\n  \"plugins\": [],\n}\n",
		"{ \"ignorePatterns\": [\"src/morphology/**\"] }":  "{ \"ignorePatterns\": [\"src/morph/**\", \"src/morphology/**\"] }",
		"{\r\n  \"plugins\": []\r\n}\r\n":                  "{\r\n  \"ignorePatterns\": [\"src/morph/**\"],\r\n  \"plugins\": []\r\n}\r\n",
		"\xEF\xBB\xBF{}":                                   "\xEF\xBB\xBF{ \"ignorePatterns\": [\"src/morph/**\"] }",
	} {
		if got, ok := IgnorePatterns([]byte(in), "src/morph"); !ok || string(got) != want {
			t.Errorf("ignorePatterns %q: %v %q", in, ok, got)
		}
	}
	for _, in := range []string{`{"ignorePatterns": null}`, `{"ignorePatterns": "dist"}`, `[]`, `{`} {
		if got, ok := IgnorePatterns([]byte(in), "src/morph"); ok || string(got) != in {
			t.Errorf("ignorePatterns %q: %v %q", in, ok, got)
		}
	}
	for in, want := range map[string]string{
		"":                    "/src/morph\n",
		"dist":                "dist\n/src/morph\n",
		"dist\n/src/morph/\n": "dist\n/src/morph/\n",
		"dist\nsrc/morph\n":   "dist\nsrc/morph\n",
		"src/morphology\n":    "src/morphology\n/src/morph\n",
		"dist\r\n":            "dist\r\n/src/morph\r\n",
	} {
		if got := string(IgnoreFile([]byte(in), "src/morph")); got != want {
			t.Errorf("ignore file %q: %q", in, got)
		}
	}
	// The root layout keeps the client in morph. An entry for src/morph does not cover it.
	if got, ok := ESLint([]byte("export default [globalIgnores([\"src/morph/**\"])];\n"), "morph"); !ok || !strings.Contains(string(got), `globalIgnores(["morph/**", "src/morph/**"])`) {
		t.Errorf("eslint root layout: %v %s", ok, got)
	}
	if got, ok := IgnorePatterns([]byte(`{ "ignorePatterns": ["src/morph/**"] }`), "morph"); !ok || string(got) != `{ "ignorePatterns": ["morph/**", "src/morph/**"] }` {
		t.Errorf("ignorePatterns root layout: %v %s", ok, got)
	}
	// The entry is anchored: a bare morph would also ignore app/morph/page.tsx.
	if got := string(IgnoreFile([]byte("src/morph\n"), "morph")); got != "src/morph\n/morph\n" {
		t.Errorf("ignore file root layout: %q", got)
	}
	if got := string(IgnoreFile([]byte("/morph/\n"), "morph")); got != "/morph/\n" {
		t.Errorf("ignore file root layout: %q", got)
	}
}
