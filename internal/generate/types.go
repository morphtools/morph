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
	// State of the descriptor constants, see operations.
	visited, written bool
	recursive        bool // Its descriptor constant refers to a later one or to itself.
}

type models map[string]*model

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
		m, seen := all[t.Identity]
		if !supported(t) || t.Ref && !seen {
			diagnostics = append(diagnostics, contract.Diagnostic{Location: loc, Code: "MORPH313",
				Message: fmt.Sprintf("Cannot emit TypeScript for %q.", t.Kind),
				Fix:     "Use a supported scalar, struct, nonempty enum, slice, map or fixed array of up to 32 elements.",
			})
			return
		}
		if t.Ref {
			// The visit of the definition is complete or in progress.
			return
		}
		if isModel(t) {
			if seen && (m.input || !input) {
				return
			}
			if !seen {
				name, local := localNames[t.Identity]
				if !local {
					name = t.Name
					counts[name]++
				}
				m = &model{typ: plain(t), name: name, location: loc}
				all[t.Identity] = m
			}
			// A model first seen in an output is visited again for an input.
			m.input = m.input || input
		}
		if t.Key != nil {
			visit(*t.Key, loc, input)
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

	// Qualify shared names with as many package path segments as needed. Instances of one generic type
	// can differ only in the packages of their type arguments, so then use those packages too.
	// Resolve names as a set so discovery order never gives one model priority.
	groups := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(all)) {
		m := all[id]
		if !m.typ.OperationLocal && (counts[m.name] > 1 || reserved(m.name) || !token.IsExported(m.name)) {
			groups[m.name] = append(groups[m.name], id)
		}
	}
	for _, ids := range groups {
		if !all.qualify(ids, false) {
			all.qualify(ids, true)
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
				if strings.Contains(id, "[") {
					d.Fix = "Rename one of the type argument types, or the generic Go type, to give this instance a unique TypeScript name."
				}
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
	return t.Identity != "" && (t.Kind == "struct" || t.Kind == "enum" || t.Kind == "array" || t.Kind == "slice" || t.Kind == "map")
}

// qualify gives the models of ids names with the fewest package path segments that make them
// unique. It reports whether they are unique. If not, the names have all segments.
func (all models) qualify(ids []string, arguments bool) bool {
	for depth := 1; ; depth++ {
		names := map[string]bool{}
		complete := true
		for _, id := range ids {
			name, whole := qualifiedName(all[id].typ, depth, arguments)
			all[id].name = name
			names[name] = true
			complete = complete && whole
		}
		if len(names) == len(ids) || complete {
			return len(names) == len(ids)
		}
	}
}

// qualifiedName prefixes a model name with the last depth static segments of its package path and,
// when arguments is set, of the package paths of its type arguments. whole reports that no segment
// is left to add.
func qualifiedName(t contract.Type, depth int, arguments bool) (name string, whole bool) {
	identity, args, _ := strings.Cut(t.Identity, "[")
	packages := []string{strings.TrimSuffix(identity, "."+t.Name)}
	if arguments {
		for _, arg := range strings.FieldsFunc(args, func(r rune) bool { return strings.ContainsRune("[]*, ", r) }) {
			// A predeclared type such as string has no package.
			if i := strings.LastIndexByte(arg, '.'); i > 0 {
				packages = append(packages, arg[:i])
			}
		}
	}
	whole = true
	for _, pkg := range packages {
		var segments []string
		// Virtual dynamic segments and groups repeat across resources. Skip them.
		for _, s := range strings.Split(pkg, "/") {
			if !strings.HasPrefix(s, "_morph_") {
				segments = append(segments, s)
			}
		}
		whole = whole && depth >= len(segments)
		name += modulePrefix(strings.Join(segments[max(0, len(segments)-depth):], "/"))
	}
	return name + t.Name, whole
}

func supported(t contract.Type) bool {
	switch t.Kind {
	case "map":
		if t.Ref {
			return true
		}
		if t.Key == nil || t.Elem == nil {
			return false
		}
		switch t.Key.Kind {
		case "string", "enum", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64":
			return true
		}
		return false
	case "string", "bytes", "json", "bool", "time", "int8", "int16", "int32", "int64", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "struct":
		return true
	case "array":
		return t.Ref || t.Length >= 0 && t.Length <= 32 && t.Elem != nil
	case "slice":
		return t.Ref || t.Elem != nil
	case "enum":
		return len(t.Values) != 0
	}
	return false
}

func reserved(name string) bool {
	switch name {
	// K is the type parameter of a map with enum keys.
	case "Date", "Array", "Uint8Array", "ArrayBuffer", "K", "Descriptor", "JsonValue", "ServerConfig", "InputOf", "OutputOf", "MorphError":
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
	var value string
	if m, ok := all[t.Identity]; ok {
		value = m.name
	} else {
		value = all.definition(t, input)
	}
	if t.Nullable {
		value += " | null"
	}
	return value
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
	case "bytes":
		if t.Codec == "base64" {
			return "string"
		}
		return "Uint8Array<ArrayBuffer>"
	case "json":
		return "JsonValue"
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
	case "map":
		elem := all.ref(*t.Elem, input)
		// Record cannot refer to itself in a recursive type.
		if t.Key.Kind != "enum" {
			return "{ [key: string]: " + elem + " }"
		}
		// Go can leave out any enum key. The client omits undefined, as in a struct.
		if input {
			elem += " | undefined"
		}
		return "{ [K in " + all.ref(*t.Key, input) + "]?: " + elem + " }"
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
