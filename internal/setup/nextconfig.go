package setup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// NextConfigNames are the names of the Next.js config file, in the order in which Morph reads them.
var NextConfigNames = []string{"next.config.ts", "next.config.mts", "next.config.mjs", "next.config.js", "next.config.cjs"}

// ReadNextConfig returns the name and the content of the Next.js config of the app in root, or ""
// and nil when the app has none.
func ReadNextConfig(root string) (string, []byte) {
	for _, name := range NextConfigNames {
		if raw, err := os.ReadFile(filepath.Join(root, name)); err == nil {
			return name, raw
		}
	}
	return "", nil
}

// DefaultPageExtensions are the extensions of the page and route files that Next.js serves when
// its config does not set pageExtensions.
var DefaultPageExtensions = []string{"tsx", "ts", "jsx", "js"}

var (
	pageExtensionsKey = regexp.MustCompile(`\bpageExtensions\b`)
	// pageExtensions set to one array literal that nothing follows but the end of the property.
	pageExtensionsList = regexp.MustCompile(`["']?\bpageExtensions["']?\s*:\s*\[([^\[\]]*)\]\s*[,}]`)
	stringLiteral      = regexp.MustCompile(`^\s*(?:"([^"\\\n]*)"|'([^'\\\n]*)')\s*$`)
)

// PageExtensions returns the extensions of the page and route files that Next.js serves, such as
// "tsx" for page.tsx, from the source of a Next.js config. It returns DefaultPageExtensions when the
// config does not mention pageExtensions, also when a plugin wraps the config. known is false when
// the value is not one array of plain strings, such as a variable, so the caller cannot know it.
func PageExtensions(src []byte) (exts []string, known bool) {
	clean := Clean(src)
	keys := len(pageExtensionsKey.FindAllIndex(clean, -1))
	if keys == 0 {
		return DefaultPageExtensions, true
	}
	m := pageExtensionsList.FindAllSubmatch(clean, -1)
	if keys != 1 || len(m) != 1 {
		return nil, false
	}
	exts = []string{}
	for _, item := range strings.Split(string(m[0][1]), ",") {
		if strings.TrimSpace(item) == "" {
			continue // Clean replaces a trailing comma with a space.
		}
		s := stringLiteral.FindStringSubmatch(item)
		if s == nil {
			return nil, false
		}
		exts = append(exts, s[1]+s[2])
	}
	return exts, true
}
