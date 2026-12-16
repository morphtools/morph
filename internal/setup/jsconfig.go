package setup

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// This file reads the object that a Next.js config file exports, without running the file. It
// splits the JavaScript or TypeScript source into tokens and reads only a small, plain subset of
// the language: a file with anything else has unknown settings, and Morph never guesses them.

// token is a token of JavaScript or TypeScript source.
type token struct {
	text  string
	kind  byte // One of the token kinds below.
	pos   int  // The offset of the token in the source.
	line  int  // The line of the token, from 1.
	nl    bool // A line break comes before the token.
	depth int  // The number of brackets that are open before the token.
}

const (
	identToken    = 'i' // An identifier or a keyword.
	stringToken   = 's' // A string literal with its quotes.
	templateToken = 't' // A template literal with its backticks.
	numberToken   = 'n'
	regexToken    = 'r'
	punctToken    = 'p'
)

// punctuators are the punctuators of more than one character, longest first.
var punctuators = []string{">>>=", "...", "===", "!==", "**=", "<<=", ">>=", ">>>", "&&=", "||=", "??=", "=>", "==", "!=", "<=", ">=", "&&", "||", "??", "?.", "++", "--", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "**", "<<", ">>"}

// beforeExpression are the keywords after which a slash starts a regular expression.
var beforeExpression = map[string]bool{"return": true, "typeof": true, "instanceof": true, "in": true, "of": true, "new": true, "delete": true, "void": true, "throw": true, "case": true, "do": true, "else": true, "yield": true, "await": true}

// contextual are the keywords of beforeExpression that can also be the names of variables.
var contextual = map[string]bool{"of": true, "yield": true, "await": true}

// tokenize splits source into tokens, without comments. ok is false for source that it cannot
// split, such as an unterminated string, or that has unbalanced brackets. ok is also false for
// source that the tokens can get wrong, which a plain config does not need:
//   - a character that is not ASCII outside string, template and regular expression literals and
//     comments, such as U+00A0, which JavaScript reads as a space, or a letter of an identifier;
//   - U+2028 or U+2029, which JavaScript reads as line breaks, also in a comment, where they end a
//     // comment, or in a regular expression literal;
//   - a backslash outside string, template and regular expression literals, as in the escaped
//     identifier c\u006fnfig;
//   - <!-- or -->, which start a comment in a CommonJS file;
//   - a slash after a closing brace, or after of, await or yield that is not a property name,
//     which can be a division or start a regular expression.
//
// A byte order mark at the start is skipped. The offsets of the tokens are offsets in src.
func tokenize(src []byte) (tokens []token, ok bool) {
	tokens, why := lex(src)
	return tokens, why == ""
}

// lex is tokenize, with the reason why it cannot split src, such as "the string on line 3 does
// not end", or "" when it can.
func lex(src []byte) (tokens []token, why string) {
	// line counts the line breaks up to src[i], from the last offset that it got.
	lines, last := 1, 0
	line := func(i int) int {
		lines += bytes.Count(src[last:i], []byte("\n"))
		last = i
		return lines
	}
	nl := false
	for i := len(src) - len(bytes.TrimPrefix(src, bom)); i < len(src); {
		c := src[i]
		switch {
		case c == '\n' || c == '\r':
			nl = true
			i++
		case c == ' ' || c == '\t' || c == '\f' || c == '\v':
			i++
		case c >= 0x80:
			return nil, fmt.Sprintf("line %d has a character that is not ASCII outside strings, template literals, regular expressions and comments", line(i))
		case c == '\\':
			return nil, fmt.Sprintf("line %d has a backslash outside strings, template literals and regular expressions", line(i))
		case bytes.HasPrefix(src[i:], []byte("<!--")) || bytes.HasPrefix(src[i:], []byte("-->")):
			return nil, fmt.Sprintf("line %d has <!-- or -->, which start a comment in a CommonJS file", line(i))
		case bytes.HasPrefix(src[i:], []byte("//")):
			end := i
			for end < len(src) && src[end] != '\n' && src[end] != '\r' {
				end++
			}
			if lineSeparator(src[i:end]) {
				return nil, fmt.Sprintf("the comment on line %d has U+2028 or U+2029, which JavaScript reads as a line break", line(i))
			}
			i = end
		case bytes.HasPrefix(src[i:], []byte("/*")):
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return nil, fmt.Sprintf("the comment on line %d does not end", line(i))
			}
			if lineSeparator(src[i : i+end+2]) {
				return nil, fmt.Sprintf("the comment on line %d has U+2028 or U+2029, which JavaScript reads as a line break", line(i))
			}
			nl = nl || bytes.ContainsAny(src[i:i+end+2], "\r\n")
			i += end + 4
		default:
			end, kind := scanToken(src, i, tokens)
			switch {
			case end < 0 && c == '/' && ambiguousSlash(tokens) != "":
				return nil, fmt.Sprintf("the slash after %s on line %d can be a division or start a regular expression", ambiguousSlash(tokens), line(i))
			case end < 0:
				return nil, fmt.Sprintf("the string, template literal or regular expression on line %d does not end", line(i))
			case kind == regexToken && lineSeparator(src[i:end]):
				return nil, fmt.Sprintf("the regular expression on line %d has U+2028 or U+2029, which JavaScript reads as a line break", line(i))
			}
			tokens = append(tokens, token{text: string(src[i:end]), kind: kind, pos: i, line: line(i), nl: nl})
			nl = false
			i = end
		}
	}
	// Brackets must pair up.
	var open []int
	for i := range tokens {
		tokens[i].depth = len(open)
		if tokens[i].kind != punctToken {
			continue
		}
		switch t := tokens[i].text; t {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			if len(open) == 0 {
				return nil, fmt.Sprintf("the %s on line %d closes no bracket", t, tokens[i].line)
			}
			if o := tokens[open[len(open)-1]]; o.text != map[string]string{")": "(", "]": "[", "}": "{"}[t] {
				return nil, fmt.Sprintf("the %s on line %d does not close the %s on line %d", t, tokens[i].line, o.text, o.line)
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		t := tokens[open[len(open)-1]]
		return nil, fmt.Sprintf("the %s on line %d is not closed", t.text, t.line)
	}
	return tokens, ""
}

// scanToken returns the end and the kind of the token at src[i], or -1 when the token does not
// end. prev are the tokens before it, which tell a regular expression from a division.
func scanToken(src []byte, i int, prev []token) (int, byte) {
	c := src[i]
	switch {
	case c == '"' || c == '\'':
		for j := i + 1; j < len(src); j++ {
			switch src[j] {
			case '\\':
				j++
			case c:
				return j + 1, stringToken
			case '\n', '\r':
				return -1, 0
			}
		}
		return -1, 0
	case c == '`':
		for j := i + 1; j < len(src); j++ {
			switch {
			case src[j] == '\\':
				j++
			case src[j] == '`':
				return j + 1, templateToken
			case bytes.HasPrefix(src[j:], []byte("${")):
				end := skipBraces(src, j+1)
				if end < 0 {
					return -1, 0
				}
				j = end - 1
			}
		}
		return -1, 0
	case identPart(c) && (c < '0' || c > '9'):
		j := i + 1
		for j < len(src) && identPart(src[j]) {
			j++
		}
		return j, identToken
	case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
		j := i + 1
		for j < len(src) && (identPart(src[j]) || src[j] == '.') {
			j++
		}
		return j, numberToken
	case c == '/' && ambiguousSlash(prev) != "":
		return -1, 0
	case c == '/' && regexAllowed(prev):
		class := false
		for j := i + 1; j < len(src); j++ {
			switch src[j] {
			case '\\':
				j++
			case '[':
				class = true
			case ']':
				class = false
			case '/':
				if !class {
					for j++; j < len(src) && identPart(src[j]); j++ {
					}
					return j, regexToken
				}
			case '\n', '\r':
				return -1, 0
			}
		}
		return -1, 0
	}
	for _, p := range punctuators {
		if bytes.HasPrefix(src[i:], []byte(p)) {
			return i + len(p), punctToken
		}
	}
	return i + 1, punctToken
}

// ambiguousSlash returns the token before a slash after the tokens prev when Morph does not tell a
// division from a regular expression there, or "":
//   - After a closing brace, a slash is a division when the brace ends an object literal, and starts
//     a regular expression when it ends a block or a function declaration. A plain config has
//     neither.
//   - of, await and yield are keywords only in some places. As the names of variables, as in
//     const of = 1; of / 2, a slash after them is a division.
//   - In TypeScript, ! after a value asserts that it is not null, as in n! / 2, and a slash after it
//     is a division. In JavaScript, !/x/.test(s) negates a regular expression.
func ambiguousSlash(prev []token) string {
	if len(prev) == 0 {
		return ""
	}
	t := prev[len(prev)-1]
	if t.is("}") || t.is("!") || t.kind == identToken && contextual[t.text] && !member(prev, len(prev)-1) {
		return t.text
	}
	return ""
}

// identPart reports whether c can be part of an identifier. Morph reads only ASCII identifiers,
// see tokenize.
func identPart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$'
}

// lineSeparator reports whether b has U+2028 or U+2029, which JavaScript reads as line breaks.
func lineSeparator(b []byte) bool {
	return bytes.Contains(b, []byte("\u2028")) || bytes.Contains(b, []byte("\u2029"))
}

// regexAllowed reports whether a slash after the tokens prev starts a regular expression.
func regexAllowed(prev []token) bool {
	if len(prev) == 0 {
		return true
	}
	switch t := prev[len(prev)-1]; t.kind {
	case identToken:
		// A keyword, but not a property with the name of one, as in a.in / b.
		return beforeExpression[t.text] && !member(prev, len(prev)-1)
	case punctToken:
		switch t.text {
		case ")":
			return condition(prev)
		case "]", "}", "++", "--":
			return false
		}
		return true
	}
	return false
}

// conditions are the keywords whose statement has a condition in parentheses and then a statement.
var conditions = map[string]bool{"if": true, "while": true, "for": true, "with": true}

// condition reports whether the parenthesis at the end of prev closes the condition of an if,
// while, for or with statement, as in if (debug) /x/.test(s). A statement starts after it, so a
// slash there starts a regular expression and a bracket starts an array, not an index.
func condition(prev []token) bool {
	depth := 0
	for i := len(prev) - 1; i >= 0; i-- {
		switch {
		case prev[i].is(")"):
			depth++
		case prev[i].is("("):
			if depth--; depth > 0 {
				continue
			}
			k := i - 1
			if k > 0 && prev[k].kind == identToken && prev[k].text == "await" && prev[k-1].text == "for" {
				k-- // for await (...)
			}
			return k >= 0 && prev[k].kind == identToken && conditions[prev[k].text] && !member(prev, k)
		}
	}
	return false
}

// skipBraces returns the offset after the brace that closes the brace at src[i], with the strings,
// templates and comments in between, or -1.
func skipBraces(src []byte, i int) int {
	depth := 0
	for j := i; j < len(src); j++ {
		switch c := src[j]; {
		case c == '{':
			depth++
		case c == '}':
			if depth--; depth == 0 {
				return j + 1
			}
		case c == '"' || c == '\'' || c == '`':
			end, _ := scanToken(src, j, nil)
			if end < 0 {
				return -1
			}
			j = end - 1
		case bytes.HasPrefix(src[j:], []byte("//")):
			for j < len(src) && src[j] != '\n' {
				j++
			}
		case bytes.HasPrefix(src[j:], []byte("/*")):
			end := bytes.Index(src[j+2:], []byte("*/"))
			if end < 0 {
				return -1
			}
			j += end + 3
		}
	}
	return -1
}

// is reports whether a token is the punctuator p.
func (t token) is(p string) bool {
	return t.kind == punctToken && t.text == p
}

// literal is the value of a property of the exported config object.
type literal struct {
	kind byte     // stringToken, identToken for true and false, '[' for a list of strings, or 0 for any other value.
	text string   // The string, or true or false.
	list []string // The strings of a list.
	// start and end are the indexes of the first token of the value and of the comma or brace
	// after it. start is 0 for a shorthand property or a method.
	start, end int
}

// readConfig reads the top-level properties of the object that the source of a Next.js config
// exports. ok is true only when Morph can know every property: the file exports a plain object
// literal, with export default or module.exports = at the start of a top-level statement, directly
// or through a const that the file declares once at the top level and uses nowhere else, so that
// nothing can change the object. The object has no spread, computed key, getter, setter or
// __proto__. Any other shape, such as a plugin call, a function, a required or imported config,
// Object.assign, a property assignment, a condition or a file that tokenize or plain rejects, is
// unknown.
func readConfig(src []byte) (props map[string]literal, ok bool) {
	tokens, ok := tokenize(src)
	if !ok || !plain(tokens) {
		return nil, false
	}
	at, why := exportedValue(tokens)
	if why != "" {
		return nil, false
	}
	if t := tokens[at]; t.kind == identToken {
		if !statementEnd(tokens, at+1) {
			return nil, false
		}
		if at, why = constObject(tokens, t.text); why != "" {
			return nil, false
		}
	}
	if !tokens[at].is("{") {
		return nil, false
	}
	props, end, spread, ok := objectLiteral(tokens, at)
	if !ok || spread > 0 || !statementEnd(tokens, end) {
		return nil, false
	}
	return props, true
}

// plain reports whether the tokens have none of the code that Morph does not follow: a template
// literal with a substitution, whose code can change the object, as in
// `${Object.assign(config, { basePath: "/docs" })}`, a call of eval, whose string can do the same,
// or a top-level statement that topLevel does not allow.
func plain(tokens []token) bool {
	return unplain(tokens) == ""
}

// unplain returns why plain is false for the tokens, or "".
func unplain(tokens []token) string {
	for i, t := range tokens {
		switch {
		case t.kind == templateToken && strings.Contains(t.text, "${"):
			return fmt.Sprintf("the template literal on line %d has a substitution, whose code can change the object", t.line)
		case t.kind == identToken && t.text == "eval" && !member(tokens, i) && !key(tokens, i):
			return fmt.Sprintf("line %d calls eval, whose code can change the object", t.line)
		}
	}
	switch i := blocked(tokens); {
	case i < 0:
		return ""
	case tokens[i].kind == identToken && tokens[i].text == "return":
		return fmt.Sprintf("line %d has a return outside a function, which can end the file before the export", tokens[i].line)
	default:
		return fmt.Sprintf("line %d has top-level code at %q that is not an import, the export or a const, type or interface declaration, and such code can skip the export or change the object", tokens[i].line, tokens[i].text)
	}
}

// topLevel reports whether every top-level statement of the file is one that Morph allows next to
// the export: an import, a const, type or interface declaration, the export default or
// module.exports = statement, a "use strict" directive or an empty statement. Any other statement,
// such as if, return, a loop, a block, a function or class declaration, let, var or a bare call,
// can skip the export, as an early return does in a CommonJS file, or change the object out of
// sight.
//
// The split into statements follows automatic semicolon insertion only roughly. So that a wrong
// split cannot hide a statement in the one before it, topLevel does not depend on it for the
// statements that can skip the export: a statement keyword or ++ or -- outside brackets, and a
// return outside a function, make the file unknown wherever they are, see dangerous and
// moduleReturn.
func topLevel(tokens []token) bool {
	return blocked(tokens) < 0
}

// blocked returns the index of the token that makes topLevel false: the first token of a statement
// that it does not allow, or the token that dangerous or moduleReturn finds. It returns -1 when
// topLevel is true.
func blocked(tokens []token) int {
	if i := dangerous(tokens); i >= 0 {
		return i
	}
	if i := moduleReturn(tokens); i >= 0 {
		return i
	}
	start := 0
	for i := 1; i <= len(tokens); i++ {
		if i < len(tokens) && (tokens[i].depth != 0 || !newStatement(tokens, start, i)) {
			continue
		}
		if !allowed(tokens[start:i]) {
			return start
		}
		start = i
	}
	return -1
}

// statements are the keywords that start or continue a statement that topLevel does not allow, or
// that only such a statement can have, as break and case. Outside brackets, a plain config never
// has them, also inside a const declaration, as in const f = function () {}.
var statements = map[string]bool{"if": true, "else": true, "return": true, "for": true, "while": true, "do": true, "switch": true, "case": true, "try": true, "catch": true, "finally": true, "throw": true, "function": true, "class": true, "let": true, "var": true, "with": true, "delete": true, "await": true, "yield": true, "break": true, "continue": true, "debugger": true}

// dangerous returns the index of a token outside brackets that is a keyword of statements and not
// the name of a property, as in promise.catch, or ++ or --, which can end a statement where the
// split does not see it, or -1. The with of import attributes, as in import data from "./data.json" with
// { type: "json" }, is not the with statement, which takes parentheses.
func dangerous(tokens []token) int {
	for i, t := range tokens {
		switch {
		case t.depth != 0:
		case t.is("++"), t.is("--"):
			return i
		case t.kind == identToken && statements[t.text] && !member(tokens, i):
			if t.text != "with" || i+1 == len(tokens) || !tokens[i+1].is("{") {
				return i
			}
		}
	}
	return -1
}

// blocks are the keywords before the braces of a block, not of a function or an object.
var blocks = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "with": true}

// moduleReturn returns the index of a return that can be outside a function, or -1, as in a block at the top
// level: { if (skip) return }. Such a return ends a CommonJS file before its export. A return
// counts as one in a function only when one of the brackets around it is a parenthesis or a square
// bracket, where only a function can have a statement, or a brace after =>, after = or export
// default, which start an object or a function body, or after the parameters of a function or a
// method on the same line, as in headers() { or function () {. In doubt, as after a TypeScript
// return type in headers(): Promise<Header[]> {, the brace counts as a block and the check goes on
// with the brackets around it.
func moduleReturn(tokens []token) int {
	for i, t := range tokens {
		if t.kind != identToken || t.text != "return" || member(tokens, i) || key(tokens, i) {
			continue
		}
		inFunction := false
		for open := enclosing(tokens, i); open >= 0 && !inFunction; open = enclosing(tokens, open) {
			inFunction = !tokens[open].is("{") || functionBrace(tokens, open)
		}
		if !inFunction {
			return i
		}
	}
	return -1
}

// enclosing returns the index of the bracket that encloses tokens[i], or -1 at the top level.
func enclosing(tokens []token, i int) int {
	for j := i - 1; j >= 0; j-- {
		if tokens[j].depth < tokens[i].depth {
			return j
		}
	}
	return -1
}

// functionBrace reports whether the brace at tokens[open] starts a function body or an object, see
// moduleReturn.
func functionBrace(tokens []token, open int) bool {
	if open == 0 {
		return false
	}
	switch prev := tokens[open-1]; {
	case prev.is("=>"), prev.is("="):
		return true
	case prev.kind == identToken && prev.text == "default":
		return open >= 2 && tokens[open-2].kind == identToken && tokens[open-2].text == "export"
	case prev.is(")") && !tokens[open].nl:
		// The parameters of a function or a method, not the condition of a block, as in if (x) {.
		before := enclosing(tokens, open-1) - 1 // The token before the parenthesis.
		if before >= 1 && tokens[before].kind == identToken && tokens[before].text == "await" && tokens[before-1].text == "for" {
			before-- // for await (...) {
		}
		return !(before >= 0 && tokens[before].kind == identToken && blocks[tokens[before].text] && !member(tokens, before))
	}
	return false
}

// continuing are the identifiers that go on with the statement before them, as in
// } satisfies NextConfig or } from "next".
var continuing = map[string]bool{"as": true, "satisfies": true, "in": true, "instanceof": true, "from": true}

// newStatement reports whether the top-level token at tokens[i] starts a statement, in the
// statement that starts at tokens[start]. A statement starts after a semicolon. On the same line,
// it also starts after a closing brace, as in interface A {} if (x) {}, unless the token goes on
// with the statement. After a line break, it starts after a value when the token cannot go on with
// the expression, see automatic semicolon insertion in JavaScript. The module string after from
// and the body of an interface or the braces of an import go on with their statement.
func newStatement(tokens []token, start, i int) bool {
	prev, t := tokens[i-1], tokens[i]
	keyword := prev.kind == identToken && !member(tokens, i-1)
	switch {
	case prev.is(";"):
		return true
	case !t.nl && !prev.is("}"):
		return false
	case t.nl && (prev.kind == punctToken && !prev.is(")") && !prev.is("]") && !prev.is("}") || keyword && openers[prev.text]):
		// An operator or a keyword such as typeof before the line break: the expression goes on.
		return false
	case t.nl && keyword && prev.text == "from" && t.kind == stringToken:
		return false // import type { NextConfig } from\n  "next"
	case t.nl && t.is("{") && (interfaceHead(tokens[start:i]) || importHead(tokens[start:i])):
		return false // interface Extra\n{ ... } or import type\n{ NextConfig } from "next"
	case t.kind == identToken:
		return !continuing[t.text]
	case t.kind == punctToken:
		return t.is("{") || t.is("!") || t.is("~") || t.is("++") || t.is("--") || t.is("@")
	}
	return true
}

// interfaceHead reports whether the statement s is an interface declaration before its body, as in
// interface Extra or export interface Extra extends Base.
func interfaceHead(s []token) bool {
	if len(s) > 0 && s[0].kind == identToken && s[0].text == "export" {
		s = s[1:]
	}
	return len(s) >= 2 && s[0].kind == identToken && s[0].text == "interface" && !slices.ContainsFunc(s, func(t token) bool { return t.is("{") })
}

// importHead reports whether the statement s is an import before its braces, as in import or
// import type.
func importHead(s []token) bool {
	return len(s) >= 1 && len(s) <= 2 && s[0].kind == identToken && s[0].text == "import" && (len(s) == 1 || s[1].kind == identToken && s[1].text == "type")
}

// allowed reports whether a top-level statement is one that topLevel allows.
func allowed(s []token) bool {
	at := func(i int) token {
		if i < len(s) {
			return s[i]
		}
		return token{}
	}
	ident := func(i int, names ...string) bool {
		return at(i).kind == identToken && (len(names) == 0 || slices.Contains(names, at(i).text))
	}
	switch first := s[0]; {
	case first.is(";"):
		return len(s) == 1
	case first.kind == stringToken:
		value, _ := stringValue(first)
		return value == "use strict" && (len(s) == 1 || len(s) == 2 && s[1].is(";"))
	case ident(0, "import"):
		return !at(1).is("(") && !at(1).is(".") // Not import("x") or import.meta.
	case ident(0, "const"):
		return true
	case ident(0, "type", "interface"):
		return ident(1)
	case ident(0, "export"):
		return ident(1, "default", "const") || ident(1, "type", "interface") && ident(2)
	case ident(0, "module"):
		return at(1).is(".") && ident(2, "exports") && at(3).is("=")
	}
	return false
}

// member reports whether the token at i is the name of a property, as in config.module.
func member(tokens []token, i int) bool {
	return i > 0 && (tokens[i-1].is(".") || tokens[i-1].is("?."))
}

// key reports whether the identifier at i is the key of a property, as in { module: 1 }, or of a
// destructuring pattern.
func key(tokens []token, i int) bool {
	return i > 0 && (tokens[i-1].is("{") || tokens[i-1].is(",")) && i+1 < len(tokens) && tokens[i+1].is(":")
}

// exportedValue returns the index of the first token of the value that the file exports: the token
// after the only export default or module.exports = of the file, which must start a top-level
// statement, see statementStart. why is not "" when the file has no such export, another export
// that can be the config, or another use of module or exports, which can change it.
func exportedValue(tokens []token) (at int, why string) {
	at = -1
	for i, t := range tokens {
		if t.kind != identToken || member(tokens, i) || key(tokens, i) {
			continue
		}
		next := func(n int) token {
			if i+n < len(tokens) {
				return tokens[i+n]
			}
			return token{}
		}
		second := fmt.Sprintf("line %d has a second export", t.line)
		skipped := fmt.Sprintf("the export on line %d does not start a statement that always runs, as after if or in an expression", t.line)
		switch t.text {
		case "export":
			switch {
			case next(1).text == "default" && next(1).kind == identToken:
				if at >= 0 {
					return 0, second
				}
				if !statementStart(tokens, i) {
					return 0, skipped
				}
				at = i + 2
			case next(1).is("{"), next(1).is("*"), next(1).is("="):
				// export { config as default }, export * from and the export = of TypeScript.
				return 0, fmt.Sprintf("line %d exports with export %s, which Morph does not follow", t.line, next(1).text)
			}
		case "module":
			switch {
			case !next(1).is(".") || next(2).text != "exports" || !next(3).is("="):
				return 0, fmt.Sprintf("line %d uses module other than in module.exports =, which can change the export", t.line)
			case at >= 0:
				return 0, second
			case !statementStart(tokens, i):
				return 0, skipped
			}
			at = i + 4
		case "exports":
			return 0, fmt.Sprintf("line %d uses exports, which can change the export", t.line)
		}
	}
	if at < 0 || at >= len(tokens) {
		return 0, "it has no export default or module.exports ="
	}
	return at, ""
}

// openers are the keywords after which a line break does not end a statement: the statement goes
// on, as after if (...) or else, or it can end the file early, as return can in a CommonJS file.
var openers = map[string]bool{"if": true, "else": true, "for": true, "while": true, "do": true, "with": true, "switch": true, "case": true, "default": true, "return": true, "throw": true, "break": true, "continue": true, "try": true, "catch": true, "finally": true, "new": true, "delete": true, "void": true, "typeof": true, "instanceof": true, "in": true, "of": true, "yield": true, "await": true, "async": true, "export": true, "import": true, "extends": true, "const": true, "let": true, "var": true, "function": true, "class": true, "as": true, "satisfies": true, "debugger": true}

// statementStart reports whether tokens[i] starts a top-level statement that always runs: it is the
// first token of the file, or it comes after a semicolon or a closing brace at the top level, or
// after a line break that ends a complete statement. Before it, a keyword such as if (...), else or
// return, an operator such as ?, : or &&, or a bracket can make the statement conditional or part
// of an expression.
func statementStart(tokens []token, i int) bool {
	if tokens[i].depth != 0 {
		return false
	}
	if i == 0 {
		return true
	}
	switch prev := tokens[i-1]; {
	case prev.is(";"), prev.is("}"):
		return true
	case !tokens[i].nl:
		return false
	case prev.kind == identToken:
		return !openers[prev.text] || member(tokens, i-1)
	case prev.is(")"):
		return !header(tokens, i-1)
	default:
		return prev.kind == stringToken || prev.kind == numberToken || prev.kind == templateToken || prev.kind == regexToken || prev.is("]")
	}
}

// header reports whether the parenthesis at tokens[i] closes the condition of a statement, as in
// if (...) or while (...), so that a line break after it does not end the statement.
func header(tokens []token, i int) bool {
	open := i - 1
	for open >= 0 && tokens[open].depth != tokens[i].depth-1 {
		open--
	}
	return open > 0 && tokens[open-1].kind == identToken && openers[tokens[open-1].text] && !member(tokens, open-1)
}

// statementEnd reports whether the statement ends before tokens[i], after an optional TypeScript
// as or satisfies type, see typeName: at the end of the file, at a semicolon, or at a line break
// before an identifier that starts a statement. Any other token, such as an operator, can make the
// value part of a longer expression.
func statementEnd(tokens []token, i int) bool {
	for i < len(tokens) && tokens[i].kind == identToken && (tokens[i].text == "as" || tokens[i].text == "satisfies") {
		if i = typeName(tokens, i+1); i < 0 {
			return false
		}
	}
	if i == len(tokens) || tokens[i].is(";") {
		return true
	}
	t := tokens[i]
	return t.nl && t.kind == identToken && t.text != "in" && t.text != "instanceof" && t.text != "as" && t.text != "satisfies"
}

// typeName returns the index after the type that starts at tokens[i]: a name such as NextConfig,
// next.NextConfig or const, or a reference such as import("next").NextConfig. It returns -1 for
// any other type, such as Partial<NextConfig>: Morph does not tell a type argument from a
// comparison, as in {} as any < 2 ? {} : { basePath: "/docs" }.
func typeName(tokens []token, i int) int {
	if i+4 < len(tokens) && tokens[i].kind == identToken && tokens[i].text == "import" && tokens[i+1].is("(") && tokens[i+2].kind == stringToken && tokens[i+3].is(")") && tokens[i+4].is(".") {
		i += 5
	}
	if i >= len(tokens) || tokens[i].kind != identToken {
		return -1
	}
	for i++; i+1 < len(tokens) && tokens[i].is(".") && tokens[i+1].kind == identToken; i += 2 {
	}
	return i
}

// constObject returns the index of the brace of the object literal that a top-level const
// declaration of name sets. why is not "" when there is no such declaration, when name has another
// declaration, or when it has a reference other than the declaration and the export: such a
// reference can change the object, as Object.assign or a property assignment do.
func constObject(tokens []token, name string) (at int, why string) {
	at, refs := -1, 0
	for i, t := range tokens {
		if t.kind != identToken || t.text != name || member(tokens, i) || key(tokens, i) {
			continue
		}
		refs++
		if i == 0 || tokens[i-1].text != "const" || tokens[i-1].kind != identToken || t.depth != 0 {
			continue
		}
		if at >= 0 {
			return 0, fmt.Sprintf("line %d declares %s a second time", t.line, name)
		}
		j := i + 1
		if j < len(tokens) && tokens[j].is(":") {
			// A type, such as NextConfig or import("next").NextConfig.
			for j++; j < len(tokens) && !(tokens[j].is("=") && tokens[j].depth == 0); j++ {
			}
		}
		if j+1 >= len(tokens) || !tokens[j].is("=") || !tokens[j+1].is("{") {
			return 0, fmt.Sprintf("the const %s on line %d is not set to an object literal", name, t.line)
		}
		at = j + 1
	}
	switch {
	case at < 0:
		return 0, fmt.Sprintf("%s is not a const declared at the top level of the file", name)
	case refs != 2:
		return 0, fmt.Sprintf("the file uses %s in more places than its declaration and the export, and such a use can change the object", name)
	}
	return at, ""
}

// objectLiteral reads the properties of the object literal whose brace is tokens[open]. It returns
// the index after the closing brace, and the index of the last spread, as in ...shared, or 0 when
// the object has none. A spread can set any key, so a property counts only when it comes after the
// last spread. ok is false for a computed key, a getter, a setter or __proto__, which can set any
// key too.
func objectLiteral(tokens []token, open int) (props map[string]literal, end, spread int, ok bool) {
	props = map[string]literal{}
	inner := tokens[open].depth + 1
	for i := open + 1; i < len(tokens); {
		t := tokens[i]
		if t.is("}") {
			return props, i + 1, spread, true
		}
		if t.is("...") {
			spread = i
			for i++; i < len(tokens) && !(tokens[i].depth == inner && (tokens[i].is(",") || tokens[i].is("}"))); i++ {
			}
			if i < len(tokens) && tokens[i].is(",") {
				i++
			}
			continue
		}
		if i+1 < len(tokens) && startsKey(tokens[i+1]) {
			switch {
			case t.kind == identToken && (t.text == "get" || t.text == "set"):
				return nil, 0, 0, false
			case t.kind == identToken && t.text == "async", t.is("*"):
				i++ // An async or generator method.
			}
		}
		name, ok := propertyName(tokens[i])
		// A __proto__ property sets the prototype, which can have any key.
		if !ok || name == "__proto__" || i+1 >= len(tokens) {
			return nil, 0, 0, false
		}
		i++
		value := literal{}
		switch next := tokens[i]; {
		case next.is(":"):
			start := i + 1
			for i = start; i < len(tokens) && !(tokens[i].depth == inner && (tokens[i].is(",") || tokens[i].is("}"))); i++ {
			}
			value = literalValue(tokens[start:i])
			value.start, value.end = start, i
		case next.is("("), next.is("<"):
			// A method, with its parameters, return type and body.
			for ; i < len(tokens) && !(tokens[i].depth == inner && (tokens[i].is(",") || tokens[i].is("}"))); i++ {
			}
		case next.is(","), next.is("}"):
			// A shorthand property, set to a variable.
		default:
			return nil, 0, 0, false
		}
		props[name] = value
		if i < len(tokens) && tokens[i].is(",") {
			i++
		}
	}
	return nil, 0, 0, false
}

// startsKey reports whether a token can start the key of a property, as after get or async.
func startsKey(t token) bool {
	return t.kind == identToken || t.kind == stringToken || t.kind == numberToken || t.is("[") || t.is("*")
}

// propertyName returns the name of a property key: an identifier, a string literal or a number.
func propertyName(t token) (string, bool) {
	switch t.kind {
	case identToken, numberToken:
		return t.text, true
	case stringToken:
		return stringValue(t)
	}
	return "", false
}

// stringValue returns the value of a string literal or a template literal without substitutions.
// ok is false for a literal with an escape sequence, which Morph does not decode.
func stringValue(t token) (string, bool) {
	if t.kind != stringToken && t.kind != templateToken {
		return "", false
	}
	inner := t.text[1 : len(t.text)-1]
	if strings.Contains(inner, `\`) || t.kind == templateToken && strings.Contains(inner, "${") {
		return "", false
	}
	return inner, true
}

// literalValue reads the value of a property: a string, true or false, or an array of strings.
func literalValue(tokens []token) literal {
	if len(tokens) == 1 {
		if s, ok := stringValue(tokens[0]); ok {
			return literal{kind: stringToken, text: s}
		}
		if t := tokens[0]; t.kind == identToken && (t.text == "true" || t.text == "false") {
			return literal{kind: identToken, text: t.text}
		}
	}
	if len(tokens) < 2 || !tokens[0].is("[") || !tokens[len(tokens)-1].is("]") {
		return literal{}
	}
	list := []string{}
	items := tokens[1 : len(tokens)-1]
	for i := 0; i < len(items); i += 2 {
		s, ok := stringValue(items[i])
		if !ok || i+1 < len(items) && !items[i+1].is(",") {
			return literal{}
		}
		list = append(list, s)
	}
	return literal{kind: '[', list: list}
}
