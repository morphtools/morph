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
// the route of the operation, see contract.Competitors.
func (p plan) example(competitors []string) string {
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
		case "slice":
			value = p.exampleItems(competitors)
		}
		fields = append(fields, f.Name+": "+value)
	}
	arg := ""
	if len(fields) > 0 {
		arg = "{ " + strings.Join(fields, ", ") + " }"
	}
	return "await api." + p.Name + "(" + arg + ")"
}

// exampleItems returns the shortest list of example catch-all items that Next.js sends to the
// route of the operation and not to a competing route, such as two items next to a [name] folder.
func (p plan) exampleItems(competitors []string) string {
	items := []string{"example", "path", "to", "page"}
	values := map[string][]string{}
	for _, f := range p.fields {
		if f.Source == "path" {
			values[f.Name] = []string{"example"}
		}
	}
	n := 1
	for ; n < len(items); n++ {
		for _, f := range p.fields {
			if f.Source == "path" && f.Type.Kind == "slice" {
				values[f.Name] = items[:n]
			}
		}
		if contract.Preferred(contract.CallSegments(p.Path, values), competitors) == "" {
			break
		}
	}
	return `["` + strings.Join(items[:n], `", "`) + `"]`
}
