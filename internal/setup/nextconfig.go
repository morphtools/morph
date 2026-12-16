package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
)

// NextConfigNames are the names of the config file that Next.js 16 reads, in the order in which it
// looks for them in a folder. It reads the first one that it finds, in the app folder or else in the
// nearest parent folder that has one. It reads next.config.mts only when Node.js supports
// TypeScript (process.features.typescript), and it stops with an error on next.config.cjs or
// next.config.cts when it finds none of these.
var NextConfigNames = []string{"next.config.js", "next.config.mjs", "next.config.ts", "next.config.mts"}

// NextConfigFile is the config file that Next.js reads for an app.
type NextConfigFile struct {
	// Name is the path of the file relative to the app folder, such as next.config.ts or
	// ../next.config.js, or "" when Next.js finds none and uses its defaults.
	Name string
	// Source is the content of the file.
	Source []byte
	// Err is the error that reading the file gave. Then Morph cannot know the settings of the app.
	Err error
	// Ignored are the other config files in the folder of Name, which Next.js does not read.
	Ignored []string
	// Fallback is the file that Next.js reads instead of Name, a next.config.mts, when Node.js does
	// not support TypeScript, or nil when Next.js then finds no config file and stops.
	Fallback *NextConfigFile
}

// FindNextConfig returns the config file that Next.js reads for the app in root, as Next.js finds
// it: the first of NextConfigNames that is a file, in root or else in the nearest parent folder.
func FindNextConfig(root string) NextConfigFile {
	found := findConfig(root, NextConfigNames)
	if filepath.Base(found.Name) == "next.config.mts" {
		if fallback := findConfig(root, NextConfigNames[:3]); fallback.Name != "" {
			found.Fallback = &fallback
		}
	}
	return found
}

func findConfig(root string, names []string) NextConfigFile {
	for dir := filepath.Clean(root); ; {
		var found NextConfigFile
		for _, name := range names {
			path := filepath.Join(dir, name)
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				continue
			}
			if found.Name != "" {
				found.Ignored = append(found.Ignored, name)
				continue
			}
			found.Name = name
			if rel, err := filepath.Rel(root, path); err == nil {
				found.Name = filepath.ToSlash(rel)
			}
			found.Source, found.Err = os.ReadFile(path)
		}
		parent := filepath.Dir(dir)
		if found.Name != "" || parent == dir {
			return found
		}
		dir = parent
	}
}

// DefaultPageExtensions are the extensions of the page and route files that Next.js serves when
// its config does not set pageExtensions.
var DefaultPageExtensions = []string{"tsx", "ts", "jsx", "js"}

// NextSettings are the settings of a Next.js config that Morph uses, with the defaults of Next.js
// for the settings that the config leaves out. A setting that Morph cannot prove is unknown, and
// Morph then neither rejects calls nor copies a value because of it.
type NextSettings struct {
	// PageExtensions are the extensions of the page and route files that Next.js serves, such as
	// "tsx" for page.tsx, or nil when unknown.
	PageExtensions []string
	BasePath       string
	BasePathKnown  bool
	TrailingSlash  bool
	// TrailingSlashKnown is false when Morph cannot prove trailingSlash.
	TrailingSlashKnown bool
}

// ReadableSettings explains, for a warning, which settings of a Next.js config Morph can read.
const ReadableSettings = "Morph reads a setting only as a literal in a plain object literal that the file exports, directly or through a const that the file uses nowhere else, with no spread, plugin call, condition, template substitution or other change of the object. The only other top-level statements can be imports and const, type and interface declarations. Code outside strings, template literals, regular expressions and comments must be ASCII, with no backslash, and U+2028 and U+2029 can appear only in strings and template literals. A slash right after }, !, of, await or yield makes the file unreadable, because it can be a division or start a regular expression."

// ReadNextSettings returns the settings of the source of a Next.js config. Morph knows a setting
// only when it knows the whole exported config object, see readConfig, and the object leaves the
// setting out or sets it to a literal: pageExtensions to an array of strings, basePath to a string
// and trailingSlash to true or false. Next.js 16 still reads exportTrailingSlash, the old name of
// trailingSlash, when the object does not set trailingSlash.
func ReadNextSettings(src []byte) NextSettings {
	props, ok := readConfig(src)
	if !ok {
		return NextSettings{}
	}
	s := NextSettings{PageExtensions: DefaultPageExtensions, BasePathKnown: true, TrailingSlashKnown: true}
	if v, set := props["pageExtensions"]; set {
		s.PageExtensions = v.list
		if v.kind != '[' {
			s.PageExtensions = nil
		}
	}
	if v, set := props["basePath"]; set {
		s.BasePath, s.BasePathKnown = v.text, v.kind == stringToken
	}
	v, set := props["trailingSlash"]
	if !set {
		v, set = props["exportTrailingSlash"]
	}
	if set {
		s.TrailingSlash, s.TrailingSlashKnown = v.text == "true", v.kind == identToken
	}
	return s
}

// Settings returns the settings of the app. They are unknown when Morph cannot read the file, and
// a setting is unknown when Fallback gives it another value: Morph cannot tell which file Next.js
// reads.
func (f NextConfigFile) Settings() NextSettings {
	switch {
	case f.Err != nil:
		return NextSettings{}
	case f.Name == "":
		return NextSettings{PageExtensions: DefaultPageExtensions, BasePathKnown: true, TrailingSlashKnown: true}
	}
	s := ReadNextSettings(f.Source)
	if f.Fallback == nil {
		return s
	}
	other := f.Fallback.Settings()
	if other.PageExtensions == nil || !slices.Equal(s.PageExtensions, other.PageExtensions) {
		s.PageExtensions = nil
	}
	if !other.BasePathKnown || other.BasePath != s.BasePath {
		s.BasePath, s.BasePathKnown = "", false
	}
	if !other.TrailingSlashKnown || other.TrailingSlash != s.TrailingSlash {
		s.TrailingSlash, s.TrailingSlashKnown = false, false
	}
	return s
}

// Undecided returns the settings that Morph reads in Name but cannot prove for the app, because
// Next.js can read Fallback instead: differ are those that Fallback sets to another value, and
// unread are those that Morph cannot read in Fallback.
func (f NextConfigFile) Undecided() (differ, unread []string) {
	if f.Fallback == nil {
		return nil, nil
	}
	own, other := ReadNextSettings(f.Source), f.Fallback.Settings()
	for _, s := range []struct {
		name                       string
		ownKnown, otherKnown, same bool
	}{
		{"pageExtensions", own.PageExtensions != nil, other.PageExtensions != nil, slices.Equal(own.PageExtensions, other.PageExtensions)},
		{"basePath", own.BasePathKnown, other.BasePathKnown, own.BasePath == other.BasePath},
		{"trailingSlash", own.TrailingSlashKnown, other.TrailingSlashKnown, own.TrailingSlash == other.TrailingSlash},
	} {
		switch {
		case !s.ownKnown:
		case !s.otherKnown:
			unread = append(unread, s.name)
		case !s.same:
			differ = append(differ, s.name)
		}
	}
	return differ, unread
}

// Mentions reports whether the code of the config, or of its Fallback, has the name of a setting,
// such as basePath in a spread or in a plugin option. For trailingSlash, exportTrailingSlash counts
// too, see ReadNextSettings. Only code counts: an identifier, or a string that is a property key or
// an index, as in "basePath": "/docs", { ["basePath"]: x } or config["basePath"]. Text in other
// strings, in template literals, in regular expressions and in comments does not count.
func (f NextConfigFile) Mentions(setting string) bool {
	names := []string{setting}
	if setting == "trailingSlash" {
		names = append(names, "exportTrailingSlash")
	}
	return mentions(f.Source, names) || f.Fallback != nil && f.Fallback.Mentions(setting)
}

// mentions reports whether the code of src names one of names, see Mentions. It is false for
// source that it cannot split into tokens, see codeTokens.
func mentions(src []byte, names []string) bool {
	tokens, ok := codeTokens(src)
	if !ok {
		return false
	}
	for i, t := range tokens {
		name := t.text
		if t.kind == stringToken {
			name, ok = stringValue(t)
			if !ok || !keyOrIndex(tokens, i) {
				continue
			}
		} else if t.kind != identToken {
			continue
		}
		if slices.Contains(names, name) {
			return true
		}
	}
	return false
}

// codeTokens splits src into tokens, see tokenize. It reads a character outside ASCII as a letter,
// so it also reads a file that tokenize rejects only for such a character, as in const città = 1.
func codeTokens(src []byte) ([]token, bool) {
	ascii := bytes.Clone(src)
	for i := len(src) - len(bytes.TrimPrefix(src, bom)); i < len(ascii); i++ {
		if ascii[i] >= 0x80 {
			ascii[i] = '_'
		}
	}
	return tokenize(ascii)
}

// NamesProperty reports whether the code of the config names the property name: as the key of
// an object literal, as in { name: x }, { "name": x } or the shorthand { name }, or after a dot, as
// in config.name or config?.name. Only the braces of an object literal count, see objectBrace, not
// a block with a label, as in if (x) { name: for (;;) break name }, or the braces of an import or
// an export, as in import { name } from "./flags.mjs". A bare identifier, as in const x = a / name,
// and a string in square brackets, as in config["name"] or ["name"].map(f), do not count, and
// neither does any name in a file with a slash that Morph reads as a division: Morph does not tell
// a division from a regular expression for sure, and the text of a regular expression read as
// code, as in /a.name/, could count. A file that Morph cannot split into tokens names nothing.
//
// init uses it for goRoutes: a file that names it can enable it in code that Morph cannot follow,
// so init warns instead of asking for a step by hand. A name that NamesProperty misses only gives
// that step.
func (f NextConfigFile) NamesProperty(name string) bool {
	tokens, ok := codeTokens(f.Source)
	if !ok || slices.ContainsFunc(tokens, func(t token) bool { return t.is("/") || t.is("/=") }) {
		return false
	}
	at := func(i int) token {
		if i >= 0 && i < len(tokens) {
			return tokens[i]
		}
		return token{}
	}
	for i, t := range tokens {
		text := t.text
		if t.kind == stringToken {
			text, _ = stringValue(t)
		} else if t.kind != identToken {
			continue
		}
		if text != name {
			continue
		}
		if t.kind == identToken && member(tokens, i) {
			return true
		}
		// A key or a shorthand property, directly in the braces of an object literal.
		next := at(i + 1)
		shorthand := t.kind == identToken && (next.is(",") || next.is("}"))
		if (at(i-1).is("{") || at(i-1).is(",")) && (next.is(":") || shorthand) && objectBrace(tokens, enclosing(tokens, i)) {
			return true
		}
	}
	return false
}

// objectBrace reports whether the brace at tokens[open] starts an object literal for sure: it comes
// where only an expression can, after =, (, [, ?, ||, &&, ??, ..., after return on the same line or
// after export default, after the colon of a conditional expression, after a comma in the
// parentheses of a call, or after a comma or a colon in square brackets or in another object
// literal. A brace after =>, ), a semicolon or another brace, or after a colon or a comma at the
// top level or in a block, can be a block, as in () => { name: 1 } or label: { }, and the braces of
// an import or an export, the body of a type, a type in parameters, as in (c: { name: boolean }),
// and a destructured parameter are not an object. Such a brace does not count.
func objectBrace(tokens []token, open int) bool {
	if open < 1 || !tokens[open].is("{") {
		return false
	}
	switch prev := tokens[open-1]; {
	case prev.is("=") && typeAlias(tokens, open-1):
		return false // The body of a TypeScript type, as in type Flags<T> = { name: T }.
	case prev.is("(") && parameters(tokens, open-1):
		return false // A destructured parameter, as in ({ name }) => name.
	case prev.kind == punctToken && slices.Contains([]string{"=", "(", "[", "?", "||", "&&", "??", "...", "??=", "||=", "&&="}, prev.text):
		return !pattern(tokens, open)
	case prev.kind == identToken && prev.text == "return":
		return !tokens[open].nl && !member(tokens, open-1)
	case prev.kind == identToken && prev.text == "default":
		return open >= 2 && tokens[open-2].kind == identToken && tokens[open-2].text == "export"
	case prev.is(":") && conditional(tokens, open-1):
		return true
	case prev.is(","), prev.is(":"):
		outer := enclosing(tokens, open-1)
		switch {
		case outer < 0:
			return false
		case tokens[outer].is("("):
			// In parentheses, a colon that does not belong to a conditional starts a type, as in
			// (c: { name: boolean }) =>, and a comma in parameters comes before another parameter,
			// as in (a, { name }) =>.
			return prev.is(",") && !parameters(tokens, outer)
		}
		return !tokens[outer].is("{") || objectBrace(tokens, outer)
	}
	return false
}

// typeAlias reports whether the = at tokens[eq] belongs to a TypeScript type alias, as in
// type Flags = or type Flags<T> =.
func typeAlias(tokens []token, eq int) bool {
	j := eq - 1
	if j >= 0 && tokens[j].is(">") {
		for nested := 0; j >= 0; j-- {
			if tokens[j].is(">") {
				nested++
			} else if tokens[j].is("<") {
				if nested--; nested == 0 {
					break
				}
			}
		}
		j--
	}
	return j >= 1 && tokens[j].kind == identToken && tokens[j-1].kind == identToken && tokens[j-1].text == "type" && !member(tokens, j-1)
}

// parameters reports whether the parenthesis at tokens[open] holds the parameters of a function:
// an arrow function, as in (a) =>, or a function expression or declaration, as in function f(a).
func parameters(tokens []token, open int) bool {
	// A colon after the parenthesis starts a return type, as in (a): T =>, unless it is the colon of
	// a conditional, as in x ? f(a) : b.
	if end := closing(tokens, open); end+1 < len(tokens) && (tokens[end+1].is("=>") || tokens[end+1].is(":") && !conditional(tokens, end+1)) {
		return true
	}
	prev := open - 1
	if prev >= 0 && tokens[prev].kind == identToken && tokens[prev].text != "function" {
		prev--
	}
	return prev >= 0 && tokens[prev].kind == identToken && tokens[prev].text == "function" && !member(tokens, prev)
}

// pattern reports whether the brace at tokens[open] is a destructuring pattern, as in
// ({ name } = config), and not an object literal.
func pattern(tokens []token, open int) bool {
	end := closing(tokens, open)
	return end+1 < len(tokens) && tokens[end+1].is("=")
}

// conditional reports whether the colon at tokens[colon] is the colon of a conditional expression,
// as in a ? b : { name: 1 }: the statement has a ? before it, in the same brackets, that no other
// colon answers. In a ? 1 : 0 followed by label: { } on the next line, the ? belongs to the first
// colon, so the colon of the label does not count.
func conditional(tokens []token, colon int) bool {
	open := 0 // The colons after j that wait for their ?.
	for j := colon - 1; j >= 0 && tokens[j].depth >= tokens[colon].depth; j-- {
		switch {
		case tokens[j].depth > tokens[colon].depth:
		case tokens[j].is(";"):
			return false
		case tokens[j].is(":") && (j == 0 || !tokens[j-1].is("?")):
			open++
		case tokens[j].is("?") && !tokens[j+1].is(":"):
			// A ? directly before a colon marks an optional property of a type, as in { name?: T }.
			if open == 0 {
				return true
			}
			open--
		}
	}
	return false
}

// keyOrIndex reports whether the string at tokens[i] is a property key, as in { "basePath": x }, a
// computed key, as in { ["basePath"]: x }, or an index, as in config["basePath"]. An index comes
// after a value, where a slash is a division, see regexAllowed, but not after a closing brace,
// which can end a block, as in if (a) {} ["basePath"].map(f). Any other string, as in
// ["basePath"] or a ? "basePath" : "", is text.
func keyOrIndex(tokens []token, i int) bool {
	at := func(j int) token {
		if j >= 0 && j < len(tokens) {
			return tokens[j]
		}
		return token{}
	}
	switch {
	case at(i + 1).is(":"):
		return at(i-1).is("{") || at(i-1).is(",")
	case at(i-1).is("[") && at(i+1).is("]"):
		return i >= 1 && !at(i-2).is("}") && !regexAllowed(tokens[:i-1]) || at(i+2).is(":") && (at(i-2).is("{") || at(i-2).is(","))
	}
	return false
}
