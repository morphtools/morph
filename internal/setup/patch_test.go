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
			"import type { NextConfig } from \"next\";\n\nconst nextConfig: NextConfig = {\n  experimental: { goRoutes: true },\n  /* config options here */\n};\n\nexport default nextConfig;\n",
		},
		{
			"existing experimental object",
			"const nextConfig = {\n\treactStrictMode: true,\n\texperimental: {\n\t\tviewTransition: true,\n\t},\n};\n",
			"const nextConfig = {\n\treactStrictMode: true,\n\texperimental: {\n\t\tgoRoutes: true,\n\t\tviewTransition: true,\n\t},\n};\n",
		},
		{"empty experimental object", "export default { experimental: {} };\n", "export default { experimental: { goRoutes: true } };\n"},
		{"inline default export", "export default { reactStrictMode: true };\n", "export default { experimental: { goRoutes: true }, reactStrictMode: true };\n"},
		{"empty CommonJS export", "module.exports = {};\n", "module.exports = { experimental: { goRoutes: true } };\n"},
		{"empty multiline object", "const nextConfig = {\n};\n", "const nextConfig = {\n  experimental: { goRoutes: true }\n};\n"},
		{"already enabled", "export default { experimental: { goRoutes: true } };\n", "export default { experimental: { goRoutes: true } };\n"},
		{
			"comment mentions goRoutes",
			"const nextConfig = {\n  // goRoutes and experimental: { } go here\n};\n",
			"const nextConfig = {\n  experimental: { goRoutes: true },\n  // goRoutes and experimental: { } go here\n};\n",
		},
		{"CRLF", "const nextConfig = {\r\n  reactStrictMode: true,\r\n};\r\n", "const nextConfig = {\r\n  experimental: { goRoutes: true },\r\n  reactStrictMode: true,\r\n};\r\n"},
		// Strings, regular expressions and templates are not code.
		{"string mentions experimental", "module.exports = {env:{TEXT:\"experimental: { example }\"}}", "module.exports = {experimental: { goRoutes: true }, env:{TEXT:\"experimental: { example }\"}}"},
		{"string mentions goRoutes", "const note=\"goRoutes: true\"; module.exports={};", "const note=\"goRoutes: true\"; module.exports={ experimental: { goRoutes: true } };"},
		{"enabled with as const", "import type { NextConfig } from \"next\";\nconst nextConfig = { experimental: { goRoutes: true as const } } satisfies NextConfig;\nexport default nextConfig;\n", "import type { NextConfig } from \"next\";\nconst nextConfig = { experimental: { goRoutes: true as const } } satisfies NextConfig;\nexport default nextConfig;\n"},
		{"string value goRoutes", "module.exports = { env: { MODE: \"goRoutes\" } };\n", "module.exports = { experimental: { goRoutes: true }, env: { MODE: \"goRoutes\" } };\n"},
		{"string value experimental", "module.exports = { env: { MODE: \"experimental\" }, experimental: {} };\n", "module.exports = { env: { MODE: \"experimental\" }, experimental: { goRoutes: true } };\n"},
		{"regular expression mentions goRoutes", "const re = /goRoutes: true/; module.exports={};", "const re = /goRoutes: true/; module.exports={ experimental: { goRoutes: true } };"},
		{"template mentions goRoutes", "module.exports = { env: { A: `goRoutes: true ${x}` } };", "module.exports = { experimental: { goRoutes: true }, env: { A: `goRoutes: true ${x}` } };"},
		{"quoted keys", "export default { \"experimental\": { \"ppr\": true } };\n", "export default { \"experimental\": { goRoutes: true, \"ppr\": true } };\n"},
		{"two configs, both enabled", "const dev = { experimental: { goRoutes: true } };\nconst prod = { experimental: { goRoutes: true, ppr: true } };\nexport default isDev ? dev : prod;\n", "const dev = { experimental: { goRoutes: true } };\nconst prod = { experimental: { goRoutes: true, ppr: true } };\nexport default isDev ? dev : prod;\n"},
		{"byte order mark", "\ufeffmodule.exports = {};\n", "\ufeffmodule.exports = { experimental: { goRoutes: true } };\n"},
	} {
		got, ok := NextConfig([]byte(tc.in))
		if !ok || string(got) != tc.want {
			t.Errorf("%s: got %v\n%s", tc.name, ok, got)
		}
	}
	for _, in := range []string{
		"export default withPlugins([plugin], { output: \"standalone\" });\n",
		"const experimental = { ppr: true };\nexport default { experimental };\n",
		"const a = {};\nconst nextConfig = {};\nexport default {};\n",
		"export default { experimental: { goRoutes: false } };\n",
		"const goRoutes = true;\nexport default { experimental: { goRoutes } };\n",
		// goRoutes set to another value, or named elsewhere.
		"module.exports = { experimental: { goRoutes: true && false } };\n",
		"module.exports = { experimental: { goRoutes: true }, other: { goRoutes: false } };\n",
		"const nextConfig = { experimental: { goRoutes: true } };\nnextConfig.experimental.goRoutes = false;\nexport default nextConfig;\n",
		"const nextConfig = { experimental: {} };\nnextConfig.experimental[\"goRoutes\"] = false;\nexport default nextConfig;\n",
		// experimental named in code, but not as one object to change.
		"const nextConfig = {};\nnextConfig.experimental = { ppr: true };\nexport default nextConfig;\n",
		"export default { experimental: { ppr: true }, other: { experimental: {} } };\n",
		// No config object at the top level, or a file that the tokens can get wrong.
		"if (dev) { module.exports = {} }\n",
		"module.exports = {\u00a0reactStrictMode: true };\n",
		"module.exports = { experim\\u0065ntal: { ppr: true } };\n",
		"module.exports = { // note\u2028experimental: { ppr: true },\n};\n",
		"module.exports = { a: 1,\nexperimental:",
		"a, experimental:",
	} {
		if got, ok := NextConfig([]byte(in)); ok || string(got) != in {
			t.Errorf("expected no change for %q, got %s", in, got)
		}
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
	// The root layout keeps the client in morph. The 0.1.0 entry for src/morph does not count.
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
