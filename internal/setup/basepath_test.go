package setup

import "testing"

func TestBasePath(t *testing.T) {
	for _, tc := range []struct {
		src          string
		value        string
		set, literal bool
	}{
		{"export default { basePath: \"/docs\" };\n", "/docs", true, true},
		{"const nextConfig = {\n  basePath: '/docs',\n  trailingSlash: true,\n};\n", "/docs", true, true},
		{"export default {\n  basePath: `/docs`,\n};\n", "/docs", true, true},
		{"module.exports = { \"basePath\": \"/a/b\" }\n", "/a/b", true, true},
		{"export default { basePath: \"\" };\n", "", true, true},
		{"export default {};\n", "", false, false},
		{"export default {\n  // basePath: \"/docs\",\n};\n", "", false, false},
		{"export default { basePath: process.env.BASE_PATH };\n", "", true, false},
		{"export default { basePath: \"/docs\" + suffix };\n", "", true, false},
		{"export default { basePath: `/${name}` };\n", "", true, false},
		{"const basePath = \"/docs\";\nexport default { basePath };\n", "", true, false},
		{"export default { basePath: isProd ? \"/docs\" : \"\" };\n", "", true, false},
	} {
		value, set, literal := BasePath([]byte(tc.src))
		if value != tc.value || set != tc.set || literal != tc.literal {
			t.Errorf("BasePath(%q) = %q %v %v, want %q %v %v", tc.src, value, set, literal, tc.value, tc.set, tc.literal)
		}
	}
}

func TestComposedConfig(t *testing.T) {
	for src, want := range map[string]bool{
		"export default async (phase) => ({ experimental: {} })":                                    false,
		"module.exports = function (phase, defaults) { return {} }":                                 false,
		"export default { ...base }":                                                                true,
		"module.exports = withX(config)":                                                            true,
		"const nextConfig: NextConfig = { experimental: {}, ...shared }; export default nextConfig": true,
		"export default { experimental: { ...options }, list: [...items] }":                         false,
		"export default { title: '...base', /* ...shared */ }":                                      false,
		"export default {}; const other = { ...base }":                                              false,
		"// export default withX(config)\nexport default {}":                                        false,
	} {
		if got := ComposedConfig([]byte(src)); got != want {
			t.Errorf("ComposedConfig(%q) = %v", src, got)
		}
	}
}
