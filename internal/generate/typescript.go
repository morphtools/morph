package generate

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

const client = `import { createOperations } from "./operations";

export { isMorphError, MorphError, type InputOf, type OutputOf } from "@morphtools/core";
export type * from "./operations";

export const api = createOperations();
`

const server = `import "server-only";
import type { ServerConfig } from "@morphtools/core";
import { createOperations } from "./operations";

export function createServerApi(config: ServerConfig) {
	return createOperations(config);
}
`

func operations(ops []contract.Operation, all models) []byte {
	var b bytes.Buffer
	b.WriteString("import { operation, type ServerConfig } from \"@morphtools/core\";\n\n")
	// Bump with contractVersion in packages/core/src/index.ts when the descriptor format changes
	// incompatibly. Version 1 is the first published format: 0.1.4 and earlier have none.
	b.WriteString("const contractVersion = 1;\n\n")
	ids := slices.Sorted(maps.Keys(all))
	for _, id := range ids {
		m := all[id]
		fmt.Fprintf(&b, "export type %s = %s;\n\n", m.name, all.definition(m.typ, m.input))
	}
	// Write each model descriptor once, after the models it refers to.
	written := map[string]bool{}
	var write func(contract.Type)
	write = func(t contract.Type) {
		m, ok := all[t.Identity]
		if ok && written[t.Identity] {
			return
		}
		if ok {
			written[t.Identity] = true
			t = m.typ
		}
		if t.Elem != nil {
			write(*t.Elem)
		}
		for _, f := range t.Fields {
			write(f.Type)
		}
		if ok {
			// Each reference adds its own nullability. A slice is nullable unless its field is
			// optional, which the codec checks on the field, so the model does not depend on which
			// field the generator saw first.
			t.Nullable = t.Kind == "slice"
			fmt.Fprintf(&b, "const %s = %s as const;\n\n", descriptorName(m), all.descriptor(t, true))
		}
	}
	for _, id := range ids {
		write(all[id].typ)
	}
	b.WriteString("export function createOperations(config?: ServerConfig) {\n\treturn {\n")
	writeTree(&b, ops, "\t\t", func(op contract.Operation) string {
		input, spec := "void", ""
		if len(op.Competitors) > 0 {
			competitors := make([]string, len(op.Competitors))
			for i, route := range op.Competitors {
				competitors[i] = quote(route)
			}
			spec = `,"competitors":[` + strings.Join(competitors, ",") + "]"
		}
		if op.Input != nil {
			// The path fields depend on the route, and operations at other routes can share the
			// input model. An input that differs from the model is written inline.
			own := !samePathFields(*op.Input, all[op.Input.Identity].typ)
			input = all.ref(*op.Input, true)
			if own {
				input = all.definition(*op.Input, true)
			}
			spec += `,"input":` + all.descriptor(*op.Input, own)
		}
		spec = fmt.Sprintf(`{contractVersion,"name":%s,"method":%s,"path":%s%s,"output":%s}`, quote(op.Name), quote(op.Method), quote(op.Path), spec, all.descriptor(op.Output, false))
		return fmt.Sprintf("operation<%s, %s, %s>(%s, config)", input, all.ref(op.Output, false), quote(op.Method), spec)
	})
	b.WriteString("\t};\n}\n")
	return b.Bytes()
}

// samePathFields reports whether two types of one model have the same path fields: the scanner
// sets Optional and MinItems of a path field from the route of the operation.
func samePathFields(a, b contract.Type) bool {
	return slices.EqualFunc(a.Fields, b.Fields, func(x, y contract.Field) bool {
		return x.Source != "path" || x.Optional == y.Optional && x.MinItems == y.MinItems
	})
}

// Model names are exported, so a suffix cannot collide with other values here.
func descriptorName(m model) string { return m.name + "Descriptor" }

// descriptor writes the codec description that the runtime reads. It leaves out
// Go names and identities. A model is a reference to its constant unless inline.
func (all models) descriptor(t contract.Type, inline bool) string {
	if m, ok := all[t.Identity]; ok && !inline {
		if t.Nullable && t.Kind != "slice" {
			return "{..." + descriptorName(m) + `,"nullable":true}`
		}
		return descriptorName(m)
	}
	parts := []string{`"kind":` + quote(t.Kind)}
	if t.Nullable {
		parts = append(parts, `"nullable":true`)
	}
	if t.Codec != "" {
		parts = append(parts, `"codec":`+quote(t.Codec))
	}
	if t.Text {
		parts = append(parts, `"text":true`)
	}
	if len(t.Fields) > 0 {
		fields := make([]string, len(t.Fields))
		for i, f := range t.Fields {
			optional := ""
			if f.Optional {
				optional = `,"optional":true`
			}
			fields[i] = fmt.Sprintf(`{"name":%s,"source":%s%s,"type":%s}`, quote(f.Name), quote(f.Source), optional, all.descriptor(f.Type, false))
		}
		parts = append(parts, `"fields":[`+strings.Join(fields, ",")+"]")
	}
	if t.Elem != nil {
		parts = append(parts, `"elem":`+all.descriptor(*t.Elem, false))
	}
	if t.Length != 0 {
		parts = append(parts, fmt.Sprintf(`"length":%d`, t.Length))
	}
	if len(t.Values) > 0 {
		values := make([]string, len(t.Values))
		for i, v := range t.Values {
			values[i] = quote(v)
		}
		parts = append(parts, `"values":[`+strings.Join(values, ",")+"]")
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func adapter(ops []contract.Operation, name string, serverOnly bool) []byte {
	var b bytes.Buffer
	if serverOnly {
		b.WriteString("import \"server-only\";\nimport type { ServerConfig } from \"@morphtools/core\";\n")
	}
	fmt.Fprintf(&b, "import { %s } from \"@morphtools/%s\";\n", name, name)
	indent := "\t"
	if serverOnly {
		b.WriteString(`import { createServerApi as createBaseApi } from "../server";

export function createServerApi(config: ServerConfig) {
	const base = createBaseApi(config);
	return {
`)
		indent = "\t\t"
	} else {
		b.WriteString(`import { api as base } from "./index";

export const api = {
`)
	}
	writeTree(&b, ops, indent, func(op contract.Operation) string {
		return name + "(base." + op.Name + ")"
	})
	if serverOnly {
		b.WriteString("\t};\n}\n")
	} else {
		b.WriteString("};\n")
	}
	return b.Bytes()
}

// Sorted operation names place each namespace in a contiguous range.
func writeTree(b *bytes.Buffer, ops []contract.Operation, indent string, binding func(contract.Operation) string) {
	var open []string
	closeTo := func(depth int) {
		for len(open) > depth {
			open = open[:len(open)-1]
			indent = strings.TrimSuffix(indent, "\t")
			b.WriteString(indent + "},\n")
		}
	}
	for _, op := range ops {
		parts := strings.Split(op.Name, ".")
		namespaces := parts[:len(parts)-1]
		common := 0
		for common < len(open) && common < len(namespaces) && open[common] == namespaces[common] {
			common++
		}
		closeTo(common)
		for _, name := range namespaces[common:] {
			b.WriteString(indent + name + ": {\n")
			indent += "\t"
		}
		open = namespaces
		b.WriteString(indent + "/**\n")
		for line := range strings.SplitSeq(op.Doc, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "morph:") || op.Doc == "" {
				continue
			}
			b.WriteString(indent + " * " + escapeDoc(line) + "\n")
		}
		fmt.Fprintf(b, "%s * @see %s#%s\n%s */\n", indent, escapeDoc(op.Source), op.Symbol, indent)
		fmt.Fprintf(b, "%s%s: %s,\n", indent, parts[len(parts)-1], binding(op))
	}
	closeTo(0)
}

func escapeDoc(s string) string {
	return strings.ReplaceAll(s, "*/", "*\\/")
}
