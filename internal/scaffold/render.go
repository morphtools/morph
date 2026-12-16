package scaffold

import (
	"fmt"
	"go/format"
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
		if p.fields[0].Source == "path" && !p.explicitPath {
			fmt.Fprintln(&b, "PathParams")
		}
		for _, f := range p.fields {
			if f.Source == "path" && !p.explicitPath {
				continue
			}
			kind, tag := f.Type.Kind, fmt.Sprintf("%s:%q", f.Source, f.Name)
			switch {
			case kind == "time":
				kind = "time.Time"
			case kind == "slice":
				kind = "[]string" // A catch-all. An optional one is an empty list, not a pointer.
			case f.Optional:
				kind = "*" + kind
			}
			if f.Type.Codec == "bigint" {
				tag += ` morph:"bigint"`
			}
			fmt.Fprintf(&b, "%s %s `%s`\n", contract.FieldName(f.Name), kind, tag)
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
	values, winner := contract.PathValues(p.Path, competitors)
	if winner != "" {
		return "", winner
	}
	var fields []string
	for _, f := range p.fields {
		number := "1"
		if f.Source == "path" && f.Type.Kind != "string" && f.Type.Kind != "slice" {
			// An integer path field takes the first number that reaches the route, such as 2 next
			// to a folder named 1, as the words of PathValues do.
			number = p.pathNumber(f.Name, values, competitors)
		}
		value := number
		if f.Type.Codec == "bigint" {
			// A bigint literal such as 1n needs an ES2020 target, which create-next-app does not set.
			value = "BigInt(" + number + ")"
		}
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

// pathNumber returns the first number from 1 that, as the value of the path field name, makes a URL
// that Next.js serves with the route and not with a competitor. It changes values. Each competitor
// that matches a number at the place of the field has that number as a static segment, so one of
// the first len(competitors)+1 numbers reaches the route.
func (p plan) pathNumber(name string, values map[string][]string, competitors []string) string {
	number := "1"
	for n := 1; n <= len(competitors)+1; n++ {
		number = strconv.Itoa(n)
		values[name] = []string{number}
		if contract.Preferred(contract.CallSegments(p.Path, values), competitors) == "" {
			break
		}
	}
	return number
}
