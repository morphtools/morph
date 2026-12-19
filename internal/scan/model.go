package scan

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

func (s *scanState) readEnums(pkg *types.Package, d *ast.GenDecl) {
	ds, _ := directives(d.Doc)
	for _, spec := range d.Specs {
		ts := spec.(*ast.TypeSpec)
		local, _ := directives(ts.Doc)
		all := slices.Concat(ds, local)
		if len(all) == 0 {
			continue
		}
		obj := s.info.Defs[ts.Name].(*types.TypeName)
		if d.Lparen.IsValid() || len(all) != 1 || all[0] != "enum" || obj.IsAlias() || !types.Identical(obj.Type().Underlying(), types.Typ[types.String]) {
			message := "Invalid Morph type directive."
			if len(all) == 1 && all[0] == "enum" {
				message = obj.Name() + " must be a standalone named string type to use morph:enum."
			}
			s.report(s.at(ts.Pos()), "MORPH202", message, "Put // morph:enum on a standalone named string declaration.")
			continue
		}
		values := map[string]bool{}
		for _, name := range pkg.Scope().Names() {
			c, ok := pkg.Scope().Lookup(name).(*types.Const)
			if ok && types.Identical(c.Type(), obj.Type()) {
				values[constant.StringVal(c.Val())] = true
			}
		}
		if len(values) == 0 {
			s.report(s.at(ts.Pos()), "MORPH202", "Empty enum "+obj.Name()+".", "Declare typed string constants in this package.")
		}
		s.enums[obj] = slices.Sorted(maps.Keys(values))
	}
}

// catchAll returns the contract type of a []string path field.
func catchAll() contract.Type {
	return contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
}

type fieldOptions struct {
	input, result    bool
	source, codec    string
	quoted, optional bool
}

func customCodec(t types.Type) bool {
	for _, name := range []string{"MarshalJSON", "UnmarshalJSON", "MarshalText", "UnmarshalText"} {
		obj, _, _ := types.LookupFieldOrMethod(t, true, nil, name)
		fn, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		sig := fn.Signature()
		in, out := sig.Params(), sig.Results()
		buf := types.NewSlice(types.Typ[types.Byte])
		if strings.HasPrefix(name, "Marshal") {
			if in.Len() == 0 && out.Len() == 2 && types.Identical(out.At(0).Type(), buf) && isError(out.At(1).Type()) {
				return true
			}
		} else if !sig.Variadic() && in.Len() == 1 && out.Len() == 1 && types.Identical(in.At(0).Type(), buf) && isError(out.At(0).Type()) {
			return true
		}
	}
	return false
}

func (s *scanState) model(t types.Type, pos token.Pos, path string, opt fieldOptions, stack map[types.Type]bool) contract.Type {
	var m contract.Type
	fail := func(reason, fix string) contract.Type {
		s.reportModel(s.at(pos), "MORPH201", path, ": "+reason, fix)
		return contract.Type{}
	}
	t = types.Unalias(t)
	if _, ok := t.Underlying().(*types.Slice); ok && opt.source == "path" {
		// A catch-all segment. The URL always has the list, so it is not nullable.
		if !types.Identical(t, types.NewSlice(types.Typ[types.String])) {
			return fail("invalid catch-all path type.", "Use []string.")
		}
		return catchAll()
	}
	if p, ok := t.(*types.Pointer); ok {
		if opt.result || opt.source == "path" {
			return fail("pointer not permitted here.", "Use a non-pointer value.")
		}
		t = types.Unalias(p.Elem())
		m.Nullable = !opt.optional
		if _, ok := t.Underlying().(*types.Slice); ok {
			// A nil slice already means that the list was not sent.
			fix := `Use the slice without the pointer. For an optional JSON list, add omitzero, such as []string with json:"tags,omitzero".`
			if opt.source == "query" {
				fix = "Use the slice without the pointer. A query list is always optional."
			}
			return fail("pointer to slice.", fix)
		}
	} else if _, list := t.Underlying().(*types.Slice); opt.optional && !list {
		return fail("omitempty and omitzero require a pointer or a slice.", "Use a single pointer such as *string, a slice such as []string, or remove the option.")
	}
	if stack[t] {
		return fail("recursive model.", "Replace the recursive field with a scalar ID.")
	}
	stack[t] = true
	defer delete(stack, t)

	urlField := opt.source == "path" || opt.source == "query"
	if exact(t, "time", "Time") {
		m.Kind = "time"
	} else if exact(t, "encoding/json", "Number") {
		fix := `Use float64, an integer type such as int64, or int64 with the string option for values beyond 2^53-1, such as json:"id,string".`
		if urlField {
			fix = `Use string for text, int64 for safe integers, or int64 with morph:"bigint" for the full range.`
		}
		return fail("json.Number has no exact TypeScript type.", fix)
	} else {
		if customCodec(t) {
			return fail("custom JSON or text codec.", "Use the default wire encoding.")
		}
		if n, ok := t.(*types.Named); ok {
			if n.TypeArgs().Len() != 0 {
				return fail("generic model.", "Use a concrete non-generic model.")
			}
			if pkg := n.Obj().Pkg(); pkg != nil {
				m.Name = n.Obj().Name()
				m.Identity = pkg.Path() + "." + m.Name
				if n.Obj().Pos().IsValid() {
					m.Declaration = s.at(n.Obj().Pos())
				}
			}
			if values, ok := s.enums[n.Obj()]; ok {
				m.Kind = "enum"
				m.Values = values
			}
		}
		switch u := t.Underlying().(type) {
		case *types.Basic:
			switch u.Kind() {
			case types.String, types.Bool, types.Int8, types.Int16, types.Int32, types.Int64, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Float32, types.Float64:
				if m.Kind == "" {
					m.Kind = types.Typ[u.Kind()].Name()
				}
			case types.Int:
				m.Kind = "int64" // int and uint have the same wire form as their 64-bit types.
			case types.Uint:
				m.Kind = "uint64"
			default:
				fix := "Use string, bool, an integer type other than uintptr, float32 or float64."
				if opt.source == "path" {
					fix = "Use string, an enum, int, int64, uint or uint64."
				}
				return fail("unsupported scalar "+u.Name()+".", fix)
			}
		case *types.Struct:
			m.Kind = "struct"
			m.Fields = s.fields(u, path, opt.input, stack)
		case *types.Slice:
			if types.Identical(u.Elem().Underlying(), types.Typ[types.Uint8]) {
				return fail("byte slices encode as base64.", "Use a string or a fixed byte array.")
			}
			// A list is never null: Morph sends a nil slice as [], and leaves out a nil optional list.
			m.Kind = "slice"
			elem := s.model(u.Elem(), pos, path+"[]", fieldOptions{}, stack)
			m.Elem = &elem
		case *types.Array:
			if u.Len() > 32 {
				return fail("array exceeds 32 entries.", "Use a slice or a shorter array.")
			}
			m.Kind = "array"
			m.Length = int(u.Len())
			elem := s.model(u.Elem(), pos, path+"[]", fieldOptions{}, stack)
			m.Elem = &elem
		default:
			return fail("unsupported type "+t.String()+".", "Use a supported scalar, struct, slice or array.")
		}
	}
	// Wide integers must be safe unless JSON uses the string option or a URL field uses bigint.
	wide := m.Kind == "int64" || m.Kind == "uint64"
	if urlField {
		if opt.source == "path" && !wide && m.Kind != "string" && m.Kind != "enum" {
			return fail("invalid path type.", "Use string, an enum, int, int64, uint or uint64.")
		}
		if m.Kind == "slice" {
			// A query list repeats its key once per item, so each item is one scalar value.
			if e := m.Elem; e.Kind != "" && (e.Nullable || e.Kind == "time" || e.Kind == "struct" || e.Kind == "slice" || e.Kind == "array") {
				return fail("invalid query list item type.", "Use a slice of a supported scalar, such as []string or []int64.")
			}
		} else if m.Kind == "time" || m.Kind == "struct" || m.Kind == "array" {
			return fail("invalid query type.", "Use a supported scalar, or a slice of one, such as []string.")
		}
		m.Text = wide && opt.codec == "bigint"
	} else if opt.quoted {
		if m.Kind == "slice" || m.Kind == "array" {
			// Tags never reach elements, so suggest a shape the user can tag.
			return fail("the JSON string option does not apply to elements.", "Remove the option to send the elements as JSON numbers, or use struct elements with a field such as Value int64 `json:\"value,string\"` for values beyond 2^53-1.")
		}
		if !wide {
			return fail("unexpected JSON string option.", "Use the string option only for int, int64, uint and uint64.")
		}
		m.Text = true
	}
	if opt.codec != "" && (m.Kind == "slice" || m.Kind == "array") && codecElements(opt.codec, t) {
		if urlField {
			return fail("conversion "+opt.codec+" does not apply to elements.", "Remove the tag. For items above 2^53-1, use []string with decimal text.")
		}
		example := "Value int64 `json:\"value,string\" morph:\"bigint\"`"
		if opt.codec == "date" {
			example = "Value time.Time `json:\"value\" morph:\"date\"`"
		}
		return fail("conversion "+opt.codec+" does not apply to elements.", "Remove the tag, or use struct elements with a field such as "+example+".")
	}
	if opt.codec != "" && !(opt.codec == "bigint" && m.Text || opt.codec == "date" && m.Kind == "time" && opt.source == "json") {
		switch {
		case opt.codec == "date":
			return fail(`morph:"date" applies only to a time.Time JSON field.`, "Remove the tag, or change the field type to time.Time.")
		case opt.codec == "bigint" && wide:
			return fail(`morph:"bigint" requires the JSON string option.`, `Add the string option, such as json:"id,string" morph:"bigint", or remove the tag to send a JSON number.`)
		case opt.codec == "bigint":
			fix := `Remove the tag, or change the field type to int64 or uint64 with the JSON string option, such as json:"id,string".`
			if urlField {
				fix = "Remove the tag, or change the field type to int64 or uint64."
			}
			return fail(`morph:"bigint" applies only to an int, int64, uint or uint64 field.`, fix)
		}
		return fail("unknown conversion "+opt.codec+".", `Use morph:"bigint" or morph:"date".`)
	}
	m.Codec = opt.codec
	return m
}

// codecElements reports whether the elements of the slice or array t have the type that the
// conversion needs, so only the missing element tag is wrong.
func codecElements(codec string, t types.Type) bool {
	var elem types.Type
	switch u := t.Underlying().(type) {
	case *types.Slice:
		elem = u.Elem()
	case *types.Array:
		elem = u.Elem()
	}
	if p, ok := types.Unalias(elem).(*types.Pointer); ok {
		elem = p.Elem()
	}
	if codec == "date" {
		return exact(elem, "time", "Time")
	}
	b, ok := elem.Underlying().(*types.Basic)
	return codec == "bigint" && ok && slices.Contains([]types.BasicKind{types.Int, types.Int64, types.Uint, types.Uint64}, b.Kind())
}

func (s *scanState) fields(st *types.Struct, path string, input bool, stack map[types.Type]bool) []contract.Field {
	var fields []contract.Field
	seen := map[string]contract.Location{}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		loc := s.at(f.Pos())
		fieldPath := path + "." + f.Name()
		if f.Embedded() {
			if input && f.Type() == s.pathParams && st.Tag(i) == "" {
				params := f.Type().Underlying().(*types.Struct)
				for j := range params.NumFields() {
					p := params.Field(j)
					name, _, _ := tags(params.Tag(j), true)
					if _, exists := seen[name]; exists || shadowsPath(st, p.Name()) {
						s.reportModel(loc, "MORPH203", fieldPath, " conflicts with "+name+".", "Rename the conflicting input field.")
						continue
					}
					seen[name] = loc
					typ := contract.Type{Kind: "string"}
					if _, ok := p.Type().(*types.Slice); ok {
						typ = catchAll()
					}
					fields = append(fields, contract.Field{Name: name, Source: "path", Type: typ})
				}
				continue
			}
			fix := "Write the fields in the struct. An output cannot embed a struct."
			if input {
				fix = "Write the fields in the struct. Only an untagged generated PathParams value can be embedded in an input."
			}
			s.reportModel(loc, "MORPH203", fieldPath, " is embedded.", fix)
			continue
		}
		if !f.Exported() {
			continue
		}
		name, opt, err := tags(st.Tag(i), input)
		if err != nil {
			fix := "Use one explicit wire name and supported tag options. Use a pointer with omitempty for optional JSON fields."
			if e, ok := err.(interface{ fix() string }); ok {
				fix = e.fix()
			}
			s.reportModel(loc, "MORPH203", fieldPath, ": "+err.Error(), fix)
			continue
		}
		if name == "" {
			continue
		}
		if first, ok := seen[name]; ok {
			s.reportModel(loc, "MORPH203", fieldPath, fmt.Sprintf(" duplicates %q at %s:%d:%d.", name, first.Source, first.Line, first.Column), "Choose a unique wire name.")
			continue
		}
		seen[name] = loc
		if opt.source == "query" {
			// A pointer or a list makes a query field optional.
			_, pointer := types.Unalias(f.Type()).(*types.Pointer)
			_, list := f.Type().Underlying().(*types.Slice)
			opt.optional = pointer || list
		}
		model := s.model(f.Type(), f.Pos(), fieldPath, opt, stack)
		fields = append(fields, contract.Field{Name: name, Source: opt.source, Optional: opt.optional, Type: model})
	}
	return fields
}

func shadowsPath(st *types.Struct, name string) bool {
	for f := range st.Fields() {
		if f.Name() == name {
			return true
		}
	}
	return false
}
