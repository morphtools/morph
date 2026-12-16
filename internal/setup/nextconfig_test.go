package setup

import (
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
		{"const nextConfig = {\n  pageExtensions: [\n    'page.tsx',\n    'api.ts',\n  ],\n};\n", []string{"page.tsx", "api.ts"}, true},
		{"module.exports = { \"pageExtensions\": [] }\n", []string{}, true},
		{"export default { pageExtensions: extensions };\n", nil, false},
		{"export default { pageExtensions: [...defaults, \"mdx\"] };\n", nil, false},
		{"export default { pageExtensions: [`mdx`] };\n", nil, false},
		{"export default { pageExtensions: isProd ? [\"tsx\"] : [\"tsx\", \"mdx\"] };\n", nil, false},
		{"const pageExtensions = [\"tsx\"];\nexport default { pageExtensions };\n", nil, false},
	} {
		exts, known := PageExtensions([]byte(tc.src))
		if !slices.Equal(exts, tc.exts) || known != tc.known {
			t.Errorf("PageExtensions(%q) = %q %v, want %q %v", tc.src, exts, known, tc.exts, tc.known)
		}
	}
}
