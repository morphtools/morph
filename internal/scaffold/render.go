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

// example returns a call of the operation. siblings are the routes next to a catch-all, see
// contract.Siblings.
func (p plan) example(siblings []string) string {
	var fields []string
	for _, f := range p.fields {
		value := "1"
		switch f.Type.Kind {
		case "time":
			value = `"2026-01-01T00:00:00Z"`
		case "int", "int64", "uint", "uint64":
			// A JSON number, but decimal text in a query.
			if f.Source == "query" {
				value = `"1"`
			}
		case "bool":
			value = "true"
		case "string":
			value = `"example"`
		case "slice":
			value = exampleItems(siblings)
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
// catch-all and not to one of its siblings, such as two items next to a [name] folder.
func exampleItems(siblings []string) string {
	items := []string{"example", "path", "to", "page"}
	n := 1
	for n < len(items) && contract.SiblingFor(items[:n], siblings) != "" {
		n++
	}
	return `["` + strings.Join(items[:n], `", "`) + `"]`
}
