package setup

import (
	"bytes"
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
	// The value of a property: one array literal that nothing follows but the end of the property.
	arrayValue    = regexp.MustCompile(`^\s*:\s*\[([^\[\]]*)\]\s*[,}]`)
	stringLiteral = regexp.MustCompile(`^\s*(?:"([^"\\\n]*)"|'([^'\\\n]*)')\s*$`)
	// The start of the exported config: export default or module.exports =, but not ==.
	configExport = regexp.MustCompile(`\bexport\s+default\b|\bmodule\.exports\s*=`)
	jsIdentifier = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
)

// PageExtensions returns the extensions of the page and route files that Next.js serves, such as
// "tsx" for page.tsx, from the source of a Next.js config. It returns DefaultPageExtensions when the
// config does not mention pageExtensions, also when a plugin wraps the config.
//
// known is false when Morph cannot prove the value: it reads pageExtensions only as a property of
// the exported config object, set to an array of plain strings, with no spread after it that can
// replace it. The object is the one after export default or module.exports =, or the one that a
// const, let or var that these export is set to. A config that a function returns or that a
// plugin call wraps, a property in a conditional spread or a nested object, and a value that is
// a variable or an expression are unknown.
func PageExtensions(src []byte) (exts []string, known bool) {
	clean := Clean(src)
	keys := pageExtensionsKey.FindAllIndex(clean, -1)
	if len(keys) == 0 {
		return DefaultPageExtensions, true
	}
	if len(keys) != 1 {
		return nil, false
	}
	value, ok := exportedProperty(clean, keys[0][0], keys[0][1])
	if !ok {
		return nil, false
	}
	m := arrayValue.FindSubmatch(clean[value:])
	if m == nil {
		return nil, false
	}
	exts = []string{}
	for _, item := range strings.Split(string(m[1]), ",") {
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

// exportedProperty reports whether the property name at clean[start:end], in a config source that
// Clean returned, is a property of the exported config object with no spread after it in that
// object. It returns the offset after the name, where the colon of the property must follow.
func exportedProperty(clean []byte, start, end int) (int, bool) {
	code := codeOnly(clean)
	exports := configExport.FindAllIndex(code, -1)
	if len(exports) != 1 || depth(code, exports[0][0]) != 0 {
		return 0, false
	}
	at := skipSpace(code, exports[0][1])
	if at < len(code) && code[at] == '=' {
		return 0, false // module.exports == x
	}
	if name := jsIdentifier.Find(code[at:]); name != nil {
		// export default nextConfig, with a declaration such as const nextConfig = {. A call such as
		// withMDX(nextConfig), a member such as configs.app and a reassignment are unknown.
		next := skipSpace(code, at+len(name))
		if next < len(code) && strings.IndexByte("(.[`", code[next]) >= 0 {
			return 0, false
		}
		decl := regexp.MustCompile(`(?:^|[\s;])(?:const|let|var)\s+`+regexp.QuoteMeta(string(name))+`\s*(?::[^=;\n]*)?=\s*\{`).FindAllIndex(code, -1)
		if len(decl) != 1 || depth(code, decl[0][0]) != 0 {
			return 0, false
		}
		for _, a := range regexp.MustCompile(`(?:^|[^.\w$])`+regexp.QuoteMeta(string(name))+`\s*=[^=>]`).FindAllIndex(code, -1) {
			if a[0] < decl[0][0] || a[0] >= decl[0][1] {
				return 0, false
			}
		}
		at = decl[0][1] - 1
	}
	if at >= len(code) || code[at] != '{' {
		return 0, false
	}
	// A quoted name, such as "pageExtensions", starts at its quote.
	if start > 0 && (clean[start-1] == '"' || clean[start-1] == '\'') && end < len(clean) && clean[end] == clean[start-1] {
		start, end = start-1, end+1
	}
	before := bytes.TrimRight(code[:start], " \t\r\n")
	if len(before) == 0 || before[len(before)-1] != '{' && before[len(before)-1] != ',' {
		return 0, false
	}
	level, found := 0, false
	for i := at; i < len(code); i++ {
		switch code[i] {
		case '{', '[', '(':
			level++
		case '}', ']', ')':
			level--
			if level == 0 {
				return end, found
			}
		case '.':
			if level == 1 && found && bytes.HasPrefix(code[i:], []byte("...")) {
				return 0, false // A spread after the property can replace it.
			}
		}
		if i == start {
			found = level == 1
		}
	}
	return 0, false
}

// codeOnly returns a copy of a config source that Clean returned, with the text of string and
// template literals replaced by spaces, so that brackets in them do not count. Offsets stay the
// same.
func codeOnly(clean []byte) []byte {
	code := bytes.Clone(clean)
	for _, span := range tokens.FindAllIndex(clean, -1) {
		if c := clean[span[0]]; c == '"' || c == '\'' || c == '`' {
			for i := span[0] + 1; i < span[1]-1; i++ {
				code[i] = ' '
			}
		}
	}
	return code
}

// depth returns the number of brackets that are open at offset at of code.
func depth(code []byte, at int) int {
	n := 0
	for _, c := range code[:at] {
		switch c {
		case '{', '[', '(':
			n++
		case '}', ']', ')':
			n--
		}
	}
	return n
}

func skipSpace(code []byte, at int) int {
	for at < len(code) && strings.IndexByte(" \t\r\n", code[at]) >= 0 {
		at++
	}
	return at
}
