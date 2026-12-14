package generate

import (
	"bytes"
	"encoding/json"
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
	for _, id := range slices.Sorted(maps.Keys(all)) {
		m := all[id]
		fmt.Fprintf(&b, "export type %s = %s;\n\n", m.name, all.definition(m.typ))
	}
	b.WriteString("export function createOperations(config?: ServerConfig) {\n\treturn {\n")
	writeTree(&b, ops, "\t\t", func(op contract.Operation) string {
		input := "void"
		if op.Input != nil {
			input = all.ref(*op.Input)
		}
		spec, _ := json.Marshal(struct {
			Name   string         `json:"name"`
			Method string         `json:"method"`
			Path   string         `json:"path"`
			Input  *contract.Type `json:"input,omitempty"`
			Output contract.Type  `json:"output"`
		}{op.Name, op.Method, op.Path, op.Input, op.Output})
		return fmt.Sprintf("operation<%s, %s, %s>(%s, config)", input, all.ref(op.Output), quote(op.Method), spec)
	})
	b.WriteString("\t};\n}\n")
	return b.Bytes()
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
