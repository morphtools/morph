package scaffold

import (
	"fmt"
	"go/format"
	"slices"
	"strconv"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

func (p plan) render(pkg string) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\nimport (\n", pkg)
	first := "r *http.Request"
	if p.context {
		first = "ctx *morph.Context"
	} else {
		fmt.Fprintln(&b, `"net/http"`)
	}
	for _, f := range p.fields {
		if f.Type.Kind == "time" {
			fmt.Fprintln(&b, `"time"`)
			break
		}
	}
	fmt.Fprintln(&b, "\n\"github.com/morphtools/morph\"\n)")
	base := upper(p.symbol)
	if len(p.fields) > 0 {
		fmt.Fprintf(&b, "\ntype %sInput struct {\n", base)
		if p.fields[0].Source == "path" {
			fmt.Fprintln(&b, "PathParams")
		}
		for _, f := range p.fields {
			if f.Source == "path" {
				continue
			}
			kind, tag := f.Type.Kind, f.Name
			if kind == "time" {
				kind = "time.Time"
			}
			if f.Optional {
				kind = "*" + kind
			}
			fmt.Fprintf(&b, "%s %s `%s:%q`\n", contract.FieldName(f.Name), kind, f.Source, tag)
		}
		fmt.Fprintln(&b, "}")
		first += ", in " + base + "Input"
	}
	fmt.Fprintf(&b, "\ntype %sResult struct{}\n", base)
	fmt.Fprintf(&b, "\n// morph:%s\nfunc %s(%s) (%sResult, error) {\n", p.Method, p.symbol, first, base)
	fmt.Fprintf(&b, "return %sResult{}, morph.Fail(501, \"NOT_IMPLEMENTED\", \"Not implemented\")\n}\n", base)
	return format.Source([]byte(b.String()))
}

// example returns a call of the operation. competitors are the routes that Next.js tries before
// the route of the operation, see contract.Competitors. When Next.js serves every URL of the route
// with a competitor, example returns "" and the competitor that serves the longest URL it tried.
func (p plan) example(competitors []string) (call, winner string) {
	values, winner := pathValues(p.Path, competitors)
	if winner != "" {
		return "", winner
	}
	var fields []string
	for _, f := range p.fields {
		value := "1"
		switch f.Type.Kind {
		case "time":
			value = `"2026-01-01T00:00:00Z"`
		case "bool":
			value = "true"
		case "string":
			value = `"example"`
			if f.Source == "path" {
				value = `"` + values[f.Name][0] + `"`
			}
		case "slice":
			value = `["example"]`
			if f.Source == "path" {
				value = "[]"
				if items := values[f.Name]; len(items) > 0 {
					value = `["` + strings.Join(items, `", "`) + `"]`
				}
			}
		}
		fields = append(fields, f.Name+": "+value)
	}
	arg := ""
	if len(fields) > 0 {
		arg = "{ " + strings.Join(fields, ", ") + " }"
	}
	return "await api." + p.Name + "(" + arg + ")", ""
}

// pathValues returns example values of the path fields for a URL that Next.js serves with the
// route at pattern and not with a competitor. Each value is a word that no competitor has as a
// static segment at its place in the URL, such as example2 next to a folder named example. A
// catch-all gets the fewest items that reach the route, and an optional catch-all no items only
// when no list of items reaches it. When no URL reaches the route, winner is the competitor that
// serves the longest URL tried.
func pathValues(pattern string, competitors []string) (values map[string][]string, winner string) {
	own := contract.Segments(pattern)
	longest := 0
	for _, route := range competitors {
		longest = max(longest, len(contract.Segments(route)))
	}
	// word returns base, or base with a number when a competitor has that static segment at index i
	// of the URL.
	word := func(i int, base string) string {
		w := base
		for n := 2; slices.ContainsFunc(competitors, func(route string) bool {
			s := contract.Segments(route)
			return i < len(s) && s[i] == w
		}); n++ {
			w = base + strconv.Itoa(n)
		}
		return w
	}
	items := []string{"example", "path", "to", "page"}
	counts := []int{1}
	if last, ok := contract.ParseSegment(own[len(own)-1]); ok && last.CatchAll {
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
			param, ok := contract.ParseSegment(part)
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
		if winner = contract.Preferred(contract.CallSegments(pattern, values), competitors); winner == "" {
			return values, ""
		}
	}
	return nil, winner
}
