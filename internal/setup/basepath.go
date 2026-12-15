package setup

import "regexp"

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
