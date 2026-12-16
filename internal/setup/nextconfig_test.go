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
		{"export default { basePath: `/${name}` };\n", settings{PageExtensions: def, TrailingSlashKnown: true}},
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
	if s := c.Settings(); s.PageExtensions != nil || !s.BasePathKnown || s.BasePath != "/docs" || s.TrailingSlashKnown || !c.Undecided() {
		t.Fatalf("%+v", s)
	}
	write("next.config.mjs", "export default { basePath: \"/docs\", trailingSlash: true }")
	if c := FindNextConfig(root); c.Undecided() || !reflect.DeepEqual(c.Settings(), NextSettings{PageExtensions: DefaultPageExtensions, BasePath: "/docs", BasePathKnown: true, TrailingSlash: true, TrailingSlashKnown: true}) {
		t.Fatalf("%+v", c.Settings())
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
