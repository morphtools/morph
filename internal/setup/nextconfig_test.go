package setup

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestReadNextSettings(t *testing.T) {
	def := DefaultPageExtensions
	type settings = NextSettings
	known := func(exts []string, base string, slash bool) settings {
		return settings{PageExtensions: exts, BasePath: base, BasePathKnown: true, TrailingSlash: slash, TrailingSlashKnown: true}
	}
	for _, tc := range []struct {
		src  string
		want settings
	}{
		// A plain object literal: a setting that it leaves out has the default of Next.js.
		{"export default {};\n", known(def, "", false)},
		{"export default {\n  // pageExtensions: [\"mdx\"], basePath: \"/x\"\n};\n", known(def, "", false)},
		{"export default { pageExtensions: [\"ts\", \"tsx\", \"mdx\"] };\n", known([]string{"ts", "tsx", "mdx"}, "", false)},
		{"const nextConfig = {\n  pageExtensions: [\n    'page.tsx',\n    'api.ts',\n  ],\n};\nexport default nextConfig;\n", known([]string{"page.tsx", "api.ts"}, "", false)},
		{"module.exports = { \"pageExtensions\": [] }\n", known([]string{}, "", false)},
		{"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  /* config options here */\n  basePath: '/docs',\n  trailingSlash: true,\n};\n\nexport default nextConfig;\n", known(def, "/docs", true)},
		{"/** @type {import('next').NextConfig} */\nconst nextConfig = { pageExtensions: [\"js\"], trailingSlash: false };\nmodule.exports = nextConfig;\n", known([]string{"js"}, "", false)},
		{"export default { pageExtensions: [\"tsx\"] } satisfies NextConfig;\n", known([]string{"tsx"}, "", false)},
		{"const nextConfig = { basePath: `/docs` } satisfies NextConfig\nexport default nextConfig as NextConfig\n", known(def, "/docs", false)},
		{"module.exports = {\n  turbopack: { root: require(\"node:path\").resolve(__dirname, \"..\") },\n  experimental: { goRoutes: true },\n  async headers() { return [{ source: \"/(.*)\", headers: [] }] },\n  webpack: (config) => { config.module.rules.push({ test: /\\.svg$/ }); return config },\n  env: { open: \"{[(\" },\n  \"basePath\": \"/a/b\",\n}\n", known(def, "/a/b", false)},
		{"export default { basePath: \"/a\", basePath: \"/b\" };\n", known(def, "/b", false)},
		// A value that is not a literal is unknown, and only that setting.
		{"export default { pageExtensions: extensions, basePath: \"/docs\" };\n", settings{BasePath: "/docs", BasePathKnown: true, TrailingSlashKnown: true}},
		{"export default { pageExtensions: [...defaults, \"mdx\"] };\n", settings{BasePathKnown: true, TrailingSlashKnown: true}},
		{"export default { pageExtensions: isProd ? [\"tsx\"] : [\"tsx\", \"mdx\"] };\n", settings{BasePathKnown: true, TrailingSlashKnown: true}},
		{"export default { basePath: process.env.BASE_PATH, trailingSlash: !!process.env.SLASH };\n", settings{PageExtensions: def}},
		{"export default { basePath: \"/do\\x63s\" };\n", settings{PageExtensions: def, TrailingSlashKnown: true}},
		{"const basePath = \"/docs\";\nexport default { basePath };\n", settings{PageExtensions: def, TrailingSlashKnown: true}},
		// Anything that can set a setting elsewhere makes every setting unknown, also one that the
		// file does not mention.
		{"module.exports = { experimental: { goRoutes: true }, ...require(\"./shared\") }\n", settings{}},
		{"const config = { experimental: {}, pageExtensions: [\"js\", \"jsx\"] }\nObject.assign(config, require(\"./shared\"))\nmodule.exports = config\n", settings{}},
		{"module.exports = {\n  ...(process.env.USE_DOCS === \"true\" ? { basePath: \"/docs\", trailingSlash: true } : {}),\n};\n", settings{}},
		{"export default { pageExtensions: [\"tsx\"], ...shared };\n", settings{}},
		{"export default { ...shared, pageExtensions: [\"tsx\"] };\n", settings{}},
		{"export default { [key]: [\"mdx\"] };\n", settings{}},
		{"export default { get basePath() { return \"/docs\" } };\n", settings{}},
		{"const nextConfig = { pageExtensions: [\"tsx\"] };\nnextConfig.basePath = \"/docs\";\nexport default nextConfig;\n", settings{}},
		{"const nextConfig = { pageExtensions: [\"tsx\"] };\nObject.defineProperty(nextConfig, \"basePath\", { value: \"/docs\" });\nexport default nextConfig;\n", settings{}},
		{"const nextConfig = { pageExtensions: [\"tsx\"] };\nsetup(nextConfig);\nexport default nextConfig;\n", settings{}},
		{"let nextConfig = { pageExtensions: [\"tsx\"] };\nexport default nextConfig;\n", settings{}},
		{"const nextConfig = require(\"./base\");\nmodule.exports = nextConfig;\n", settings{}},
		{"module.exports = require(\"./base\");\n", settings{}},
		{"import base from \"./base.mjs\";\nexport default base;\n", settings{}},
		{"export default withMDX({ experimental: { goRoutes: true } });\n", settings{}},
		{"const nextConfig = { pageExtensions: [\"mdx\", \"tsx\"] };\nexport default withMDX(nextConfig);\n", settings{}},
		{"module.exports = (phase) => ({ pageExtensions: [\"mdx\"] });\n", settings{}},
		{"export default async function config() {\n  return { pageExtensions: [\"mdx\"] };\n}\n", settings{}},
		{"module.exports = { pageExtensions: [\"tsx\"] };\nmodule.exports.basePath = \"/docs\";\n", settings{}},
		{"module.exports = { pageExtensions: [\"tsx\"] };\nexports.basePath = \"/docs\";\n", settings{}},
		{"const config = { a: 1 };\nexport { config as default };\n", settings{}},
		{"export default { a: 1 };\nexport default { b: 1 };\n", settings{}},
		{"if (dev) { module.exports = { basePath: \"/dev\" } }\nmodule.exports = {}\n", settings{}},
		{"const nextConfig = { pageExtensions: [\"tsx\"] };\n", settings{}},
		{"const a = { pageExtensions: [\"tsx\"] };\nexport default b;\n", settings{}},
		{"export default { basePath: \"/docs\" }\n(() => {})()\n", settings{}},
		{"export default { basePath: \"/docs\" ", settings{}},
		{"export default { basePath: '/docs }\n", settings{}},
		{"module.exports = { __proto__: { basePath: \"/docs\" } };\n", settings{}},
		{"const config = { basePath: \"/docs\" };\nconst x = a.in / config / 1;\nmodule.exports = config;\n", settings{}},
		// Next.js 16 reads exportTrailingSlash, the old name of trailingSlash, when trailingSlash is
		// not set.
		{"module.exports = { exportTrailingSlash: true };\n", known(def, "", true)},
		{"module.exports = { exportTrailingSlash: true, trailingSlash: false };\n", known(def, "", false)},
		{"module.exports = { exportTrailingSlash: process.env.SLASH === \"1\" };\n", settings{PageExtensions: def, BasePathKnown: true}},
		// Strings, templates without substitutions, regular expressions and comments can have
		// anything.
		{"module.exports = {\n  /* } ] */ basePath: \"/docs\",\n  env: { KEY: \"{ pageExtensions: [invalid] ${x}\" },\n};\n", known(def, "/docs", false)},
		{"export default { basePath: \"/docs\", note: `\\${x}` };\n", settings{}},
		{"\ufeff// Configurazione \u00e8 qui \u00a0\nexport default { env: { A: \"\u00e8\u2028\u00a0\" }, basePath: `/docs` }; // \u00e8\n", known(def, "/docs", false)},
		{"const re = /[}\u00e8]/;\nmodule.exports = { webpack(c) { c.module.rules.push({ test: /\\.svg$/ }); return c }, basePath: \"/docs\" };\n", known(def, "/docs", false)},
		// A template substitution runs code, which can change the object, so the whole file is
		// unknown.
		{"export default { basePath: `/${name}` };\n", settings{}},
		{"const config = { experimental: { goRoutes: true } }; const label = `url: ${Object.assign(config, { pageExtensions: [\"jsx\"], basePath: \"/site\", trailingSlash: true }).basePath}`; module.exports = config\n", settings{}},
		{"const c = { experimental: { goRoutes: true } }; const label = `url: ${c.basePath = \"/site\"}`; module.exports = c;\n", settings{}},
		{"const x = `abc ${`nested ${{ a: 2 }.a}`}`;\nmodule.exports = { basePath: \"/site\" };\n", settings{}},
		// Code that is not ASCII, as JavaScript spaces and line breaks, and backslashes outside
		// literals make the whole file unknown: the tokens can be wrong.
		{"module.exports = {\u00a0pageExtensions: [\"jsx\"],\u00a0basePath: \"/site\",\u00a0trailingSlash: true }\n", settings{}},
		{"module.exports = {\ufeffbasePath: \"/site\" }\n", settings{}},
		{"module.exports = {\u3000basePath: \"/site\" }\n", settings{}},
		{"module.exports = { // routes\u2028pageExtensions: [\"jsx\"], basePath: \"/site\", trailingSlash: true\n}\n", settings{}},
		{"module.exports = { /* routes\u2029 */ basePath: \"/site\" }\n", settings{}},
		{"const config = { experimental: {} }; // update\u2028Object.assign(config, { basePath: \"/site\" });\nmodule.exports = config\n", settings{}},
		{"const config = { experimental: {} }; Object.assign(c\\u006fnfig, { basePath: \"/site\" }); module.exports = config\n", settings{}},
		{"const caf\u00e9 = 1;\nmodule.exports = { basePath: \"/site\" }\n", settings{}},
		{"const config = { basePath: \"/docs\" };\n<!-- Object.assign(config, { basePath: \"/site\" })\nmodule.exports = config;\n", settings{}},
		// module.exports = and export default count only at the start of a top-level statement
		// that always runs, and the statement must end after the object.
		{"if (false)\n  module.exports = { pageExtensions: [\"jsx\"], basePath: \"/site\", trailingSlash: true }\n", settings{}},
		{"if (false) module.exports = { basePath: \"/site\" }\n", settings{}},
		{"while (dev)\nmodule.exports = { basePath: \"/site\" }\n", settings{}},
		{"if (dev) {} else\nmodule.exports = { basePath: \"/site\" }\n", settings{}},
		{"dev &&\nmodule.exports = { basePath: \"/site\" }\n", settings{}},
		{"dev ? 0 : module.exports = { basePath: \"/site\" }\n", settings{}},
		{"routes:\nmodule.exports = { basePath: \"/site\" }\n", settings{}},
		{"if (skip) return\nmodule.exports = { basePath: \"/site\" }\n", settings{}},
		{"if (skip) return;\nmodule.exports = { basePath: \"/site\" };\n", settings{}},
		{"export default {} as any < 2 ? {} : { basePath: \"/site\", pageExtensions: [\"jsx\"] };\n", settings{}},
		{"export default { basePath: \"/site\" } satisfies Record<string, unknown>;\n", settings{}},
		{"export default { basePath: \"/site\" } as NextConfig\n? {} : {}\n", settings{}},
		{"module.exports = { basePath: \"/site\" } + 1;\n", settings{}},
		{"module.exports = { basePath: \"/site\" }\n.basePath\n", settings{}},
		{"const path = require(\"node:path\")\nmodule.exports = { basePath: \"/docs\" }\n", known(def, "/docs", false)},
		{"import type { NextConfig } from \"next\"\nconst nextConfig = { basePath: \"/docs\" } as const satisfies import(\"next\").NextConfig\nexport default nextConfig\n", known(def, "/docs", false)},
		{"\"use strict\";\n;\ntype A = { a: 1 } | { b: 2 }\ninterface B { b: 2 }\nexport type C = A\nconst {\n  a,\n} = require(\"x\")\nexport default { basePath: \"/docs\" }\n", known(def, "/docs", false)},
		// Only imports, const, type and interface declarations and the export can be top-level
		// statements. Any other statement can skip the export or change the object.
		{"if (dev) { console.log(1) } module.exports = { basePath: \"/docs\" }\n", settings{}},
		{"export default { basePath: \"/docs\" } satisfies next.NextConfig as NextConfig\nconsole.log(1)\n", settings{}},
		{"if (process.env.NODE_ENV === \"production\") {\n  return;\n}\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"{ if (skip) return }\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"const a = 1\n{ if (skip) return }\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"interface A {} if (skip) { return }\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"try { if (skip) return } finally {}\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"function f() {}\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"let x = 1\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"process.exitCode = 0\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"const a = 1; for (;;) break; module.exports = { basePath: \"/docs\" };\n", settings{}},
		{"import(\"./x.mjs\")\nexport default { basePath: \"/docs\" };\n", settings{}},
		// A statement keyword or ++ outside brackets, or a return outside a function, makes the file
		// unknown however Morph splits it into statements.
		{"const plugin = require(\"node:path\").default\nif (process.env.NODE_ENV === \"production\") { return; }\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"const a = b.c++\nif (skip) { return }\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"const a = of\n{ if (skip) return }\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"const a = 1;\n{\n  label: { break label }\n  return\n}\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		{"const x = cond ? 1 : 2\nfor (;;) {}\nmodule.exports = { basePath: \"/docs\" };\n", settings{}},
		// A property named like a keyword is a name, and the next line starts a statement.
		{"const sep = require(\"node:path\").default\nmodule.exports = { basePath: \"/docs\" }\n", known(def, "/docs", false)},
		{"const p = load().catch(() => null).finally(() => {})\nmodule.exports = { basePath: \"/docs\" }\n", known(def, "/docs", false)},
		// An import split before its module string and an interface body on the next line.
		{"import type { NextConfig } from\n  \"next\";\nconst config = { basePath: \"/docs\" } satisfies NextConfig;\nexport default config;\n", known(def, "/docs", false)},
		{"interface Extra\n{\n  a: string\n}\nexport default { basePath: \"/docs\" };\n", known(def, "/docs", false)},
		{"import data from \"./data.json\" with { type: \"json\" };\nexport default { basePath: \"/docs\" };\n", known(def, "/docs", false)},
		// Other changes of the object through another name.
		{"const config = { experimental: {} }; const alias = config; Object.assign(alias, { basePath: \"/site\" }); module.exports = config\n", settings{}},
		{"const config = { experimental: {} }; function setup(o) { Object.assign(o, { basePath: \"/site\" }) } setup(config); module.exports = config\n", settings{}},
		{"module.exports = { experimental: {} };\nmodule.exports = { basePath: \"/site\" };\n", settings{}},
		{"module.exports = { experimental: {}, ...(false ? { basePath: \"/site\" } : {}) };\n", settings{}},
	} {
		if got := ReadNextSettings([]byte(tc.src)); !slices.Equal(got.PageExtensions, tc.want.PageExtensions) || (got.PageExtensions == nil) != (tc.want.PageExtensions == nil) || got.BasePath != tc.want.BasePath || got.BasePathKnown != tc.want.BasePathKnown || got.TrailingSlash != tc.want.TrailingSlash || got.TrailingSlashKnown != tc.want.TrailingSlashKnown {
			t.Errorf("ReadNextSettings(%q) = %+v, want %+v", tc.src, got, tc.want)
		}
	}
}

func TestFindNextConfig(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "app")
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(parent, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if c := FindNextConfig(root); c.Name != "" || c.Source != nil || c.Err != nil || c.Ignored != nil {
		t.Fatalf("%+v", c)
	}
	// Next.js 16 reads next.config.js first, and never next.config.cjs.
	write("app/next.config.cjs", "module.exports = {}")
	write("app/next.config.mts", "export default {}")
	if c := FindNextConfig(root); c.Name != "next.config.mts" || string(c.Source) != "export default {}" || c.Ignored != nil {
		t.Fatalf("%+v", c)
	}
	write("app/next.config.ts", "export default {}")
	write("app/next.config.js", "module.exports = { basePath: '/docs' }")
	if c := FindNextConfig(root); c.Name != "next.config.js" || !slices.Equal(c.Ignored, []string{"next.config.ts", "next.config.mts"}) {
		t.Fatalf("%+v", c)
	}
	// Without a config file in the app folder, Next.js reads the one of the nearest parent folder.
	for _, name := range []string{"next.config.cjs", "next.config.mts", "next.config.ts", "next.config.js"} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "next.config.js"), 0755); err != nil {
		t.Fatal(err)
	}
	write("next.config.mjs", "export default {}")
	if c := FindNextConfig(root); c.Name != "../next.config.mjs" || string(c.Source) != "export default {}" || c.Fallback != nil {
		t.Fatalf("%+v", c)
	}
	// Next.js reads next.config.mts only when Node.js supports TypeScript, and else the file that it
	// finds without it. Morph knows a setting only when both files give it the same value.
	write("app/next.config.mts", "export default { basePath: \"/docs\", trailingSlash: true }")
	write("next.config.mjs", "export default { basePath: \"/docs\", pageExtensions: [\"tsx\"] }")
	c := FindNextConfig(root)
	if c.Name != "next.config.mts" || c.Fallback == nil || c.Fallback.Name != "../next.config.mjs" {
		t.Fatalf("%+v", c)
	}
	differ, unread := c.Undecided()
	if s := c.Settings(); s.PageExtensions != nil || !s.BasePathKnown || s.BasePath != "/docs" || s.TrailingSlashKnown || !slices.Equal(differ, []string{"pageExtensions", "trailingSlash"}) || unread != nil {
		t.Fatalf("%+v %v %v", s, differ, unread)
	}
	write("next.config.mjs", "export default { basePath: \"/docs\", trailingSlash: true }")
	c = FindNextConfig(root)
	if differ, unread := c.Undecided(); differ != nil || unread != nil || !reflect.DeepEqual(c.Settings(), NextSettings{PageExtensions: DefaultPageExtensions, BasePath: "/docs", BasePathKnown: true, TrailingSlash: true, TrailingSlashKnown: true}) {
		t.Fatalf("%+v", c.Settings())
	}
	// A fallback that Morph cannot read leaves the settings unknown, but it does not set them
	// differently: both files can set the same value.
	write("next.config.mjs", "const withX = (c) => c;\nexport default withX({ basePath: \"/docs\", trailingSlash: true });\n")
	c = FindNextConfig(root)
	if differ, unread := c.Undecided(); differ != nil || !slices.Equal(unread, []string{"pageExtensions", "basePath", "trailingSlash"}) || c.Settings().BasePathKnown {
		t.Fatalf("%v %v %+v", differ, unread, c.Settings())
	}
	// A next.config.ts next to it wins in every Node.js: Next.js compiles it by itself.
	write("app/next.config.ts", "export default {}")
	if c := FindNextConfig(root); c.Name != "next.config.ts" || c.Fallback != nil || !slices.Equal(c.Ignored, []string{"next.config.mts"}) {
		t.Fatalf("%+v", c)
	}
	for _, name := range []string{"next.config.ts", "next.config.mts"} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	// A file that Morph cannot read is unknown, not absent.
	write("app/next.config.ts", "export default {}")
	if err := os.Chmod(filepath.Join(root, "next.config.ts"), 0); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		if c := FindNextConfig(root); c.Name != "next.config.ts" || c.Err == nil {
			t.Fatalf("%+v", c)
		}
	}
}

func TestMentions(t *testing.T) {
	for _, tc := range []struct {
		src, setting string
		want         bool
	}{
		{"export default withPlugin({ basePath: base });\n", "basePath", true},
		{"export default withPlugin({});\n// basePath: \"/docs\"\n", "basePath", false},
		{"export default withPlugin({ trailingSlash: slash });\n", "trailingSlash", true},
		// Next.js 16 reads exportTrailingSlash, the old name of trailingSlash.
		{"export default withPlugin({ exportTrailingSlash: slash });\n", "trailingSlash", true},
		{"export default withPlugin({ exportTrailingSlash: slash });\n", "basePath", false},
		// Only code counts: a string counts only as a property key or an index.
		{"export default withX({ experimental: { goRoutes: true } });", "goRoutes", true},
		{"export default withX({ experimental: { \"goRoutes\": true } });", "goRoutes", true},
		{"config.experimental['goRoutes'] = true;", "goRoutes", true},
		{"export default isDev ? { goRoutes } : {};", "goRoutes", true},
		{"const città = \"goRoutes: true\";\nexport default {};", "goRoutes", false},
		{"const cönfig = { env: { X: \"goRoutes\" } };", "goRoutes", false},
		{"export default {}; /* goRoutes */", "goRoutes", false},
		{"const a = \"goRoutesX\"; export default { myGoRoutes: true };", "goRoutes", false},
		{"export default withPlugin({ env: { A: \"basePath\" } });", "basePath", false},
		// Strings outside keys and indexes, templates and regular expressions are text.
		{"const labels = [\"goRoutes\"];\nexport default () => ({});\n", "goRoutes", false},
		{"const re = /goRoutes/;\nexport default () => ({});\n", "goRoutes", false},
		{"const t = `goRoutes`;\nexport default () => ({});\n", "goRoutes", false},
		{"const t = `${a}goRoutes`;\nexport default () => ({});\n", "goRoutes", false},
		{"const label = process.env.X ? \"goRoutes\" : \"test\";\nexport default () => ({});\n", "goRoutes", false},
		{"import shared from \"./shared.mjs\"; const note = `goRoutes`; export default { ...shared };", "goRoutes", false},
		{"export default f(\"goRoutes\", { a: [1, \"goRoutes\"] });", "goRoutes", false},
		{"export default x(`basePath`);", "basePath", false},
		{"export default {}; // goRoutes", "goRoutes", false},
		// A statement follows the condition of if, while, for and with, and a block or a function
		// declaration, so a slash there starts a regular expression and a bracket an array.
		{"if (process.env.DEBUG) /goRoutes/.test(\"x\");\nexport default () => ({});\n", "goRoutes", false},
		{"if (process.env.DEBUG) [\"goRoutes\"].forEach(console.log);\nexport default () => ({});\n", "goRoutes", false},
		{"while (f(a)) /goRoutes/.test(\"x\");\nexport default () => ({});\n", "goRoutes", false},
		{"for (const a of b) [\"goRoutes\"].forEach(console.log);\nexport default () => ({});\n", "goRoutes", false},
		{"for await (const a of b) /goRoutes/.test(a);\nexport default () => ({});\n", "goRoutes", false},
		{"function f() {}\n/goRoutes/.test(\"x\");\nexport default () => ({});\n", "goRoutes", false},
		{"function f() {}\n[\"goRoutes\"].forEach(console.log);\nexport default () => ({});\n", "goRoutes", false},
		{"if (a) {}\n/goRoutes/.test(\"x\");\nexport default () => ({});\n", "goRoutes", false},
		// After other parentheses, a slash is a division and a bracket an index.
		{"const x = f(a) / goRoutes;\nexport default () => ({});\n", "goRoutes", true},
		{"const x = a.if(b) / goRoutes;\nexport default () => ({});\n", "goRoutes", true},
		{"getConfig()[\"goRoutes\"] = true;\nexport default () => ({});\n", "goRoutes", true},
		// Identifiers, keys, computed keys and indexes are code.
		{"export default { experimental: { [\"goRoutes\"]: true } };", "goRoutes", true},
		{"config.experimental.goRoutes = true;", "goRoutes", true},
		{"export default withX({ experimental: { goRoutes: true }, ä: 1 });", "goRoutes", true},
		{"\ufeffexport default { goRoutes };", "goRoutes", true},
		// Source that Morph cannot split into tokens counts as no code.
		{"export default { goRoutes: true, a: \"", "goRoutes", false},
	} {
		if got := (NextConfigFile{Name: "next.config.mjs", Source: []byte(tc.src)}).Mentions(tc.setting); got != tc.want {
			t.Errorf("Mentions(%q) in %q = %v, want %v", tc.setting, tc.src, got, tc.want)
		}
	}
}

// Only a key or a property access names goRoutes for init: a name that a regular expression or an
// array of strings has is text, also where Morph can read a slash as a division or a bracket as an
// index.
func TestNamesProperty(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want bool
	}{
		{"export default withX({ experimental: { goRoutes: true } });", true},
		{"export default withX({ experimental: { \"goRoutes\": true } });", true},
		{"export default withX({ experimental: { 'goRoutes': true } });", true},
		{"const goRoutes = true;\nexport default withX({ experimental: { goRoutes } });", true},
		{"export default isDev ? { a, goRoutes, b } : {};", true},
		{"config.experimental.goRoutes = true;\nexport default withX(config);", true},
		{"export default withX({ experimental: base.experimental?.goRoutes ? {} : {} });", true},
		{"export default withX({ experimental: { goRoutes: true }, \u00e4: 1 });", true},
		{"\ufeffexport default { goRoutes };", true},
		{"export default isDev ? {} : { experimental: { goRoutes: true } };", true},
		{"export default process.env.X\n  ? {}\n  : { experimental: { goRoutes: true } };", true},
		{"export default () => ({ experimental: { goRoutes: true } });", true},
		{"export default function () { return { experimental: { goRoutes: true } } }", true},
		{"module.exports = { ...base, experimental: { ...base.experimental, goRoutes: true } };", true},
		{"export default withX(base, { goRoutes });", true},
		{"const a = b || { goRoutes: true };\nexport default withX(a);", true},
		{"export default withX([{ goRoutes: true }]);", true},
		{"const config = {};\nconfig.experimental ??= { goRoutes: true };\nexport default withX(config);", true},
		{"const config = {};\nconfig.experimental ||= { goRoutes: true };\nexport default withX(config);", true},
		{"const config = {};\nconfig.experimental &&= { goRoutes: true };\nexport default withX(config);", true},
		{"export default withX(f({ goRoutes: true }));", true},
		{"const a = {};\nexport default process.env.X ? withA(a, { experimental: { goRoutes: true } }) : a;", true},
		{"export default a ? b ? {} : {} : { goRoutes: true };", true},
		{"export default { a: c ? 1 : 2, b: { goRoutes: true } };", true},
		{"export default withX(c ? {} : { goRoutes: true });", true},
		{"export default withX(c ? 1 : 2, { goRoutes: true });", true},
		// Types and destructuring patterns are not objects.
		{"type Config = { experimental?: { goRoutes: boolean } };\nconst config: Config = {};\nexport default () => config;\n", false},
		{"type Flags<T> = { goRoutes: T };\nexport default () => ({});\n", false},
		{"const read = ({ goRoutes }) => goRoutes;\nexport default () => ({});\n", false},
		{"const read = ({ goRoutes }: Flags) => goRoutes;\nexport default () => ({});\n", false},
		{"function read({ goRoutes }) { return goRoutes }\nexport default () => ({});\n", false},
		{"const read = function ({ goRoutes }) { return goRoutes };\nexport default () => ({});\n", false},
		{"({ goRoutes } = flags);\nexport default () => ({});\n", false},
		{"export default (c: { goRoutes: boolean }) => ({});\n", false},
		{"export default (a, c: { x: { goRoutes: boolean } }) => ({});\n", false},
		{"export default (a, { goRoutes }) => ({});\n", false},
		{"export default function (a, { goRoutes }) { return {} }\n", false},
		// Bare names, strings in brackets, text and comments do not count.
		{"const goRoutes = true;\nexport default () => ({});\n", false},
		{"const x = f(a) - goRoutes;\nexport default () => ({});\n", false},
		{"config.experimental['goRoutes'] = true;\nexport default () => ({});\n", false},
		{"getConfig()[\"goRoutes\"] = true;\nexport default () => ({});\n", false},
		{"export default { experimental: { [\"goRoutes\"]: true } };", false},
		{"const f = (a, goRoutes: boolean) => a;\nexport default () => ({});\n", false},
		{"const labels = [\"goRoutes\"];\nexport default () => ({});\n", false},
		{"const re = /goRoutes/;\nexport default () => ({});\n", false},
		{"const t = `goRoutes`;\nexport default () => ({});\n", false},
		{"const label = process.env.X ? \"goRoutes\" : \"test\";\nexport default () => ({});\n", false},
		{"export default f(\"goRoutes\", { a: [1, \"goRoutes\"] });", false},
		{"export default {}; // goRoutes", false},
		{"export default {}; /* config.goRoutes */", false},
		{"const a = \"goRoutesX\"; export default { myGoRoutes: true };", false},
		// The repros of the review: after an import without a semicolon, break or a closing brace, a
		// regular expression or an array is not code, whatever Morph reads there.
		{"import \"node:path\"\n/goRoutes/.test(\"x\");\nexport default () => ({});\n", false},
		{"import \"node:path\"\n[\"goRoutes\"].forEach(() => {});\nexport default () => ({});\n", false},
		{"for (;;) { break\n/goRoutes/.test(\"x\") }\nexport default () => ({});\n", false},
		{"for (;;) { break\n[\"goRoutes\"].forEach(f) }\nexport default () => ({});\n", false},
		{"if (a) {}\n[\"goRoutes\"].forEach(f);\nexport default () => ({});\n", false},
		{"if (a) {}\n/goRoutes/.test(\"x\");\nexport default () => ({});\n", false},
		{"if (process.env.DEBUG) /goRoutes/.test(\"x\");\nexport default () => ({});\n", false},
		{"function f() {}\n[\"goRoutes\"].forEach(console.log);\nexport default () => ({});\n", false},
		// A regular expression that Morph reads as a division could hold a key or a property
		// access, so no name counts in a file with a division.
		{"import \"node:path\"\n/a.goRoutes/.test(\"x\");\nexport default () => ({});\n", false},
		{"import \"node:path\"\n/{goRoutes:1}/.test(\"x\");\nexport default () => ({});\n", false},
		{"export default withX({ experimental: { goRoutes: true }, a: 1 / 2 });", false},
		{"let a = 1; a /= 2;\nexport default withX({ experimental: { goRoutes: true } });", false},
		// The braces of an import or an export, a block and a block label are not an object
		// literal, so a name there is not a key or a shorthand property.
		{"import { goRoutes } from \"./flags.mjs\";\nexport default () => ({});\n", false},
		{"import flags, { goRoutes } from \"./flags.mjs\";\nexport default () => ({});\n", false},
		{"import {\n  goRoutes,\n} from \"./flags.mjs\";\nexport default () => ({});\n", false},
		{"const goRoutes = false;\nexport { goRoutes };\nexport default () => ({});\n", false},
		{"export { goRoutes } from \"./flags.mjs\";\nexport default () => ({});\n", false},
		{"export default () => { goRoutes };\n", false},
		{"export default () => { goRoutes: true };\n", false},
		{"import \"node:path\"\nif (process.env.X) { goRoutes: for (;;) break goRoutes }\nexport default () => ({})\n", false},
		{"goRoutes: { break goRoutes }\nexport default () => ({});\n", false},
		{"const flag = process.env.X ? 1 : 0\nouter: { goRoutes: for (;;) break goRoutes }\nexport default () => ({});\n", false},
		{"switch (a) { case 1: { goRoutes: 1 } }\nexport default () => ({});\n", false},
		{"function f() { return\n{ goRoutes: true } }\nexport default () => ({});\n", false},
		{"const c: { goRoutes: boolean } = f();\nexport default () => ({});\n", false},
		{"type Flags = { goRoutes: boolean };\nexport default () => ({});\n", false},
		{"export type Flags = {goRoutes: boolean};\nexport default () => ({});\n", false},
		// Source that Morph cannot split into tokens names nothing.
		{"export default { goRoutes: true, a: \"", false},
	} {
		if got := (NextConfigFile{Name: "next.config.mjs", Source: []byte(tc.src)}).NamesProperty("goRoutes"); got != tc.want {
			t.Errorf("NamesProperty in %q = %v, want %v", tc.src, got, tc.want)
		}
	}
	// init asks about the fallback separately, so only the file itself counts.
	fallback := NextConfigFile{Name: "next.config.mts", Source: []byte("export default withX({});\n"), Fallback: &NextConfigFile{Name: "../next.config.mjs", Source: []byte("export default withX({ experimental: { goRoutes: true } });\n")}}
	if fallback.NamesProperty("goRoutes") || !fallback.Fallback.NamesProperty("goRoutes") {
		t.Error("fallback")
	}
}
