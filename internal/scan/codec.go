package scan

import (
	"fmt"
	"go/types"
	"strings"
)

// codec is how encoding/json represents a type: by its Go kind, as text or with its own JSON methods.
type codec string

const (
	kindCodec codec = ""
	textCodec codec = "text"
	jsonCodec codec = "JSON"
)

// codecMethod is a method that encoding/json calls.
type codecMethod struct {
	codec   codec
	input   bool // The method reads a request value. The others write a response value.
	name    string
	params  string // The parameter type with the full package path, or empty.
	results string
}

// codecMethods has the usual method for each codec and direction first.
var codecMethods = []codecMethod{
	{jsonCodec, false, "MarshalJSON", "", "([]byte, error)"},
	{jsonCodec, false, "MarshalJSONTo", "*encoding/json/jsontext.Encoder", "error"},
	{jsonCodec, true, "UnmarshalJSON", "[]byte", "error"},
	{jsonCodec, true, "UnmarshalJSONFrom", "*encoding/json/jsontext.Decoder", "error"},
	{textCodec, false, "MarshalText", "", "([]byte, error)"},
	{textCodec, false, "AppendText", "[]byte", "([]byte, error)"},
	{textCodec, true, "UnmarshalText", "[]byte", "error"},
}

// declaration returns the start of the declaration of the method on a type, such as
// func (v ID) MarshalText() ([]byte, error).
func (m codecMethod) declaration(typeName string) string {
	if m.input {
		typeName = "*" + typeName
	}
	return fmt.Sprintf("func (v %s) %s(%s) %s", typeName, m.name, m.params, m.results)
}

// on reports whether t has the method, also with a pointer receiver. depth is above 1 when t has it
// only from an embedded field.
func (m codecMethod) on(t types.Type) (depth int, ok bool) {
	if types.IsInterface(t) {
		return 0, false
	}
	obj, index, _ := types.LookupFieldOrMethod(t, true, nil, m.name)
	fn, ok := obj.(*types.Func)
	if !ok || fn.Signature().Variadic() {
		return 0, false
	}
	params, results := tuple(fn.Signature().Params()), tuple(fn.Signature().Results())
	if len(results) > 1 {
		results = []string{"(" + strings.Join(results, ", ") + ")"}
	}
	return len(index), strings.Join(params, ", ") == m.params && strings.Join(results, "") == m.results
}

// tuple returns the types with full package paths. It resolves aliases, which types.TypeString keeps.
func tuple(vars *types.Tuple) []string {
	var list []string
	for v := range vars.Variables() {
		t := types.Unalias(v.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.NewPointer(types.Unalias(p.Elem()))
		}
		if types.Identical(t, types.NewSlice(types.Typ[types.Uint8])) {
			list = append(list, "[]byte")
		} else {
			list = append(list, types.TypeString(t, (*types.Package).Path))
		}
	}
	return list
}

// codecOf returns the codec that encoding/json uses for t. JSON methods win over text methods.
// time.Time and json.RawMessage have their own rules, see model.
func codecOf(t types.Type) codec {
	if exact(t, "time", "Time") || isRaw(t) {
		return kindCodec
	}
	for _, m := range codecMethods {
		if _, ok := m.on(t); ok {
			return m.codec
		}
	}
	return kindCodec
}

// readsText reports whether UnmarshalText reads t in a URL, where the JSON methods do not matter.
func readsText(t types.Type) bool {
	_, ok := codecMethods[len(codecMethods)-1].on(t)
	return ok && !exact(t, "time", "Time")
}

// codecProblem explains why Morph cannot use the methods of codec c on t, or returns no reason. A
// pointer value has the methods with a pointer receiver in both directions. Without a pointer,
// encoding/json calls such a method only when it writes a value that is addressable, such as a slice
// item, so what it sends for one type depends on the place of the value.
func (w *walk) codecProblem(t types.Type, c codec, pointer, key bool) (reason, fix string) {
	name := label(t)
	var usual codecMethod
	var promoted []string
	ready, onPointer := false, ""
	for _, m := range codecMethods {
		if m.codec != c {
			continue
		}
		if m.input == w.input && usual.name == "" {
			usual = m
		}
		depth, ok := m.on(t)
		if !ok {
			continue
		}
		if depth > 1 {
			promoted = append(promoted, m.name)
		}
		if m.input != w.input {
			continue
		}
		if obj, _, _ := types.LookupFieldOrMethod(t, pointer || w.input, nil, m.name); obj == nil {
			onPointer = m.name
		} else {
			ready = true
		}
	}
	switch {
	case len(promoted) > 0:
		return fmt.Sprintf("%s gets %s from an embedded field, so encoding/json sends the whole struct as that one value.", name, andList(promoted)),
			"Give the embedded type a field name, such as ID uuid.UUID `json:\"id\"`."
	case ready:
		return "", ""
	case onPointer != "":
		fix = fmt.Sprintf("Use a value receiver: %s.", usual.declaration(name))
		if !key {
			fix += fmt.Sprintf(" Or use the pointer *%s.", name)
		}
		return fmt.Sprintf("%s has %s only on a pointer receiver, so encoding/json does not always call it.", name, onPointer), fix
	}
	return fmt.Sprintf("%s has no %s method.", name, usual.name),
		fmt.Sprintf("Add %s, or use string or a struct without %s methods.", usual.declaration(name), c)
}

// losesRaw reports whether a type definition such as type Meta json.RawMessage gives t. The new type
// has no JSON methods, so encoding/json writes its bytes as base64.
func (s *scanState) losesRaw(t types.Type) bool {
	for t != nil {
		if isRaw(t) {
			return true
		}
		n, ok := types.Unalias(t).(*types.Named)
		if !ok {
			return false
		}
		t = s.definitions[n.Obj()]
	}
	return false
}

// isRaw reports whether t is json.RawMessage, an alias of jsontext.Value.
func isRaw(t types.Type) bool {
	return exact(t, "encoding/json/jsontext", "Value")
}

// isBytes reports whether t has the underlying type []byte. The element type must be byte itself.
func isBytes(t types.Type) bool {
	s, ok := t.Underlying().(*types.Slice)
	return ok && types.Identical(s.Elem(), types.Typ[types.Uint8])
}

// label returns the name of a type for a message, without packages.
func label(t types.Type) string {
	return strings.ReplaceAll(types.TypeString(t, func(*types.Package) string { return "" }), "interface{}", "any")
}

// typeName returns the TypeScript name of t and its identity: the package path and the name, and the
// type arguments of a generic type in brackets. The name of a generic type includes its type
// arguments, such as PagePost for Page[Post]. unnamed is a type argument without a name, if any.
func typeName(t types.Type) (name, identity string, unnamed types.Type) {
	t = types.Unalias(t)
	if isRaw(t) {
		return "JSON", "encoding/json.RawMessage", nil
	}
	switch u := t.(type) {
	case *types.Named:
		name = u.Obj().Name()
		var args []string
		for arg := range u.TypeArgs().Types() {
			argName, argIdentity, unnamed := typeName(arg)
			if unnamed != nil {
				return "", "", unnamed
			}
			name += title(argName)
			args = append(args, argIdentity)
		}
		identity = name
		if pkg := u.Obj().Pkg(); pkg != nil {
			identity = pkg.Path() + "." + name
		}
		if len(args) > 0 {
			identity += "[" + strings.Join(args, ",") + "]"
		}
		return name, identity, nil
	case *types.Basic:
		name = types.Typ[u.Kind()].Name()
		return title(name), name, nil
	case *types.Pointer:
		name, identity, unnamed = typeName(u.Elem())
		return name + "OrNull", "*" + identity, unnamed
	case *types.Slice:
		if isBytes(u) {
			return "Bytes", "[]uint8", nil
		}
		name, identity, unnamed = typeName(u.Elem())
		return name + "List", "[]" + identity, unnamed
	case *types.Array:
		name, identity, unnamed = typeName(u.Elem())
		return fmt.Sprintf("%sArray%d", name, u.Len()), fmt.Sprintf("[%d]%s", u.Len(), identity), unnamed
	case *types.Map:
		key, keyIdentity, unnamed := typeName(u.Key())
		if unnamed != nil {
			return "", "", unnamed
		}
		name, identity, unnamed = typeName(u.Elem())
		if name += "Map"; keyIdentity != "string" {
			name += "By" + title(key)
		}
		return name, "map[" + keyIdentity + "]" + identity, unnamed
	}
	return "", "", t
}

// recursive reports whether the named type n can contain itself on the wire.
func (s *scanState) recursive(n *types.Named) bool {
	known, ok := s.recursion[n]
	if !ok {
		_, identity, _ := typeName(n)
		known = reaches(n.Underlying(), identity, map[string]bool{})
		s.recursion[n] = known
	}
	return known
}

// reaches reports whether t contains the named type with the identity target. seen has the named
// types that it already checked, so it visits each type once.
func reaches(t types.Type, target string, seen map[string]bool) bool {
	t = types.Unalias(t)
	if n, ok := t.(*types.Named); ok {
		_, identity, _ := typeName(n)
		if identity == target {
			return true
		}
		if seen[identity] || exact(n, "time", "Time") || isRaw(n) || codecOf(n) != kindCodec {
			return false
		}
		seen[identity] = true
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			// An embedded struct without a source tag adds its fields to this struct.
			name, _, err := tags(u.Tag(i), true)
			f := u.Field(i)
			if (name != "" && f.Exported() || f.Embedded() && err == errNoSource) && reaches(f.Type(), target, seen) {
				return true
			}
		}
	case interface{ Elem() types.Type }: // A pointer, slice, array or map. A key cannot contain a model.
		return reaches(u.Elem(), target, seen)
	}
	return false
}
