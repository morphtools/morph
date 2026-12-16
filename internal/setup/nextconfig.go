package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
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
const ReadableSettings = "Morph reads a setting only as a literal in a plain object literal that the file exports, directly or through a const that the file uses nowhere else, with no spread, plugin call, condition, template substitution or other change of the object. Code outside strings, template literals, regular expressions and comments must be ASCII, with no backslash, and U+2028 and U+2029 can appear only in strings and template literals."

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

// Undecided reports whether Morph cannot prove a setting only because Next.js can read Name or
// Fallback, which set it differently.
func (f NextConfigFile) Undecided() bool {
	if f.Fallback == nil {
		return false
	}
	own, both := ReadNextSettings(f.Source), f.Settings()
	return own.PageExtensions != nil && both.PageExtensions == nil || own.BasePathKnown && !both.BasePathKnown || own.TrailingSlashKnown && !both.TrailingSlashKnown
}

// Mentions reports whether the code of the config, or of its Fallback, has the name of a setting,
// such as basePath in a spread or in a plugin option. For trailingSlash, exportTrailingSlash counts
// too, see ReadNextSettings. Comments and strings do not count, except a string that is a property
// key or an index, as in "basePath": "/docs" or config["basePath"].
func (f NextConfigFile) Mentions(setting string) bool {
	name := regexp.QuoteMeta(setting)
	if setting == "trailingSlash" {
		name = `(?:exportTrailingSlash|trailingSlash)`
	}
	if regexp.MustCompile(`\b` + name + `\b`).Match(code(f.Source)) {
		return true
	}
	return f.Fallback != nil && f.Fallback.Mentions(setting)
}

// code returns a copy of JavaScript source without comments and without the strings that are not
// a property key or an index. It works on any source, also one that tokenize rejects.
func code(src []byte) []byte {
	clean := Clean(src)
	for _, span := range tokens.FindAllIndex(clean, -1) {
		if c := clean[span[0]]; c != '"' && c != '\'' {
			continue
		}
		before := bytes.TrimRight(clean[:span[0]], " \t\r\n")
		after := bytes.TrimLeft(clean[span[1]:], " \t\r\n")
		if bytes.HasPrefix(after, []byte(":")) || bytes.HasSuffix(before, []byte("[")) {
			continue
		}
		for i := span[0]; i < span[1]; i++ {
			clean[i] = ' '
		}
	}
	return clean
}
