package contract

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Next.js matches a URL with the routes of the app in a fixed order, and the first route that
// matches serves it. At the first segment where two route paths differ, it tries a static segment
// before [name], [name] before [...name] and [...name] before [[...name]]. A URL path pattern is
// the URL path of a route folder, such as /api/docs/[...slug]. Its static segments are compared
// with the URL as the client sends it, with each item encoded as by EncodeSegment. The TypeScript
// client in packages/core/src/index.ts has the same rules.

// Segments splits a URL path pattern into its segments, without empty ones.
func Segments(pattern string) []string {
	return strings.FieldsFunc(pattern, func(r rune) bool { return r == '/' })
}

// rank is the position of the kind of a segment in the order of Next.js.
func rank(segment string) int {
	p, ok := ParseSegment(segment)
	switch {
	case !ok:
		return 0
	case p.Optional:
		return 3
	case p.CatchAll:
		return 2
	}
	return 1
}

// Shape returns a URL path pattern with the kind of each dynamic segment in place of its name:
// [], [...] or [[...]]. Next.js stops the build on two routes with the same shape, such as
// /api/docs/[id] and /api/docs/[slug] in another route group.
func Shape(pattern string) string {
	parts := strings.Split(pattern, "/")
	for i, part := range parts {
		parts[i] = [...]string{part, "[]", "[...]", "[[...]]"}[rank(part)]
	}
	return strings.Join(parts, "/")
}

// CompareRoutes orders the segments of two route patterns as Next.js tries them.
func CompareRoutes(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if c := cmp.Compare(rank(a[i]), rank(b[i])); c != 0 {
			return c
		}
		if rank(a[i]) == 0 && a[i] != b[i] {
			return strings.Compare(a[i], b[i])
		}
	}
	return cmp.Compare(len(a), len(b))
}

// overlap reports whether a URL matches both route patterns.
func overlap(a, b []string) bool {
	for i := 0; ; i++ {
		if i == len(a) || i == len(b) {
			// Only an optional catch-all matches the end of the URL.
			return len(a) == len(b) || i < len(a) && rank(a[i]) == 3 || i < len(b) && rank(b[i]) == 3
		}
		if rank(a[i]) >= 2 || rank(b[i]) >= 2 {
			return true
		}
		if rank(a[i]) == 0 && rank(b[i]) == 0 && a[i] != b[i] {
			return false
		}
	}
}

// Competitors returns the routes that Next.js tries before the route at pattern and that match
// some of its URLs, in the order in which Next.js tries them. Next.js serves these URLs with the
// first of them that matches, see Preferred. routes are the URL path patterns of all routes that
// Next.js serves. The result is nil when no route competes.
func Competitors(pattern string, routes []string) []string {
	own := Segments(pattern)
	var competitors []string
	for _, route := range routes {
		if other := Segments(route); CompareRoutes(other, own) < 0 && overlap(other, own) {
			competitors = append(competitors, route)
		}
	}
	slices.SortFunc(competitors, func(a, b string) int {
		return cmp.Or(CompareRoutes(Segments(a), Segments(b)), strings.Compare(a, b))
	})
	return slices.Compact(competitors)
}

// Match reports whether the segments of a URL path match a route pattern. A static segment
// matches an equal segment, [name] any segment, [...name] one or more and [[...name]] any number.
func Match(route, url []string) bool {
	for i, part := range route {
		switch rank(part) {
		case 3:
			return true
		case 2:
			return len(url) > i
		}
		if i >= len(url) || rank(part) == 0 && part != url[i] {
			return false
		}
	}
	return len(url) == len(route)
}

// Preferred returns the first of competitors, see Competitors, that matches the segments of a
// URL path, or "". Next.js serves the URL with that route.
func Preferred(url, competitors []string) string {
	for _, route := range competitors {
		if Match(Segments(route), url) {
			return route
		}
	}
	return ""
}

// OneItemTaken reports whether a [name] route next to the catch-all at the end of pattern takes
// every URL with one item for it, so that the catch-all needs two or more items.
func OneItemTaken(pattern string, competitors []string) bool {
	own := Segments(pattern)
	last := len(own) - 1
	return slices.ContainsFunc(competitors, func(route string) bool {
		other := Segments(route)
		return len(other) == len(own) && rank(other[last]) == 1 && CompareRoutes(other[:last], own[:last]) == 0
	})
}

// CallSegments returns the segments of the URL that the client builds for a route pattern, with
// the items of each dynamic segment from values, encoded by EncodeSegment.
func CallSegments(pattern string, values map[string][]string) []string {
	var url []string
	for _, part := range Segments(pattern) {
		p, ok := ParseSegment(part)
		if !ok {
			url = append(url, part)
			continue
		}
		for _, item := range values[p.Name] {
			url = append(url, EncodeSegment(item))
		}
	}
	return url
}

// EncodeSegment encodes a path item like encodeURIComponent in JavaScript, as the client does.
func EncodeSegment(item string) string {
	var b strings.Builder
	for _, c := range []byte(item) {
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
