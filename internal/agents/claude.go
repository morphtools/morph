package agents

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ErrUnclosed reports a Markdown block that would hide an appended import.
var ErrUnclosed = errors.New("unclosed code fence, HTML comment or raw HTML block")

// ApplyClaude adds an import to CLAUDE.md unless it already imports AGENTS.md
// or has its own Morph section. It never replaces a private section.
func ApplyClaude(src []byte) ([]byte, error) {
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 {
		return src, ErrEncoding
	}
	_, _, found, err := find(src)
	if err != nil || found {
		return src, err
	}
	imported, err := claudeImport(string(bytes.TrimPrefix(src, bom)))
	if err != nil || imported {
		return src, err
	}
	return append(bytes.Clone(src), separator(src)+Import+newline(src)...), nil
}

var (
	blockPrefix     = regexp.MustCompile(`^(?: {0,3}(?:>[ \t]?|(?:[-*+]|\d+[.)])[ \t]))+`)
	htmlBlock       = regexp.MustCompile(`^ {0,3}<[a-zA-Z/]`)
	rawTag          = regexp.MustCompile(`(?i)^<(pre|script|style|textarea)(?:[ \t\r>]|$)`)
	declaration     = regexp.MustCompile(`^<![a-zA-Z]`)
	codeFence       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	inlineDelimiter = regexp.MustCompile("<!--|-->|`+")
)

// Unlike ordinary HTML blocks, these blocks continue across blank lines.
// Comments are handled inline because Claude also reads text after "-->".
func rawHTMLEnd(line string) string {
	if strings.HasPrefix(line, "    ") {
		return ""
	}
	line = strings.TrimLeft(line, " ")
	if tag := rawTag.FindStringSubmatch(line); tag != nil {
		return "</" + strings.ToLower(tag[1]) + ">"
	}
	switch {
	case strings.HasPrefix(line, "<![CDATA["):
		return "]]>"
	case strings.HasPrefix(line, "<?"):
		return "?>"
	case declaration.MatchString(line):
		return ">"
	}
	return ""
}

// claudeImport checks whole words outside Markdown examples. Claude Code
// also resolves an import before a sentence-ending period or a comma.
func claudeImport(text string) (bool, error) {
	var fence, span, fencePrefix, rawEnd string
	var comment, html bool
	for line := range strings.SplitSeq(text, "\n") {
		// Check before stripping a quote prefix: ">" can end a declaration.
		if rawEnd != "" {
			if strings.Contains(strings.ToLower(line), rawEnd) {
				rawEnd = ""
			}
			continue
		}
		// Quotes and list items can contain fenced examples and HTML blocks.
		prefix := blockPrefix.FindString(line)
		line = line[len(prefix):]
		if fence != "" {
			// A list marker or a different quote depth inside an example cannot
			// close it. The closing line can indent to the list item's content.
			if strings.Trim(prefix, " \t>") != "" || strings.Count(prefix, ">") != strings.Count(fencePrefix, ">") {
				continue
			}
			end := strings.TrimSpace(line)
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			if indent+len(prefix) <= len(fencePrefix)+3 && strings.HasPrefix(end, fence) && strings.Trim(end, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if html {
			html = strings.TrimSpace(line) != ""
			continue
		}
		if !comment {
			if end := rawHTMLEnd(line); end != "" {
				span = ""
				if !strings.Contains(strings.ToLower(line), end) {
					rawEnd = end
				}
				continue
			}
			if htmlBlock.MatchString(line) {
				html, span = true, ""
				continue
			}
		}
		match := codeFence.FindStringSubmatch(line)
		if !comment && match != nil {
			// Backticks in the info string make this an inline span instead.
			if match[1][0] != '`' || !strings.Contains(line[len(match[0]):], "`") {
				fence, fencePrefix, span = match[1], prefix, ""
				continue
			}
		}
		if strings.TrimSpace(line) == "" {
			span = ""
		} else if !comment && span == "" && (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")) {
			continue
		}
		for word := range strings.FieldsSeq(line) {
			if !comment && span == "" {
				if strings.HasSuffix(word, ".") || strings.HasSuffix(word, ",") {
					word = word[:len(word)-1]
				}
				if word == Import || word == "@./AGENTS.md" {
					return true, nil
				}
			}
			for _, mark := range inlineDelimiter.FindAllString(word, -1) {
				switch {
				case comment:
					comment = mark != "-->"
				case span != "":
					if mark == span {
						span = ""
					}
				case mark == "<!--":
					comment = true
				case mark[0] == '`':
					span = mark
				}
			}
		}
	}
	if fence != "" || comment || rawEnd != "" {
		return false, ErrUnclosed
	}
	return false, nil
}
