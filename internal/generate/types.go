package generate

import (
	"encoding/json"
	"fmt"
	"go/token"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/morphtools/morph/internal/contract"
)

type model struct {
	typ      contract.Type
	name     string
	location contract.Location
}

type models map[string]model

func collectModels(ops []contract.Operation) (models, []contract.Diagnostic) {
	all := models{}
	counts := map[string]int{}
	localNames := map[string]string{}
	for _, op := range ops {
		if op.Input != nil && op.Input.OperationLocal {
			localNames[op.Input.Identity] = modulePrefix(op.Name) + "Input"
		}
		if op.Output.OperationLocal {
			localNames[op.Output.Identity] = modulePrefix(op.Name) + "Result"
		}
	}
	var diagnostics []contract.Diagnostic
	var visit func(contract.Type, contract.Location)
	visit = func(t contract.Type, loc contract.Location) {
		if !supported(t) {
			diagnostics = append(diagnostics, contract.Diagnostic{Location: loc, Code: "MORPH313",
				Message: fmt.Sprintf("Cannot emit TypeScript for %q.", t.Kind),
				Fix:     "Use a supported scalar, struct, nonempty enum, slice or fixed array of up to 32 elements.",
			})
			return
		}
		if t.Identity != "" && (t.Kind == "struct" || t.Kind == "enum" || t.Kind == "array" || t.Kind == "slice") {
			if _, ok := all[t.Identity]; ok {
				return
			}
			name, local := localNames[t.Identity]
			if !local {
				name = t.Name
				counts[name]++
			}
			all[t.Identity] = model{t, name, loc}
		}
		if t.Elem != nil {
			visit(*t.Elem, loc)
		}
		for _, f := range t.Fields {
			visit(f.Type, loc)
		}
	}
	for _, op := range ops {
		if op.Input != nil {
			visit(*op.Input, op.Location)
		}
		visit(op.Output, op.Location)
	}

	// Resolve names as a set so discovery order never gives one model priority.
	used := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(all)) {
		m := all[id]
		if !m.typ.OperationLocal && (counts[m.name] > 1 || reserved(m.name) || !token.IsExported(m.name)) {
			pkg := strings.TrimSuffix(id, "."+m.name)
			// Virtual dynamic segments repeat across resources. Use their static parent.
			for strings.HasPrefix(path.Base(pkg), "_morph_") {
				pkg = path.Dir(pkg)
			}
			m.name = modulePrefix(path.Base(pkg)) + m.name
			all[id] = m
		}
		if prev, exists := used[m.name]; exists || reserved(m.name) {
			if exists {
				prev = fmt.Sprintf("%s at %s", prev, all[prev].location.Source)
			} else {
				prev = "a reserved TypeScript name"
			}
			diagnostics = append(diagnostics, contract.Diagnostic{
				Location: m.location, Code: "MORPH312",
				Message: fmt.Sprintf("TypeScript type %q for %s conflicts with %s.", m.name, id, prev),
				Fix:     "Rename the operation, route segment or shared model to give it a unique public name.",
			})
		}
		used[m.name] = id
	}
	return all, diagnostics
}

func supported(t contract.Type) bool {
	switch t.Kind {
	case "string", "bool", "time", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64", "float64", "struct":
		return true
	case "array":
		return t.Length >= 0 && t.Length <= 32 && t.Elem != nil
	case "slice":
		return t.Elem != nil
	case "enum":
		return len(t.Values) != 0
	}
	return false
}

func reserved(name string) bool {
	switch name {
	case "Date", "Array", "ServerConfig", "InputOf", "OutputOf", "MorphError":
		return true
	}
	return false
}

func modulePrefix(pkg string) string {
	var b strings.Builder
	upper := true
	for _, r := range pkg {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
		}
		b.WriteRune(r)
		upper = false
	}
	if !token.IsExported(b.String()) {
		return "Model" + b.String()
	}
	return b.String()
}

func quote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func (all models) ref(t contract.Type) string {
	var value string
	if m, ok := all[t.Identity]; ok {
		value = m.name
	} else {
		value = all.definition(t)
	}
	if t.Nullable || t.Kind == "slice" {
		value += " | null"
	}
	return value
}

func (all models) definition(t contract.Type) string {
	switch t.Kind {
	case "string", "int64", "uint64", "time":
		switch t.Codec {
		case "bigint":
			return "bigint"
		case "date":
			return "Date"
		}
		return "string"
	case "bool":
		return "boolean"
	case "int8", "int16", "int32", "uint8", "uint16", "uint32", "float64":
		return "number"
	case "enum":
		values := make([]string, len(t.Values))
		for i, v := range t.Values {
			values[i] = quote(v)
		}
		return strings.Join(values, " | ")
	case "struct":
		var b strings.Builder
		b.WriteString("{")
		for _, f := range t.Fields {
			b.WriteString(" " + quote(f.Name))
			if f.Optional {
				b.WriteString("?")
			}
			b.WriteString(": " + all.ref(f.Type) + ";")
		}
		return b.String() + " }"
	case "slice":
		return "Array<" + all.ref(*t.Elem) + ">"
	case "array":
		parts := make([]string, t.Length)
		elem := all.ref(*t.Elem)
		for i := range parts {
			parts[i] = elem
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		panic("unknown contract type: " + t.Kind)
	}
}
