package generate

import (
	"encoding/json"
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/morphtools/morph/internal/contract"
)

type model struct {
	typ      contract.Type
	name     string
	location contract.Location
	input    bool // Reachable from an operation input.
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
	var visit func(contract.Type, contract.Location, bool)
	visit = func(t contract.Type, loc contract.Location, input bool) {
		if !supported(t) {
			diagnostics = append(diagnostics, contract.Diagnostic{Location: loc, Code: "MORPH313",
				Message: fmt.Sprintf("Cannot emit TypeScript for %q.", t.Kind),
				Fix:     "Use a supported scalar, struct, nonempty enum, slice or fixed array of up to 32 elements.",
			})
			return
		}
		if isModel(t) {
			m, seen := all[t.Identity]
			if seen && (m.input || !input) {
				return
			}
			if !seen {
				name, local := localNames[t.Identity]
				if !local {
					name = t.Name
					counts[name]++
				}
				m = model{typ: plain(t), name: name, location: loc}
			}
			// A model first seen in an output is visited again for an input.
			m.input = m.input || input
			all[t.Identity] = m
		}
		if t.Elem != nil {
			visit(*t.Elem, loc, input)
		}
		for _, f := range t.Fields {
			visit(f.Type, loc, input)
		}
	}
	for _, op := range ops {
		if op.Input != nil {
			visit(*op.Input, op.Location, true)
		}
		visit(op.Output, op.Location, false)
	}

	// Qualify shared names with as many package path segments as needed.
	// Resolve names as a set so discovery order never gives one model priority.
	groups := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(all)) {
		m := all[id]
		if !m.typ.OperationLocal && (counts[m.name] > 1 || reserved(m.name) || !token.IsExported(m.name)) {
			groups[m.name] = append(groups[m.name], id)
		}
	}
	for _, ids := range groups {
		for depth := 1; ; depth++ {
			names := map[string]bool{}
			complete := true
			for _, id := range ids {
				name, whole := qualify(all[id].typ, depth)
				names[name] = true
				complete = complete && whole
			}
			if len(names) == len(ids) || complete {
				for _, id := range ids {
					m := all[id]
					m.name, _ = qualify(m.typ, depth)
					all[id] = m
				}
				break
			}
		}
	}

	used := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(all)) {
		m := all[id]
		if prev, exists := used[m.name]; exists || reserved(m.name) {
			if exists {
				prev = fmt.Sprintf("%s at %s", prev, all[prev].location.Source)
			} else {
				prev = "a reserved TypeScript name"
			}
			d := contract.Diagnostic{
				Location: m.location, Code: "MORPH312",
				Message: fmt.Sprintf("TypeScript type %q for %s conflicts with %s.", m.name, id, prev),
				Fix:     "Rename the operation, route segment or shared model to give it a unique public name.",
			}
			if !m.typ.OperationLocal && m.typ.Declaration.Source != "" {
				// The package paths cannot tell the models apart, so the Go type must change.
				d.Location = m.typ.Declaration
				d.Fix = fmt.Sprintf("Rename the Go type %s to give it a unique TypeScript name.", m.typ.Name)
			}
			diagnostics = append(diagnostics, d)
		}
		used[m.name] = id
	}
	return all, diagnostics
}

// plain returns a model with the path fields of its Go type. The scanner sets Optional and
// MinItems of a path field from the route of the operation, and operations at other routes can
// share the model, so the named TypeScript type does not take them from whichever operation comes
// first. An operation whose path fields differ gets an inline type. An operation-local model has
// one operation, so it keeps the path fields of that route.
func plain(t contract.Type) contract.Type {
	if t.OperationLocal || !slices.ContainsFunc(t.Fields, func(f contract.Field) bool { return f.Source == "path" }) {
		return t
	}
	t.Fields = slices.Clone(t.Fields)
	for i := range t.Fields {
		if t.Fields[i].Source == "path" {
			t.Fields[i].Optional, t.Fields[i].MinItems = false, 0
		}
	}
	return t
}

func isModel(t contract.Type) bool {
	return t.Identity != "" && (t.Kind == "struct" || t.Kind == "enum" || t.Kind == "array" || t.Kind == "slice")
}

// qualify prefixes a model name with the last depth static segments of its
// package path. whole reports that no segment is left to add.
func qualify(t contract.Type, depth int) (name string, whole bool) {
	var segments []string
	// Virtual dynamic segments and groups repeat across resources. Skip them.
	for _, s := range strings.Split(strings.TrimSuffix(t.Identity, "."+t.Name), "/") {
		if !strings.HasPrefix(s, "_morph_") {
			segments = append(segments, s)
		}
	}
	depth = min(depth, len(segments))
	return modulePrefix(strings.Join(segments[len(segments)-depth:], "/")) + t.Name, depth == len(segments)
}

func supported(t contract.Type) bool {
	switch t.Kind {
	case "string", "bool", "time", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "struct":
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

// ref names a model or writes an inline type. input marks a type that callers
// supply, where an optional property also accepts undefined.
func (all models) ref(t contract.Type, input bool) string {
	value := all.nonNull(t, input)
	if t.Nullable || t.Kind == "slice" {
		value += " | null"
	}
	return value
}

// nonNull names a model or writes an inline type, without null.
func (all models) nonNull(t contract.Type, input bool) string {
	if m, ok := all[t.Identity]; ok {
		return m.name
	}
	return all.definition(t, input)
}

// catchAll writes the type of a catch-all path field. It is a list in the URL, never null. When a
// [name] route next to the catch-all takes every URL with one item, the list has two or more
// items, or none when the catch-all is optional.
func (all models) catchAll(f contract.Field, input bool) string {
	if f.MinItems < 2 {
		return all.definition(f.Type, input)
	}
	item := all.ref(*f.Type.Elem, input)
	list := fmt.Sprintf("[%s, %s, ...%s[]]", item, item, item)
	if f.Optional {
		return "[] | " + list
	}
	return list
}

func (all models) definition(t contract.Type, input bool) string {
	switch t.Kind {
	case "string", "time":
		if t.Codec == "date" {
			return "Date"
		}
		return "string"
	case "int64", "uint64":
		switch {
		case t.Codec == "bigint":
			return "bigint"
		case t.Text:
			return "string"
		}
		return "number"
	case "bool":
		return "boolean"
	case "int8", "int16", "int32", "uint8", "uint16", "uint32", "float32", "float64":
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
			switch {
			case f.Source == "path" && f.Type.Kind == "slice":
				b.WriteString(": " + all.catchAll(f, input))
			case f.Optional && f.Type.Kind == "slice":
				// The client leaves out an optional list, and Go omits a nil one, so it is never null.
				b.WriteString(": " + all.nonNull(f.Type, input))
			default:
				b.WriteString(": " + all.ref(f.Type, input))
			}
			// The client omits undefined, so allow it under exactOptionalPropertyTypes.
			if f.Optional && input {
				b.WriteString(" | undefined")
			}
			b.WriteString(";")
		}
		return b.String() + " }"
	case "slice":
		return "Array<" + all.ref(*t.Elem, input) + ">"
	case "array":
		parts := make([]string, t.Length)
		elem := all.ref(*t.Elem, input)
		for i := range parts {
			parts[i] = elem
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		panic("unknown contract type: " + t.Kind)
	}
}
