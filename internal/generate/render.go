// Package generate renders the scanner's validated operations without touching disk.
package generate

import (
	"bytes"
	"cmp"
	"fmt"
	"go/format"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

// Render returns app-relative files without ownership markers. dir is the folder of the
// TypeScript client, such as src/morph. The writer selects installed adapters and adds the
// header and checksum before publishing the files.
func Render(ops []contract.Operation, dir string) (map[string][]byte, []contract.Diagnostic) {
	files := make(map[string][]byte)
	if len(ops) == 0 {
		return files, nil
	}
	ops = slices.Clone(ops)
	slices.SortFunc(ops, func(a, b contract.Operation) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Source, b.Source), cmp.Compare(a.Method, b.Method))
	})
	routes := make(map[string][]contract.Operation)
	for _, op := range ops {
		file := path.Join(path.Dir(op.Source), "route.go")
		routes[file] = append(routes[file], op)
	}
	for _, file := range slices.Sorted(maps.Keys(routes)) {
		group := routes[file]
		code, err := route(group)
		if err != nil {
			return nil, []contract.Diagnostic{{
				Location: group[0].Location, Code: "MORPH311",
				Message: fmt.Sprintf("Cannot format %s: %v", file, err),
				Fix:     "Check the route package and operation identifiers.",
			}}
		}
		files[file] = code
		for _, op := range group {
			if len(op.Params) == 0 {
				continue
			}
			src, err := contract.ParamsSource(op.Package, op.Params)
			if err != nil {
				return nil, []contract.Diagnostic{{Location: op.Location, Code: "MORPH102", Message: err.Error(), Fix: "Rename the dynamic segment."}}
			}
			files[path.Join(path.Dir(file), "params.go")] = src
			break
		}
	}
	models, diagnostics := collectModels(ops)
	if len(diagnostics) != 0 {
		return nil, diagnostics
	}
	files[dir+"/operations.ts"] = operations(ops, models)
	files[dir+"/index.ts"] = []byte(client)
	files[dir+"/server.ts"] = []byte(server)
	files[dir+"/tanstack.ts"] = adapter(ops, "tanstack", false)
	files[dir+"/tanstack/server.ts"] = adapter(ops, "tanstack", true)
	files[dir+"/swr.ts"] = adapter(ops, "swr", false)
	return files, nil
}

func route(ops []contract.Operation) ([]byte, error) {
	slices.SortFunc(ops, func(a, b contract.Operation) int { return cmp.Compare(a.Method, b.Method) })
	var b bytes.Buffer
	fmt.Fprintf(&b, "package %s\n\nimport (\n\"net/http\"\n\n\"github.com/morphtools/morph\"\n)\n\n", ops[0].Package)
	for _, op := range ops {
		factory := "Handler"
		if op.Context {
			factory = "ContextHandler"
		}
		if op.Input == nil {
			factory += "0"
		}
		fmt.Fprintf(&b, "var morph%s = ", op.Method)
		if op.Middleware {
			b.WriteString("Middleware(")
		}
		fmt.Fprintf(&b, "morph.%s(%s", factory, op.Symbol)
		if op.Input != nil {
			writeEnums(&b, *op.Input, "")
			if slices.ContainsFunc(op.Input.Fields, func(f contract.Field) bool { return f.Source == "path" && f.Type.Kind == "slice" }) {
				// Next.js generates ParamValues in the route package. It keeps an encoded slash
				// inside a catch-all segment apart from the slash between segments.
				b.WriteString(", morph.PathValues(ParamValues)")
			}
		}
		b.WriteString(")")
		if op.Middleware {
			b.WriteString(")")
		}
		b.WriteString("\n")
	}
	for _, op := range ops {
		fmt.Fprintf(&b, "\nfunc %[1]s(w http.ResponseWriter, r *http.Request) {\n morph%[1]s.ServeHTTP(w, r)\n}\n", op.Method)
	}
	return format.Source(b.Bytes())
}

// writeEnums writes the values of each enum at its path in the input: the wire names of the fields
// with dots, and ,key or ,value for a map. A recursive reference has no fields, so it ends here.
func writeEnums(b *bytes.Buffer, t contract.Type, prefix string) {
	if t.Kind == "enum" {
		fmt.Fprintf(b, ", morph.Enum(%q", prefix)
		for _, v := range t.Values {
			fmt.Fprintf(b, ", %q", v)
		}
		b.WriteString(")")
	}
	if t.Key != nil {
		writeEnums(b, *t.Key, prefix+",key")
		prefix += ",value"
	}
	if t.Elem != nil {
		writeEnums(b, *t.Elem, prefix)
	}
	for _, f := range t.Fields {
		writeEnums(b, f.Type, strings.TrimPrefix(prefix+"."+f.Name, "."))
	}
}
