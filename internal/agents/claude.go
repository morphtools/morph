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

const (
	quoteMarker = ` {0,3}>[ \t]?`
	listMarker  = ` {0,3}(?:[-*+]|\d+[.)])[ \t]`
)

var (
	blockPrefix     = regexp.MustCompile("^(?:" + quoteMarker + "|" + listMarker + ")+")
	quotePrefix     = regexp.MustCompile("^" + quoteMarker)
	listPrefix      = regexp.MustCompile("^" + listMarker)
	htmlBlock       = regexp.MustCompile(`^ {0,3}<[a-zA-Z/]`)
	rawTag          = regexp.MustCompile(`(?i)^<(pre|script|style|textarea)(?:[ \t\r>]|$)`)
	declaration     = regexp.MustCompile(`^<![a-zA-Z]`)
	codeFence       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	headingOrBreak  = regexp.MustCompile(`^ {0,3}(?:#{1,6}(?:[ \t]|$)|(?:=+|-+|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})\s*$)`)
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

// rawContent strips only the containers that opened the raw block. A new list
// item ends the previous one. Its indented content can span blank lines.
func rawContent(line, prefix string) (string, bool) {
	for prefix != "" {
		if quote := quotePrefix.FindString(prefix); quote != "" {
			next := quotePrefix.FindString(line)
			if next == "" {
				return "", false
			}
			line, prefix = line[len(next):], prefix[len(quote):]
			continue
		}
		width := len(listPrefix.FindString(prefix))
		if strings.TrimSpace(line) == "" {
			return "", true
		}
		if len(line)-len(strings.TrimLeft(line, " \t")) < width {
			return "", false
		}
		line, prefix = line[width:], prefix[width:]
	}
	return line, true
}

// claudeImport checks whole words outside Markdown examples.
func claudeImport(text string) (bool, error) {
	var fence, span, fencePrefix, rawEnd, rawPrefix string
	var comment, html, paragraph bool
	for line := range strings.SplitSeq(text, "\n") {
		continuation := paragraph
		paragraph = false
		if rawEnd != "" {
			if content, inside := rawContent(line, rawPrefix); inside {
				if strings.Contains(strings.ToLower(content), rawEnd) {
					rawEnd = ""
				}
				continue
			}
			rawEnd = ""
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
					rawEnd, rawPrefix = end, prefix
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
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			span = ""
			continue
		}
		if !comment && span == "" && (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")) {
			// Four spaces cannot start a code block in the middle of prose.
			if !continuation || prefix != "" || !strings.HasPrefix(line, "    @") {
				continue
			}
		}
		paragraph = prefix == "" && !comment && !strings.HasPrefix(trimmed, "<!--") && !headingOrBreak.MatchString(line)
		for word := range strings.FieldsSeq(line) {
			if !comment && span == "" {
				switch word[len(word)-1] {
				case '.', ',', ';', '!':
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
	// A top-level import appended after a blank line ends any list or quote.
	if fence != "" || comment || rawEnd != "" && rawPrefix == "" {
		return false, ErrUnclosed
	}
	return false, nil
}
