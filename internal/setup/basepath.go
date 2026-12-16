package setup

import (
	"bytes"
	"regexp"
)

var (
	basePathKey = regexp.MustCompile(`\bbasePath\b`)
	// basePath set to one string literal that nothing follows but the end of the property.
	basePathString = regexp.MustCompile(`["']?\bbasePath["']?\s*:\s*(?:"([^"\\\n]*)"|'([^'\\\n]*)'|` + "`([^`\\\\$]*)`" + `)\s*[,}]`)
)

// BasePath returns the basePath of a Next.js config. set is false when the config does not mention
// basePath. literal is false when the value is not one plain string, such as process.env.BASE_PATH
// or a variable, so the caller cannot know the value.
func BasePath(src []byte) (value string, set, literal bool) {
	clean := Clean(src)
	keys := len(basePathKey.FindAllIndex(clean, -1))
	if keys == 0 {
		return "", false, false
	}
	m := basePathString.FindAllSubmatch(clean, -1)
	if keys != 1 || len(m) != 1 {
		return "", true, false
	}
	return string(m[0][1]) + string(m[0][2]) + string(m[0][3]), true, true
}

var configWrapper = regexp.MustCompile(`\b(?:export\s+default\s+|module\.exports\s*=\s*)([\w$]+)\s*\(`)

// ComposedConfig recognizes an exported wrapper call or a spread in the config
// object itself. Spreads inside nested options cannot supply a basePath.
func ComposedConfig(src []byte) bool {
	// Ignore comments and quoted text, including braces in string literals.
	code := tokens.ReplaceAll(src, []byte(" "))
	if m := configWrapper.FindSubmatch(code); m != nil && string(m[1]) != "async" && string(m[1]) != "function" {
		return true
	}
	at := configObject.FindIndex(code)
	if at == nil {
		return false
	}
	depth := 1
	for i := at[1]; i < len(code) && depth > 0; i++ {
		switch code[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case '.':
			if depth == 1 && bytes.HasPrefix(code[i:], []byte("...")) {
				return true
			}
		}
	}
	return false
}
