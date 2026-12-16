package scaffold

import (
	"fmt"
	"go/format"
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
		value := "1"
		if f.Type.Codec == "bigint" {
			// A bigint literal such as 1n needs an ES2020 target, which create-next-app does not set.
			value = "BigInt(1)"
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
