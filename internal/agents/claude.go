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
	imported, err := claudeImport(string(bytes.TrimPrefix(src, bom)), "AGENTS.md")
	if err != nil || imported {
		return src, err
	}
	return append(bytes.Clone(src), separator(src)+Import+newline(src)...), nil
}

// Imports reports whether the CLAUDE.md text src imports the file at path, relative to the folder
// of src, as @path or @./path, outside Markdown examples. It also reports ErrEncoding and
// ErrUnclosed, as ApplyClaude does.
func Imports(src []byte, path string) (bool, error) {
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 {
		return false, ErrEncoding
	}
	return claudeImport(string(bytes.TrimPrefix(src, bom)), path)
}

const (
	quoteMarker  = ` {0,3}>[ \t]?`
	listMarker   = ` {0,3}(?:[-*+]|\d+[.)])[ \t]`
	thematicRule = `^ {0,3}(?:(?:-[ \t]*){3,}|(?:_[ \t]*){3,}|(?:\*[ \t]*){3,})$`
)

var (
	blockPrefix     = regexp.MustCompile("^(?:" + quoteMarker + "|" + listMarker + ")+")
	quotePrefix     = regexp.MustCompile("^" + quoteMarker)
	quotesPrefix    = regexp.MustCompile("^(?:" + quoteMarker + ")*")
	listPrefix      = regexp.MustCompile("^" + listMarker)
	htmlBlock       = regexp.MustCompile(`^ {0,3}<[a-zA-Z/]`)
	rawTag          = regexp.MustCompile(`(?i)^<(pre|script|style|textarea)(?:[ \t\r>]|$)`)
	declaration     = regexp.MustCompile(`^<![a-zA-Z]`)
	codeFence       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	headingOrBreak  = regexp.MustCompile(`^ {0,3}(?:#{1,6}(?:[ \t]|$)|(?:=+|-+|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})\s*$)`)
	inlineDelimiter = regexp.MustCompile("<!--|-->|`+")
	// Claude Code ends a list item at a line with less indent that starts one of these blocks.
	// Another such line continues the item, see rawContent.
	newBlock = regexp.MustCompile("^ {0,3}(?:#|```|~~~|(?:[-*+]|\\d{1,9}[.)])(?:[ \t]|$)|<(?:[a-zA-Z].*>|!--))|" + thematicRule)
	// After such a line in a list item, Claude Code ends the item at a line with less indent.
	lazyEnd = regexp.MustCompile("^(?: {0,3}(?:#|```|~~~)|    )|" + thematicRule)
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

// rawContent strips only the containers that opened a raw block or a fence, and
// reports whether line still belongs to them. prefix holds quote markers, list
// markers and the indent of a list item that a later line continues. A new list
// item ends the previous one. Its indented content can span blank lines.
//
// When lazy is true, a line with less indent that does not start a new block
// stays in the list item. Claude Code reads it as a lazy continuation of the
// item, also inside an open fence or HTML block, where CommonMark ends the item.
// Then the whole line is the content.
func rawContent(line, prefix string, lazy bool) (string, bool) {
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
		if width == 0 {
			width = len(prefix) - len(strings.TrimLeft(prefix, " "))
		}
		if strings.TrimSpace(line) == "" {
			return "", true
		}
		if width == 0 {
			return "", false
		}
		if len(line)-len(strings.TrimLeft(line, " \t")) < width {
			return line, lazy && !newBlock.MatchString(line)
		}
		line, prefix = line[width:], prefix[width:]
	}
	return line, true
}

// containerPrefix returns the start of line that belongs to its containers: the
// quote and list markers on the line, or the indent of the list item that the
// line continues, as in "  <pre>" after "- item" or ">   ~~~" after "> - item".
// items holds the content columns of the open list items after the quote
// markers, innermost last, and quotes the number of those quote markers. A line
// with another number of quote markers ends the items, and a line with less
// indent ends the items that it does not continue. Morph does not follow the
// items of a quote inside a list item, as in "- > - item".
func containerPrefix(line string, items *[]int, quotes *int) string {
	quote := quotesPrefix.FindString(line)
	if n := strings.Count(quote, ">"); n != *quotes {
		*items, *quotes = nil, n
	}
	rest := line[len(quote):]
	prefix := blockPrefix.FindString(rest)
	if strings.Contains(prefix, ">") {
		*items = nil
		return quote + prefix
	}
	if prefix != "" {
		lead := len(prefix) - len(strings.TrimLeft(prefix, " "))
		for len(*items) > 0 && (*items)[len(*items)-1] > lead {
			*items = (*items)[:len(*items)-1]
		}
		// The content starts after the spaces that follow the marker, unless
		// four or more of them start indented code.
		width := len(prefix)
		after := rest[len(prefix):]
		if extra := len(after) - len(strings.TrimLeft(after, " ")); extra < 4 && strings.TrimSpace(after) != "" {
			width += extra
		}
		*items = append(*items, width)
		return quote + prefix
	}
	if strings.TrimSpace(rest) == "" {
		return quote
	}
	indent := len(rest) - len(strings.TrimLeft(rest, " "))
	for len(*items) > 0 && indent < (*items)[len(*items)-1] {
		*items = (*items)[:len(*items)-1]
	}
	if len(*items) == 0 {
		return quote
	}
	return quote + rest[:(*items)[len(*items)-1]]
}

// expandTabs replaces each tab with the spaces up to the next multiple of four
// columns, as Markdown counts the indent of a tab.
func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var b strings.Builder
	column := 0
	for _, r := range line {
		if r == '\t' {
			n := 4 - column%4
			b.WriteString(strings.Repeat(" ", n))
			column += n
			continue
		}
		b.WriteRune(r)
		column++
	}
	return b.String()
}

// claudeImport checks whole words outside Markdown examples for an import of path.
func claudeImport(text, path string) (bool, error) {
	var fence, span, fencePrefix, rawEnd, rawPrefix, htmlPrefix string
	var comment, html, paragraph bool
	var items []int
	var quotes int
	// loose reports a blank line since the start of the outermost list item, and last holds the
	// previous line in an open fence or HTML block, without its containers. Both decide whether a
	// line with less indent continues the list item, see rawContent.
	var loose bool
	var last string
	for line := range strings.SplitSeq(text, "\n") {
		line = expandTabs(line)
		continuation := paragraph
		paragraph = false
		rest := line[len(quotesPrefix.FindString(line)):]
		if strings.TrimSpace(rest) == "" {
			loose = true
		}
		lazy := !loose && !lazyEnd.MatchString(last)
		if rawEnd != "" {
			if content, inside := rawContent(line, rawPrefix, lazy); inside {
				last = content
				if strings.Contains(strings.ToLower(content), rawEnd) {
					rawEnd = ""
				}
				continue
			}
			rawEnd = ""
		}
		if fence != "" {
			// The example ends with its closing fence, or with the quote or
			// list item that contains it.
			if content, inside := rawContent(line, fencePrefix, lazy); inside {
				last = content
				end := strings.TrimSpace(content)
				indent := len(content) - len(strings.TrimLeft(content, " \t"))
				if indent <= 3 && strings.HasPrefix(end, fence) && strings.Trim(end, fence[:1]) == "" {
					fence = ""
				}
				continue
			}
			fence = ""
		}
		if html {
			// Other HTML blocks end at a blank line, or with the quote or list
			// item that contains them. Until then, a line such as "> quote" or
			// "- item" is part of the block.
			if content, inside := rawContent(line, htmlPrefix, lazy); inside && strings.TrimSpace(content) != "" {
				last = content
				continue
			}
			html = false
		}
		// Quotes and list items can contain fenced examples and HTML blocks.
		prefix := containerPrefix(line, &items, &quotes)
		if len(items) == 1 && listPrefix.MatchString(rest) {
			loose = false
		}
		line = line[len(prefix):]
		last = line
		if !comment {
			if end := rawHTMLEnd(line); end != "" {
				span = ""
				if !strings.Contains(strings.ToLower(line), end) {
					rawEnd, rawPrefix = end, prefix
				}
				continue
			}
			if htmlBlock.MatchString(line) {
				html, htmlPrefix, span = true, prefix, ""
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
		if !comment && span == "" && strings.HasPrefix(line, "    ") {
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
				if word == "@"+path || word == "@./"+path {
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
	if fence != "" && fencePrefix == "" || comment || rawEnd != "" && rawPrefix == "" {
		return false, ErrUnclosed
	}
	return false, nil
}
