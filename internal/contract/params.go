package contract

import (
	"fmt"
	"go/format"
	"go/token"
	"path"
	"slices"
	"strings"
)

// initialisms are the words that Go style writes in one case, such as ID in PostID.
const initialisms = " ACL API ASCII CPU CSS DNS EOF GUID HTML HTTP HTTPS ID IP JSON QPS RAM RPC SLA SMTP SQL SSH TCP TLS TTL UDP UI UID URI URL UTF8 UUID VM XML XMPP XSRF XSS "

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

func isLower(c byte) bool { return 'a' <= c && c <= 'z' }

// FieldName maps a wire name to an exported Go selector. Like Go style, it writes common
// initialisms in upper case: userId becomes UserID and apiUrl becomes APIURL.
func FieldName(name string) string {
	var b strings.Builder
	start := 0
	word := func(end int) {
		w := name[start:end]
		if strings.Contains(initialisms, " "+strings.ToUpper(w)+" ") {
			w = strings.ToUpper(w)
		}
		b.WriteString(w)
		start = end
	}
	for i := 1; i < len(name); i++ {
		// A word starts at an upper case letter after a lower case letter or a digit, or at the
		// last upper case letter of a run that a lower case letter follows, as in HTTPServer.
		prev, c := name[i-1], name[i]
		next := i+1 < len(name) && isLower(name[i+1])
		if isUpper(c) && (isLower(prev) || '0' <= prev && prev <= '9' || isUpper(prev) && next) {
			word(i)
		}
	}
	word(len(name))
	s := b.String()
	return strings.ToUpper(s[:1]) + s[1:]
}

// Param is a dynamic route segment: [name], [...name] or [[...name]].
type Param struct {
	Name     string
	CatchAll bool // [...name] or [[...name]]: one or more segments, read as []string.
	Optional bool // [[...name]]: the URL can also have no segment for it.
}

// ParseSegment reads a dynamic folder name. ok is false for any other folder name. It does not
// check the parameter name.
func ParseSegment(segment string) (p Param, ok bool) {
	switch {
	case strings.HasPrefix(segment, "[[...") && strings.HasSuffix(segment, "]]"):
		return Param{Name: segment[5 : len(segment)-2], CatchAll: true, Optional: true}, true
	case strings.HasPrefix(segment, "[...") && strings.HasSuffix(segment, "]"):
		return Param{Name: segment[4 : len(segment)-1], CatchAll: true}, true
	case strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]"):
		return Param{Name: segment[1 : len(segment)-1]}, true
	}
	return Param{}, false
}

// Segment returns the folder name of the parameter.
func (p Param) Segment() string {
	switch {
	case p.Optional:
		return "[[..." + p.Name + "]]"
	case p.CatchAll:
		return "[..." + p.Name + "]"
	}
	return "[" + p.Name + "]"
}

// Suggestion returns a valid folder name of the same kind as p: [id], [...slug] or [[...slug]].
func (p Param) Suggestion() string {
	name := "id"
	if p.CatchAll {
		name = "slug"
	}
	return Param{Name: name, CatchAll: p.CatchAll, Optional: p.Optional}.Segment()
}

// Siblings returns the routes that Next.js prefers to the catch-all route at the URL path
// catchAll, such as /api/docs/[...slug], for some lists of items. routes are the URL paths of all
// routes. Next.js tries a static folder and a [name] folder before a catch-all folder at the same
// level, so each route under the parent of the catch-all, except the catch-all itself, takes the
// URLs that its path matches. Each result is a route path relative to that parent, such as [id],
// search or deep/[q], sorted and without duplicates. See SiblingFor.
func Siblings(catchAll string, routes []string) []string {
	parent := path.Dir(catchAll) + "/"
	var siblings []string
	for _, route := range routes {
		rel, ok := strings.CutPrefix(route, parent)
		first, _, _ := strings.Cut(rel, "/")
		// The catch-all folder itself, or a catch-all that Next.js rejects next to it.
		if p, dynamic := ParseSegment(first); !ok || dynamic && p.CatchAll {
			continue
		}
		siblings = append(siblings, rel)
	}
	slices.Sort(siblings)
	return slices.Compact(siblings)
}

// SiblingFor returns the first of siblings, see Siblings, that Next.js serves the URL of the
// catch-all items with, or "". A static segment matches an equal item, [name] any item, [...name]
// one or more items and [[...name]] any number of items. The TypeScript client has the same rule.
func SiblingFor(items, siblings []string) string {
	for _, sibling := range siblings {
		if matchRoute(items, strings.Split(sibling, "/")) {
			return sibling
		}
	}
	return ""
}

func matchRoute(items, parts []string) bool {
	for i, part := range parts {
		p, dynamic := ParseSegment(part)
		switch {
		case p.Optional:
			return true
		case p.CatchAll:
			return len(items) > i
		case i >= len(items) || !dynamic && part != items[i]:
			return false
		}
	}
	return len(items) == len(parts)
}

// OneItemSibling reports whether a [name] folder next to the catch-all takes every URL with one
// item, so that the catch-all receives two or more items, or none when it is optional.
func OneItemSibling(siblings []string) bool {
	return slices.ContainsFunc(siblings, func(s string) bool {
		_, dynamic := ParseSegment(s)
		return dynamic && !strings.Contains(s, "/")
	})
}

// ParamsSource is shared by the in-memory type checker and the disk emitter.
func ParamsSource(pkg string, params []Param) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n// PathParams contains the dynamic segments of this route.\ntype PathParams struct {\n", pkg)
	seen := map[string]bool{}
	for _, p := range params {
		field := FieldName(p.Name)
		if !token.IsExported(field) || field == "PathParams" || seen[field] {
			return nil, fmt.Errorf("cannot derive a unique exported field for [%s]", p.Name)
		}
		seen[field] = true
		kind := "string"
		if p.CatchAll {
			kind = "[]string"
		}
		fmt.Fprintf(&b, "%s %s `path:%q`\n", field, kind, p.Name)
	}
	b.WriteString("}\n")
	return format.Source([]byte(b.String()))
}

// ParamValuesStub returns a stand-in for the file that declares ParamValues, which Next.js
// generates in each route package as ParamValuesFile. Go tools outside Next.js need it to
// type-check a route package that calls ParamValues. The scanner and the editor driver add it to
// the package that they check, never to the route folder, where it would clash with the real one.
func ParamValuesStub(pkg string) []byte {
	return fmt.Appendf(nil, `package %s

import "net/http"

// ParamValues returns decoded route parameters, including individual catch-all segments.
// Next.js generates the real helper when it compiles the route.
func ParamValues(r *http.Request, name string) []string { return nil }
`, pkg)
}

// ParamValuesFile is the name of the file in which Next.js 16.5 declares ParamValues. Next
// reserves zz_next_route_*.go names for its generated code.
const ParamValuesFile = "zz_next_route_handler.go"
