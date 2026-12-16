package contract

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Next.js matches a URL with the routes of the app in a fixed order, and the first route that
// matches serves it. At the first segment where two route paths differ, it tries a static segment
// before [name], [name] before [...name] and [...name] before [[...name]]. A URL path pattern is
// the URL path of a route folder, such as /api/docs/[...slug]. Its static segments are compared
// with the URL as the client sends it, with each item encoded as by EncodeSegment. The TypeScript
// client in packages/core/src/index.ts has the same rules.
//
// An intercepting segment is a marker such as (.) followed by a dynamic segment, such as (.)[id].
// Next.js matches it with one URL segment that starts with the marker and has more after it:
// (.)photo, with id "photo". A marker before a static name, as in (.)photo, is part of a static
// segment.
//
// Next.js first looks up the URL in the routes without dynamic or intercepting segments, and then
// tries the other routes in the order of getSortedRoutes in next/dist/shared/lib/router/utils/
// sorted-routes.js. That order sorts static segments as text, even one with an intercepting
// segment such as (.)[id], so (.)Foo comes before (.)[id] and (.)[id] before (.)foo.

// Segments splits a URL path pattern into its segments, without empty ones.
func Segments(pattern string) []string {
	return strings.FieldsFunc(pattern, func(r rune) bool { return r == '/' })
}

// markers are the interception markers in the order in which Next.js looks for them.
var markers = []string{"(..)(..)", "(.)", "(..)", "(...)"}

// intercepting returns the marker of an intercepting segment, such as (.) for (.)[id] or (..) for
// (..)[...slug].
func intercepting(segment string) (string, bool) {
	for _, marker := range markers {
		if rest, ok := strings.CutPrefix(segment, marker); ok {
			_, ok = ParseSegment(rest)
			return marker, ok
		}
	}
	return "", false
}

// matchesStatic reports whether a static or intercepting segment matches a segment of a URL.
func matchesStatic(segment, url string) bool {
	if marker, ok := intercepting(segment); ok {
		return len(url) > len(marker) && strings.HasPrefix(url, marker)
	}
	return segment == url
}

// static reports whether a route has only static segments, so that Next.js tries it first.
func static(route []string) bool {
	return !slices.ContainsFunc(route, func(segment string) bool {
		_, ok := intercepting(segment)
		return ok || rank(segment) > 0
	})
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

// DynamicConflict returns the segments of two route patterns at the first place where they
// differ, when Next.js does not serve both routes: two names for one kind of dynamic segment, such
// as [id] and [slug] in /api/docs/[id]/edit and /api/docs/[slug]/view, or a catch-all and an
// optional catch-all. next build passes, but next dev and next start stop with an error. It returns
// "" for routes that Next.js serves together, such as /api/docs/[id] and /api/docs/[...slug].
func DynamicConflict(a, b string) (sa, sb string) {
	x, y := Segments(a), Segments(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		p, dynamic := ParseSegment(x[i])
		q, both := ParseSegment(y[i])
		if dynamic && both && p.CatchAll == q.CatchAll {
			return x[i], y[i]
		}
		break
	}
	return "", ""
}

// CompareRoutes orders the segments of two route patterns as Next.js tries them: a route with only
// static segments first, then segment by segment, with a static segment before [name], [name]
// before [...name] and [...name] before [[...name]], static segments in the order of their text,
// and a route before the longer routes that it starts. The order is transitive. Go compares text
// by bytes and JavaScript by UTF-16 code units, which differ only between characters above U+FFFF
// and characters from U+E000 to U+FFFF.
func CompareRoutes(a, b []string) int {
	if sa, sb := static(a), static(b); sa != sb {
		if sa {
			return -1
		}
		return 1
	}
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

// Overlap reports whether a URL matches both URL path patterns.
func Overlap(a, b string) bool {
	return overlap(Segments(a), Segments(b))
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
		if rank(a[i]) == 0 && rank(b[i]) == 0 && !staticOverlap(a[i], b[i]) {
			return false
		}
	}
}

// staticOverlap reports whether a URL segment matches both static or intercepting segments.
func staticOverlap(a, b string) bool {
	ma, ia := intercepting(a)
	mb, ib := intercepting(b)
	switch {
	case ia && ib:
		// One marker starts with the other, as (..) and (..)(..), or they are equal.
		return strings.HasPrefix(ma, mb) || strings.HasPrefix(mb, ma)
	case ia:
		return matchesStatic(a, b)
	case ib:
		return matchesStatic(b, a)
	}
	return a == b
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
// matches an equal segment, an intercepting segment such as (.)[id] one segment that starts with
// its marker and has more after it, [name] any segment, [...name] one or more and [[...name]] any
// number.
func Match(route, url []string) bool {
	for i, part := range route {
		switch rank(part) {
		case 3:
			return true
		case 2:
			return len(url) > i
		}
		if i >= len(url) || rank(part) == 0 && !matchesStatic(part, url[i]) {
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

// PathValues returns example values of the path fields for a URL that Next.js serves with the
// route at pattern and not with a competitor. Each value is a word that no competitor has as a
// static segment at its place in the URL, such as example2 next to a folder named example. A
// catch-all gets the fewest items that reach the route, and an optional catch-all no items only
// when no list of items reaches it. When no URL reaches the route, winner is the competitor that
// serves the longest URL tried. A word that a competitor has as a static segment only adds
// matches, so when none of the URLs tried reaches the route, no URL does.
func PathValues(pattern string, competitors []string) (values map[string][]string, winner string) {
	own := Segments(pattern)
	longest := 0
	for _, route := range competitors {
		longest = max(longest, len(Segments(route)))
	}
	// word returns base, or base with a number when a competitor has that static segment at index i
	// of the URL.
	word := func(i int, base string) string {
		w := base
		for n := 2; slices.ContainsFunc(competitors, func(route string) bool {
			s := Segments(route)
			return i < len(s) && s[i] == w
		}); n++ {
			w = base + strconv.Itoa(n)
		}
		return w
	}
	items := []string{"example", "path", "to", "page"}
	counts := []int{1}
	if last, ok := ParseSegment(own[len(own)-1]); ok && last.CatchAll {
		// A competitor with more segments than the URL does not match it, unless it ends in a
		// catch-all. Such a competitor also matches every longer URL.
		for n := 2; len(own)-1+n <= longest+1; n++ {
			counts = append(counts, n)
		}
		if last.Optional {
			counts = append(counts, 0)
		}
	}
	for _, n := range counts {
		values = map[string][]string{}
		i := 0
		for _, part := range own {
			param, ok := ParseSegment(part)
			switch {
			case !ok:
				i++
			case !param.CatchAll:
				values[param.Name] = []string{word(i, "example")}
				i++
			default:
				values[param.Name] = []string{}
				for k := range n {
					base := "page" + strconv.Itoa(k+1)
					if k < len(items) {
						base = items[k]
					}
					values[param.Name] = append(values[param.Name], word(i, base))
					i++
				}
			}
		}
		if winner = Preferred(CallSegments(pattern, values), competitors); winner == "" {
			return values, ""
		}
	}
	return nil, winner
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
