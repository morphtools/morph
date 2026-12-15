package setup

import (
	"encoding/json"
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
			"{\n  \"name\": \"web\"\n}\n",
			"{\n  \"scripts\": {\n    \"dev\": \"morph dev\",\n    \"build\": \"morph check && next build\"\n  },\n  \"name\": \"web\"\n}\n",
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
}

func TestIgnores(t *testing.T) {
	eslint := "const eslintConfig = defineConfig([\n  ...nextVitals,\n  globalIgnores([\n    // Default ignores of eslint-config-next:\n    \".next/**\",\n  ]),\n]);\n"
	want := "const eslintConfig = defineConfig([\n  ...nextVitals,\n  globalIgnores([\n    \"src/morph/**\",\n    // Default ignores of eslint-config-next:\n    \".next/**\",\n  ]),\n]);\n"
	if got, ok := ESLint([]byte(eslint)); !ok || string(got) != want {
		t.Errorf("eslint: %v\n%s", ok, got)
	}
	if _, ok := ESLint([]byte("export default [{ rules: {} }];\n")); ok {
		t.Error("eslint: changed a config without globalIgnores")
	}
	for in, want := range map[string]string{
		"{}\n":                                    "{ \"ignorePatterns\": [\"src/morph/**\"] }\n",
		"{\n  \"plugins\": [\"react\"]\n}\n":      "{\n  \"ignorePatterns\": [\"src/morph/**\"],\n  \"plugins\": [\"react\"]\n}\n",
		"{\n\t\"ignorePatterns\": [\"dist\"]\n}":  "{\n\t\"ignorePatterns\": [\"src/morph/**\", \"dist\"]\n}",
		"{ \"ignorePatterns\": [] }":              "{ \"ignorePatterns\": [\"src/morph/**\"] }",
		"{ \"ignorePatterns\": [\"src/morph\"] }": "{ \"ignorePatterns\": [\"src/morph\"] }",
	} {
		if got, ok := IgnorePatterns([]byte(in)); !ok || string(got) != want {
			t.Errorf("ignorePatterns %q: %v %q", in, ok, got)
		}
	}
	for in, want := range map[string]string{
		"":                    "src/morph\n",
		"dist":                "dist\nsrc/morph\n",
		"dist\n/src/morph/\n": "dist\n/src/morph/\n",
	} {
		if got := string(IgnoreFile([]byte(in))); got != want {
			t.Errorf("ignore file %q: %q", in, got)
		}
	}
}
