// Package setup changes the files of an existing Next.js app so that it uses Morph. Each function
// takes the current file content and returns the new content. It changes only what Morph needs and
// keeps the formatting of the rest. When a file has a shape that it does not understand, it reports
// that instead of guessing.
package setup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Ignored is the generated folder that linters and formatters must skip.
const Ignored = "src/morph"

var (
	experimentalObject = regexp.MustCompile(`\bexperimental\s*:\s*\{`)
	configObject       = regexp.MustCompile(`(?m)^[ \t]*(?:export\s+)?(?:const|let|var)\s+nextConfig\b[^=\n]*=\s*\{|\bexport\s+default\s+\{|\bmodule\.exports\s*=\s*\{`)
	globalIgnores      = regexp.MustCompile(`\bglobalIgnores\(\s*\[`)
	ignorePatterns     = regexp.MustCompile(`"ignorePatterns"\s*:\s*\[`)
)

// NextConfig enables experimental.goRoutes. It returns false when it cannot find the place for it.
func NextConfig(src []byte) ([]byte, bool) {
	if bytes.Contains(src, []byte("goRoutes")) {
		return src, true
	}
	if at := experimentalObject.FindAllIndex(src, -1); len(at) == 1 {
		return insert(src, at[0][1], "goRoutes: true"), true
	}
	if bytes.Contains(src, []byte("experimental")) {
		return src, false
	}
	if at := configObject.FindAllIndex(src, -1); len(at) == 1 {
		return insert(src, at[0][1], "experimental: { goRoutes: true }"), true
	}
	return src, false
}

// NewNextConfig is the configuration file for an app that has none.
func NewNextConfig(typescript bool) (string, []byte) {
	if typescript {
		return "next.config.ts", []byte(`import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  experimental: { goRoutes: true },
};

export default nextConfig;
`)
	}
	return "next.config.mjs", []byte("/** @type {import('next').NextConfig} */\nconst nextConfig = {\n  experimental: { goRoutes: true },\n};\n\nexport default nextConfig;\n")
}

// Scripts makes the dev script run morph dev and the build script run morph check first. It
// returns one message for each script that it cannot change safely.
func Scripts(raw []byte) ([]byte, []string, error) {
	var pkg struct{ Scripts map[string]string }
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return nil, nil, fmt.Errorf("package.json: %w", err)
	}
	var manual []string
	set := map[string]string{}
	dev, ok := pkg.Scripts["dev"]
	switch {
	case !ok:
		set["dev"] = "morph dev"
	case dev == "morph dev" || strings.HasPrefix(dev, "morph dev "):
	case dev == "next dev" || strings.HasPrefix(dev, "next dev "):
		set["dev"] = "morph" + strings.TrimPrefix(dev, "next")
	default:
		manual = append(manual, `Change the "dev" script in package.json to run "morph dev" in place of "next dev". morph dev gives its arguments to next dev.`)
	}
	build, ok := pkg.Scripts["build"]
	switch {
	case !ok:
		set["build"] = "morph check && next build"
	case strings.Contains(build, "morph check"):
	case build == "next build" || strings.HasPrefix(build, "next build "):
		set["build"] = "morph check && " + build
	default:
		manual = append(manual, `Add "morph check && " before "next build" in the "build" script of package.json.`)
	}
	if len(set) == 0 {
		return raw, manual, nil
	}
	if pkg.Scripts == nil {
		unit := indentUnit(raw)
		prop := `"scripts": {`
		for _, name := range []string{"dev", "build"} {
			if value, ok := set[name]; ok {
				prop += "\n" + unit + quote(name) + ": " + quote(value) + ","
			}
		}
		prop = strings.TrimSuffix(prop, ",") + "\n}"
		return insert(raw, bytes.IndexByte(raw, '{')+1, prop), manual, nil
	}
	start, _, err := valueSpan(raw, 0, "scripts")
	if err != nil {
		return nil, nil, err
	}
	type span struct {
		start, end int
		value      string
	}
	var spans []span
	var added []string
	for _, name := range []string{"dev", "build"} {
		value, ok := set[name]
		if !ok {
			continue
		}
		if _, exists := pkg.Scripts[name]; !exists {
			added = append(added, quote(name)+": "+quote(value))
			continue
		}
		s, e, err := valueSpan(raw, start, name)
		if err != nil {
			return nil, nil, err
		}
		spans = append(spans, span{s, e, quote(value)})
	}
	// Replace the later value first, so the offsets of the earlier one stay valid.
	if len(spans) == 2 && spans[0].start < spans[1].start {
		spans[0], spans[1] = spans[1], spans[0]
	}
	out := raw
	for _, s := range spans {
		out = join(out[:s.start], s.value, out[s.end:])
	}
	// The new scripts go first in the object, which starts before every replaced value.
	for i := len(added) - 1; i >= 0; i-- {
		out = insert(out, start+1, added[i])
	}
	return out, manual, nil
}

// ESLint adds the generated folder to the globalIgnores call of a flat config.
func ESLint(src []byte) ([]byte, bool) {
	if bytes.Contains(src, []byte(Ignored)) {
		return src, true
	}
	if at := globalIgnores.FindAllIndex(src, -1); len(at) == 1 {
		return insert(src, at[0][1], quote(Ignored+"/**")), true
	}
	return src, false
}

// IgnorePatterns adds the generated folder to the ignorePatterns of an Oxlint or Oxfmt config.
func IgnorePatterns(src []byte) ([]byte, bool) {
	if bytes.Contains(src, []byte(Ignored)) {
		return src, true
	}
	if at := ignorePatterns.FindAllIndex(src, -1); len(at) == 1 {
		return insert(src, at[0][1], quote(Ignored+"/**")), true
	}
	if bytes.Contains(src, []byte(`"ignorePatterns"`)) {
		return src, false
	}
	at := bytes.IndexByte(src, '{')
	if at < 0 {
		return src, false
	}
	return insert(src, at+1, `"ignorePatterns": [`+quote(Ignored+"/**")+`]`), true
}

// IgnoreFile adds the generated folder to a file such as .prettierignore.
func IgnoreFile(src []byte) []byte {
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.Trim(strings.TrimSpace(line), "/")
		if line == Ignored || line == Ignored+"/**" {
			return src
		}
	}
	if len(src) > 0 && !bytes.HasSuffix(src, []byte("\n")) {
		src = append(bytes.Clone(src), '\n')
	}
	return append(bytes.Clone(src), Ignored+"\n"...)
}

// insert puts item first in the object or array whose opening bracket ends at offset at. It
// follows the layout of the next item: on its own line with the same indent, or inline.
func insert(src []byte, at int, item string) []byte {
	rest := src[at:]
	trimmed := bytes.TrimLeft(rest, " \t")
	empty := len(trimmed) > 0 && (trimmed[0] == '}' || trimmed[0] == ']')
	var text string
	if len(trimmed) > 0 && (trimmed[0] == '\n' || trimmed[0] == '\r') {
		indent, closing := nextIndent(trimmed)
		if closing {
			indent += indentUnit(src)
		}
		item = strings.ReplaceAll(item, "\n", "\n"+indent)
		text = "\n" + indent + item
		if !closing {
			text += ","
		}
		return join(src[:at], text, rest)
	}
	if empty && trimmed[0] == ']' {
		return join(src[:at], item, trimmed)
	}
	if empty {
		return join(src[:at], " "+item+" ", trimmed)
	}
	if len(trimmed) == len(rest) {
		return join(src[:at], item+", ", rest)
	}
	return join(src[:at], " "+item+",", rest)
}

// nextIndent returns the indent of the first line that is not empty, and whether that line closes
// the object or array.
func nextIndent(src []byte) (string, bool) {
	for _, line := range strings.Split(string(src), "\n") {
		content := strings.TrimLeft(line, " \t")
		if strings.TrimSpace(content) == "" {
			continue
		}
		return line[:len(line)-len(content)], content[0] == '}' || content[0] == ']'
	}
	return "", true
}

// indentUnit is the indent of the first indented line, or two spaces.
func indentUnit(src []byte) string {
	for _, line := range strings.Split(string(src), "\n") {
		content := strings.TrimLeft(line, " \t")
		if content != "" && len(content) < len(line) {
			return line[:len(line)-len(content)]
		}
	}
	return "  "
}

// valueSpan finds the value of key in the JSON object that starts at offset start of raw.
func valueSpan(raw []byte, start int, key string) (int, int, error) {
	dec := json.NewDecoder(bytes.NewReader(raw[start:]))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return 0, 0, fmt.Errorf("package.json: expected an object")
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return 0, 0, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return 0, 0, err
		}
		if name == key {
			end := start + int(dec.InputOffset())
			return end - len(value), end, nil
		}
	}
	return 0, 0, fmt.Errorf("package.json: %q not found", key)
}

func join(before []byte, text string, after []byte) []byte {
	out := make([]byte, 0, len(before)+len(text)+len(after))
	return append(append(append(out, before...), text...), after...)
}

func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
