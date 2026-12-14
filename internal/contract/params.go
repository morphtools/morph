package contract

import (
	"fmt"
	"go/format"
	"go/token"
	"strings"
)

// FieldName maps a wire name to an exported Go selector.
func FieldName(name string) string {
	if name == "id" {
		return "ID"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// ParamsSource is shared by the in-memory type checker and the disk emitter.
func ParamsSource(pkg string, params []string) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n// PathParams contains the dynamic segments of this route.\ntype PathParams struct {\n", pkg)
	seen := map[string]bool{}
	for _, name := range params {
		field := FieldName(name)
		if !token.IsExported(field) || field == "PathParams" || seen[field] {
			return nil, fmt.Errorf("cannot derive a unique exported field for [%s]", name)
		}
		seen[field] = true
		fmt.Fprintf(&b, "%s string `path:%q`\n", field, name)
	}
	b.WriteString("}\n")
	return format.Source([]byte(b.String()))
}
