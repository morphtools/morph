package setup

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPageExtensions(t *testing.T) {
	for _, tc := range []struct {
		src   string
		exts  []string
		known bool
	}{
		{"export default {};\n", DefaultPageExtensions, true},
		{"export default withMDX({ experimental: { goRoutes: true } });\n", DefaultPageExtensions, true},
		{"export default {\n  // pageExtensions: [\"mdx\"],\n};\n", DefaultPageExtensions, true},
		{"export default { pageExtensions: [\"ts\", \"tsx\", \"mdx\"] };\n", []string{"ts", "tsx", "mdx"}, true},
		{"const nextConfig = {\n  pageExtensions: [\n    'page.tsx',\n    'api.ts',\n  ],\n};\nexport default nextConfig;\n", []string{"page.tsx", "api.ts"}, true},
		{"module.exports = { \"pageExtensions\": [] }\n", []string{}, true},
		{"import type { NextConfig } from \"next\";\nconst nextConfig: NextConfig = {\n  pageExtensions: [\"tsx\"],\n};\nexport default nextConfig;\n", []string{"tsx"}, true},
		{"const nextConfig = { pageExtensions: [\"js\"] };\nmodule.exports = nextConfig;\n", []string{"js"}, true},
		{"export default { pageExtensions: [\"tsx\"] } satisfies NextConfig;\n", []string{"tsx"}, true},
		{"const shared = { pageExtensions: [\"js\"] }.pageExtensions;\nexport default { a: 1 };\n", nil, false},
		// A spread before the property cannot replace it. Brackets in strings do not count.
		{"const open = \"{[(\";\nexport default { ...shared, env: { open }, pageExtensions: [\"tsx\"] };\n", []string{"tsx"}, true},
		{"export default { pageExtensions: extensions };\n", nil, false},
		{"export default { pageExtensions: [...defaults, \"mdx\"] };\n", nil, false},
		{"export default { pageExtensions: [`mdx`] };\n", nil, false},
		{"export default { pageExtensions: isProd ? [\"tsx\"] : [\"tsx\", \"mdx\"] };\n", nil, false},
		{"const pageExtensions = [\"tsx\"];\nexport default { pageExtensions };\n", nil, false},
		// Only the exported config object counts, with no spread after the property.
		{"module.exports = {\n  ...(process.env.USE_MDX === \"true\" ? { pageExtensions: [\"mdx\"] } : {}),\n};\n", nil, false},
		{"export default { pageExtensions: [\"tsx\"], ...shared };\n", nil, false},
		{"export default { experimental: { pageExtensions: [\"mdx\"] } };\n", nil, false},
		{"module.exports = (phase) => ({ pageExtensions: [\"mdx\"] });\n", nil, false},
		{"export default function config() {\n  return { pageExtensions: [\"mdx\"] };\n}\n", nil, false},
		{"export default withMDX({ pageExtensions: [\"mdx\", \"tsx\"] });\n", nil, false},
		{"const nextConfig = { pageExtensions: [\"mdx\", \"tsx\"] };\nexport default withMDX(nextConfig);\n", nil, false},
		{"let nextConfig = { pageExtensions: [\"tsx\"] };\nnextConfig = withX(nextConfig);\nexport default nextConfig;\n", nil, false},
		{"const nextConfig = { pageExtensions: [\"tsx\"] };\n", nil, false},
		{"const a = { pageExtensions: [\"tsx\"] };\nexport default b;\n", nil, false},
		{"if (x) { module.exports = { pageExtensions: [\"tsx\"] }; }\n", nil, false},
	} {
		exts, known := PageExtensions([]byte(tc.src))
		if !slices.Equal(exts, tc.exts) || known != tc.known {
			t.Errorf("PageExtensions(%q) = %q %v, want %q %v", tc.src, exts, known, tc.exts, tc.known)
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
	if c := FindNextConfig(root); c.Name != "../next.config.mjs" || string(c.Source) != "export default {}" {
		t.Fatalf("%+v", c)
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
