// Package setup changes the files of an existing Next.js app so that it uses Morph. Each function
// takes the current file content and returns the new content. It changes only what Morph needs and
// keeps the formatting of the rest. When a file has a shape that it does not understand, it reports
// that instead of guessing.
package setup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var (
	globalIgnores  = regexp.MustCompile(`\bglobalIgnores\(\s*\[`)
	ignorePatterns = regexp.MustCompile(`"ignorePatterns"\s*:\s*\[`)
	// Strings, comments and commas of JSONC and JavaScript. Strings come first, so a // in a URL
	// is not a comment.
	tokens = regexp.MustCompile(`(?s)"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|` + "`(?:[^`\\\\]|\\\\.)*`" + `|//[^\r\n]*|/\*.*?\*/|,`)
	bom    = []byte("\xEF\xBB\xBF")
)

// Clean returns a copy of JSONC or JavaScript source with comments and trailing commas replaced
// by spaces. Byte offsets stay the same, so a match in the copy is a position in the original.
func Clean(src []byte) []byte {
	clean := bytes.Clone(src)
	var commas []int
	for _, span := range tokens.FindAllIndex(src, -1) {
		switch src[span[0]] {
		case '/':
			for i := span[0]; i < span[1]; i++ {
				clean[i] = ' '
			}
		case ',':
			commas = append(commas, span[0])
		}
	}
	for _, i := range commas {
		tail := bytes.TrimLeft(clean[i+1:], " \t\n\r")
		if len(tail) > 0 && (tail[0] == '}' || tail[0] == ']') {
			clean[i] = ' '
		}
	}
	return clean
}

// GoRoutes is what NextConfig finds about experimental.goRoutes in a Next.js config.
type GoRoutes int

const (
	// GoRoutesUnknown means that Morph cannot prove which object the file exports, or that code
	// after the setting can override it, as a spread can. NextConfig then does not change the file.
	GoRoutesUnknown GoRoutes = iota
	// GoRoutesOff means that the exported object sets goRoutes to false.
	GoRoutesOff
	// GoRoutesOn means that the exported object sets goRoutes: true, after the change if any.
	GoRoutesOn
)

// NextConfig enables experimental.goRoutes in the source of a Next.js config. It changes only the
// object that the file provably exports, see exportedObject, and only when nothing in that object
// can override the setting: no spread after experimental or goRoutes, and no computed key, getter
// or setter. A new setting goes first in its object, so the object must have no spread at all.
// Text in a string, a template, a regular expression or a comment never counts. With
// GoRoutesUnknown, why says what Morph cannot read or follow in the file, as in "line 3 calls
// eval, whose code can change the object".
func NextConfig(src []byte) (updated []byte, state GoRoutes, why string) {
	tokens, why := lex(src)
	if why != "" {
		return src, GoRoutesUnknown, why
	}
	open, why := exportedObject(tokens)
	if why != "" {
		return src, GoRoutesUnknown, why
	}
	props, _, spread, _ := objectLiteral(tokens, open)
	// With a repeated key, the last one counts, as in JavaScript. A spread after the key can
	// override it, and a new key at the start would not override the spread.
	experimental, set := props["experimental"]
	// line is the line of a property value, or of the object for a shorthand property or a method.
	line := func(v literal, object int) int {
		return tokens[max(v.start, object)].line
	}
	switch {
	case spread > experimental.start && set:
		return src, GoRoutesUnknown, fmt.Sprintf("the spread on line %d comes after experimental and can override it", tokens[spread].line)
	case spread > experimental.start:
		return src, GoRoutesUnknown, fmt.Sprintf("the spread on line %d can set experimental, and a setting before it does not override it", tokens[spread].line)
	case !set:
		return insert(src, objectStart(src, tokens, open), "experimental: { goRoutes: true }"), GoRoutesOn, ""
	case experimental.start == 0 || !tokens[experimental.start].is("{"):
		return src, GoRoutesUnknown, fmt.Sprintf("experimental on line %d is not an object literal", line(experimental, open))
	}
	inner, end, spread, ok := objectLiteral(tokens, experimental.start)
	if !ok || end != experimental.end {
		return src, GoRoutesUnknown, fmt.Sprintf("experimental on line %d is not a plain object literal", tokens[experimental.start].line)
	}
	goRoutes, set := inner["goRoutes"]
	switch {
	case spread > goRoutes.start && set:
		return src, GoRoutesUnknown, fmt.Sprintf("the spread on line %d comes after goRoutes and can override it", tokens[spread].line)
	case spread > goRoutes.start:
		return src, GoRoutesUnknown, fmt.Sprintf("the spread on line %d can set goRoutes, and a setting before it does not override it", tokens[spread].line)
	case !set:
		return insert(src, objectStart(src, tokens, experimental.start), "goRoutes: true"), GoRoutesOn, ""
	}
	value := tokens[goRoutes.start:goRoutes.end]
	if goRoutes.start == 0 {
		value = nil
	}
	// TypeScript allows goRoutes: true as const.
	if len(value) == 3 && value[1].kind == identToken && value[1].text == "as" && value[2].kind == identToken && value[2].text == "const" {
		value = value[:1]
	}
	switch {
	case len(value) == 1 && value[0].kind == identToken && value[0].text == "true":
		return src, GoRoutesOn, ""
	case len(value) == 1 && value[0].kind == identToken && value[0].text == "false":
		return src, GoRoutesOff, ""
	}
	return src, GoRoutesUnknown, fmt.Sprintf("goRoutes on line %d is not set to true or false", line(goRoutes, experimental.start))
}

// exportedObject returns the index of the brace of the object literal that the config exports,
// with export default or module.exports = at the start of a top-level statement that always runs,
// see exportedValue. The value is the object itself, a const set to it, or a plugin call that takes
// such a const, as in withMDX(nextConfig), see pluginCall. A const must have no use other than its
// declaration and the export, see constObject. why is not "" for any other shape, such as a
// function, a condition, a second export or a CommonJS file that can return before its export. It
// is also not "" for a file with code that can change the object out of sight, see plain, such as a
// template substitution: `${delete nextConfig.experimental}`.
func exportedObject(tokens []token) (int, string) {
	// The export comes first in why: an exported function, as in export default function () {},
	// is also a statement that plain does not allow.
	at, why := exportedValue(tokens)
	if why != "" {
		return 0, why
	}
	if function(tokens, at) {
		return 0, fmt.Sprintf("line %d exports a function, and Morph cannot tell which object it returns", tokens[at].line)
	}
	if why := unplain(tokens); why != "" {
		return 0, why
	}
	open := at
	switch t := tokens[at]; {
	case t.is("{"):
	case t.kind == identToken && statementEnd(tokens, at+1):
		open, why = constObject(tokens, t.text)
	default:
		var end int
		open, end, why = pluginCall(tokens, at)
		if why == "" && !statementEnd(tokens, end) {
			why = fmt.Sprintf("the export on line %d is part of a longer expression", t.line)
		}
	}
	if why != "" {
		return 0, why
	}
	// The object must be the whole value, as in = {...}; and not {...}.experimental or {...} || x.
	_, end, _, ok := objectLiteral(tokens, open)
	switch {
	case !ok:
		return 0, fmt.Sprintf("the object on line %d has a computed key, a getter, a setter or __proto__, which can set any key", tokens[open].line)
	case !statementEnd(tokens, end):
		return 0, fmt.Sprintf("the object on line %d is part of a longer expression", tokens[open].line)
	}
	return open, ""
}

// function reports whether the value at tokens[at] is a function: a function expression, an async
// function or an arrow function, as in (phase) => ({}) or phase => ({}).
func function(tokens []token, at int) bool {
	t := tokens[at]
	switch {
	case t.kind == identToken && (t.text == "function" || t.text == "async"):
		return true
	case t.is("("):
		return parameters(tokens, at)
	}
	return t.kind == identToken && at+1 < len(tokens) && tokens[at+1].is("=>")
}

// pluginCall reads the plugin call that starts at tokens[at]. It returns the brace of the config
// object and the index after the call. A plugin call is a name, such as withMDX or
// plugins.withMDX, called once or more, as in withMDX(nextConfig), createNextIntlPlugin()(nextConfig)
// or withBundleAnalyzer({ enabled: true })(nextConfig). Its last call has exactly one argument: a
// const set to the config object, see constObject, or another plugin call, as in
// withA(withB(nextConfig)). The plugins of Next.js keep the settings of that object. why is not ""
// for any other shape, because Morph cannot tell which object Next.js receives: an object written
// in the call, as in withPlugin({ ... }), more than one argument, as in
// withPlugin(nextConfig, options) or Object.assign({}, base, { ... }), or a keyword such as
// function or async.
func pluginCall(tokens []token, at int) (open, end int, why string) {
	other := fmt.Sprintf("the export on line %d is not an object literal, a const or a plugin call", tokens[at].line)
	if tokens[at].kind != identToken || openers[tokens[at].text] {
		return 0, 0, other
	}
	args := -1 // The parenthesis of the last call.
	for end = at + 1; end < len(tokens); {
		if tokens[end].is(".") && end+1 < len(tokens) && tokens[end+1].kind == identToken {
			args, end = -1, end+2
		} else if tokens[end].is("(") {
			args, end = end, closing(tokens, end)+1
		} else {
			break
		}
	}
	if args < 0 {
		return 0, 0, other
	}
	// last is the index after the argument, before its closing parenthesis and an optional
	// trailing comma, as in withPlugin(\n  nextConfig,\n).
	last := end - 1
	if last > args+1 && tokens[last-1].is(",") {
		last--
	}
	call := tokens[args].line
	if slices.ContainsFunc(tokens[args+1:last], func(t token) bool { return t.depth == tokens[args].depth+1 && t.is(",") }) {
		return 0, 0, fmt.Sprintf("the plugin call on line %d has more than one argument, so Morph cannot tell which one is the config", call)
	}
	switch arg := tokens[args+1]; {
	case last == args+2 && arg.kind == identToken:
		open, why = constObject(tokens, arg.text)
		return open, end, why
	case arg.is("{"):
		return 0, 0, fmt.Sprintf("the plugin call on line %d has the config object written inside it", call)
	case last > args+2:
		var inner int
		if open, inner, why = pluginCall(tokens, args+1); why == "" && inner != last {
			why = fmt.Sprintf("the argument of the plugin call on line %d is not a const or another plugin call", call)
		}
		return open, end, why
	}
	return 0, 0, fmt.Sprintf("the plugin call on line %d does not take the config as its only argument", call)
}

// closing returns the index of the bracket that closes the bracket at tokens[i].
func closing(tokens []token, i int) int {
	for j := i + 1; ; j++ {
		if tokens[j].depth == tokens[i].depth+1 && tokens[j].kind == punctToken && strings.Contains(")]}", tokens[j].text) {
			return j
		}
	}
}

// Readable reports whether Morph can split the source of a config into tokens, see tokenize.
func Readable(src []byte) bool {
	_, ok := tokenize(src)
	return ok
}

// MorphTrailingSlash sets trailingSlash to true in morph.config.json. It returns false when the file
// sets it to another value or is not a JSON object.
func MorphTrailingSlash(src []byte) ([]byte, bool) {
	if rest, ok := bytes.CutPrefix(src, bom); ok {
		out, ok := MorphTrailingSlash(rest)
		return append(bytes.Clone(bom), out...), ok
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(src, &fields) != nil || fields == nil {
		return src, false
	}
	if value, ok := fields["trailingSlash"]; ok {
		return src, string(value) == "true"
	}
	return insert(src, bytes.IndexByte(src, '{')+1, `"trailingSlash": true`), true
}

// MorphAdapters sets "adapters" in morph.config.json to names. It replaces the value of an existing
// "adapters", or adds the option after the last option. It keeps the other options, their order and
// the layout of the file. It returns false when the file is not a JSON object.
func MorphAdapters(src []byte, names []string) ([]byte, bool) {
	if rest, ok := bytes.CutPrefix(src, bom); ok {
		out, ok := MorphAdapters(rest, names)
		return append(bytes.Clone(bom), out...), ok
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(src, &fields) != nil || fields == nil {
		return src, false
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = quote(name)
	}
	list := "[" + strings.Join(quoted, ", ") + "]"
	open := bytes.IndexByte(src, '{')
	if _, ok := fields["adapters"]; ok {
		start, end, err := valueSpan(src, open, "adapters")
		if err != nil {
			return src, false
		}
		return join(src[:start], list, src[end:]), true
	}
	if end := lastValue(src, open, slices.Collect(maps.Keys(fields))...); end > 0 {
		return insertAfter(src, open, end, `"adapters": `+list), true
	}
	return insert(src, open+1, `"adapters": `+list), true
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
	if rest, ok := bytes.CutPrefix(raw, bom); ok {
		out, manual, err := Scripts(rest)
		if err != nil {
			return nil, nil, err
		}
		return append(bytes.Clone(bom), out...), manual, nil
	}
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
		var entries []string
		for _, name := range []string{"dev", "build"} {
			if value, ok := set[name]; ok {
				entries = append(entries, quote(name)+": "+quote(value))
			}
		}
		open := bytes.IndexByte(raw, '{')
		prop := `"scripts": {` + strings.Join(entries, ", ") + "}"
		if multiline(raw[open+1:]) {
			unit := indentUnit(raw)
			prop = `"scripts": {` + "\n" + unit + strings.Join(entries, ",\n"+unit) + "\n}"
		}
		// The new object goes after the package metadata, as npm writes it, or first.
		if end := lastValue(raw, open, "name", "version", "private", "description"); end > 0 {
			return insertAfter(raw, open, end, prop), manual, nil
		}
		return insert(raw, open+1, prop), manual, nil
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

// ESLint adds the generated folder dir, such as src/morph, to the globalIgnores call of a flat
// config.
func ESLint(src []byte, dir string) ([]byte, bool) {
	clean := Clean(src)
	for _, span := range tokens.FindAllIndex(clean, -1) {
		if token := clean[span[0]:span[1]]; len(token) > 1 && strings.ContainsRune("\"'`", rune(token[0])) && ignored(string(token[1:len(token)-1]), dir) {
			return src, true
		}
	}
	if at := globalIgnores.FindAllIndex(clean, -1); len(at) == 1 {
		return insert(src, at[0][1], quote(dir+"/**")), true
	}
	return src, false
}

// IgnorePatterns adds the generated folder dir to the ignorePatterns of an Oxlint or Oxfmt config.
func IgnorePatterns(src []byte, dir string) ([]byte, bool) {
	if rest, ok := bytes.CutPrefix(src, bom); ok {
		out, ok := IgnorePatterns(rest, dir)
		return append(bytes.Clone(bom), out...), ok
	}
	clean := Clean(src)
	var config struct{ IgnorePatterns *[]string }
	if json.Unmarshal(clean, &config) != nil || !bytes.HasPrefix(bytes.TrimSpace(clean), []byte("{")) {
		return src, false
	}
	if config.IgnorePatterns == nil {
		if bytes.Contains(clean, []byte(`"ignorePatterns"`)) {
			return src, false
		}
		return insert(src, bytes.IndexByte(clean, '{')+1, `"ignorePatterns": [`+quote(dir+"/**")+`]`), true
	}
	if slices.ContainsFunc(*config.IgnorePatterns, func(entry string) bool { return ignored(entry, dir) }) {
		return src, true
	}
	if at := ignorePatterns.FindAllIndex(clean, -1); len(at) == 1 {
		return insert(src, at[0][1], quote(dir+"/**")), true
	}
	return src, false
}

// IgnoreFile adds the generated folder dir to a file such as .prettierignore. The entry starts
// with a slash: in gitignore syntax a bare morph would also ignore app/morph or components/morph.
func IgnoreFile(src []byte, dir string) []byte {
	for _, line := range strings.Split(string(src), "\n") {
		if ignored(strings.TrimSpace(line), dir) {
			return src
		}
	}
	nl := Newline(src)
	if len(src) > 0 && !bytes.HasSuffix(src, []byte("\n")) {
		src = append(bytes.Clone(src), nl...)
	}
	return append(bytes.Clone(src), "/"+dir+nl...)
}

// ignored reports whether an ignore entry is exactly the generated folder dir.
func ignored(entry, dir string) bool {
	entry = strings.TrimPrefix(strings.Trim(entry, "/"), "./")
	return entry == dir || entry == dir+"/**"
}

// insert puts item first in the object or array whose opening bracket ends at offset at. It
// follows the layout of the next item: on its own line with the same indent, or inline.
// objectStart is where a new first item goes in the object whose opening brace is tokens[open]: after
// the brace, or after the comments that follow it on their own lines, such as the
// /* config options here */ of create-next-app, so the comment stays at the top of the object.
func objectStart(src []byte, tokens []token, open int) int {
	at := tokens[open].pos + 1
	if open+1 < len(tokens) && tokens[open+1].nl {
		if end := bytes.LastIndexByte(src[:tokens[open+1].pos], '\n'); end > at {
			at = end
			if src[at-1] == '\r' {
				at--
			}
		}
	}
	return at
}

func insert(src []byte, at int, item string) []byte {
	rest := src[at:]
	trimmed := bytes.TrimLeft(rest, " \t")
	empty := len(trimmed) > 0 && (trimmed[0] == '}' || trimmed[0] == ']')
	var text string
	if multiline(rest) {
		nl := Newline(src)
		indent, closing := nextIndent(trimmed)
		if closing {
			indent += indentUnit(src)
		}
		item = strings.ReplaceAll(item, "\n", nl+indent)
		text = nl + indent + item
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

// insertAfter puts item after the value that ends at offset end, in the object whose opening
// bracket is at offset open. It follows the layout of the first item of the object.
func insertAfter(src []byte, open, end int, item string) []byte {
	if !multiline(src[open+1:]) {
		return join(src[:end], ", "+item, src[end:])
	}
	nl := Newline(src)
	indent, _ := nextIndent(src[open+1:])
	return join(src[:end], ","+nl+indent+strings.ReplaceAll(item, "\n", nl+indent), src[end:])
}

// multiline reports whether the text after an opening bracket continues on the next line.
func multiline(rest []byte) bool {
	trimmed := bytes.TrimLeft(rest, " \t")
	return len(trimmed) > 0 && (trimmed[0] == '\n' || trimmed[0] == '\r')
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

// indentUnit is the indent unit of the file, or two spaces.
func indentUnit(src []byte) string {
	if unit := Indent(src); unit != "" {
		return unit
	}
	return "  "
}

// Indent is the indent of the first indented line, or "" when no line is indented.
func Indent(src []byte) string {
	for _, line := range strings.Split(string(src), "\n") {
		content := strings.TrimLeft(line, " \t")
		if strings.TrimSpace(content) != "" && len(content) < len(line) {
			return line[:len(line)-len(content)]
		}
	}
	return ""
}

// Newline is the line ending of the file: "\r\n" when it uses CRLF, or "\n".
func Newline(src []byte) string {
	if bytes.Contains(src, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// lastValue returns the end offset of the value of the last of keys in the JSON object that starts
// at offset open of raw, or 0 when none of them is there.
func lastValue(raw []byte, open int, keys ...string) int {
	dec := json.NewDecoder(bytes.NewReader(raw[open:]))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return 0
	}
	end := 0
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return 0
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return 0
		}
		if key, ok := name.(string); ok && slices.Contains(keys, key) {
			end = open + int(dec.InputOffset())
		}
	}
	return end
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
