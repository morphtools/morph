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
		if c := codecOf(obj.Type()); c != kindCodec {
			s.report(s.at(ts.Pos()), "MORPH202", fmt.Sprintf("%s has morph:enum and its own %s methods, which can send other values than its constants.", obj.Name(), c), "Remove the methods, or remove morph:enum to use the type as text.")
			continue
		}
		if len(values) == 0 {
			s.report(s.at(ts.Pos()), "MORPH202", "Empty enum "+obj.Name()+".", "Declare typed string constants in this package.")
		}
		s.enums[obj] = slices.Sorted(maps.Keys(values))
	}
}

// readDefinitions records the types that d defines with the name of another type, such as
// type Meta json.RawMessage. go/types keeps only the underlying type.
func (s *scanState) readDefinitions(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		ts := spec.(*ast.TypeSpec)
		id, _ := ts.Type.(*ast.Ident)
		if sel, ok := ts.Type.(*ast.SelectorExpr); ok {
			id = sel.Sel
		}
		if from, ok := s.info.Uses[id].(*types.TypeName); ok {
			s.definitions[s.info.Defs[ts.Name].(*types.TypeName)] = from.Type()
		}
	}
}

// readDocs records the comments of the types and struct fields in f by the position of the declared
// name. It is the position of their go/types object, also for a field of a generic instance.
func (s *scanState) readDocs(f *ast.File) {
	record := func(name *ast.Ident, groups ...*ast.CommentGroup) {
		for _, group := range groups {
			if _, text := directives(group); text != "" {
				s.docs[name.Pos()] = text
				return
			}
		}
	}
	ast.Inspect(f, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.GenDecl:
			for _, spec := range n.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				switch {
				case !ok:
				case n.Lparen.IsValid():
					record(ts.Name, ts.Doc)
				default:
					record(ts.Name, ts.Doc, n.Doc)
				}
			}
		case *ast.StructType:
			for _, field := range n.Fields.List {
				names := field.Names
				if len(names) == 0 {
					names = []*ast.Ident{embeddedName(field.Type)}
				}
				for _, name := range names {
					record(name, field.Doc, field.Comment)
				}
			}
		}
		return true
	})
}

// embeddedName returns the identifier that names an embedded field of the type e.
func embeddedName(e ast.Expr) *ast.Ident {
	switch e := e.(type) {
	case *ast.StarExpr:
		return embeddedName(e.X)
	case *ast.IndexExpr:
		return embeddedName(e.X)
	case *ast.IndexListExpr:
		return embeddedName(e.X)
	case *ast.SelectorExpr:
		return e.Sel
	}
	return e.(*ast.Ident) // The type check passed, so nothing else is possible.
}

// catchAll returns the contract type of a []string path field.
func catchAll() contract.Type {
	return contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
}

type fieldOptions struct {
	input            bool // The operation input itself.
	item             bool // An item of a query list.
	source, codec    string
	quoted, optional bool
}

// walk reads the model of one operation input or output.
type walk struct {
	*scanState
	input bool // The server reads the value. Otherwise it writes it.
	// expanded has the identities of the recursive types that already have their definition in this
	// input or output. Their other occurrences are a Ref.
	expanded map[string]bool
}

const (
	pathTypes  = "Use string, an enum, int, int64, uint or uint64, or a type with an UnmarshalText method such as uuid.UUID."
	queryTypes = "Use a supported scalar, or a slice of one, such as []string. Other types need a JSON field."
	keyTypes   = "Use a string, an enum, an integer or a text type such as uuid.UUID as the key."
	rawFix     = "Use a concrete type, or json.RawMessage for JSON that Morph does not check."
)

// rootModel returns the model of an operation input or output.
func (s *scanState) rootModel(t types.Type, pos token.Pos, path string, input bool) contract.Type {
	w := &walk{scanState: s, input: input, expanded: map[string]bool{}}
	return w.model(t, pos, path, fieldOptions{input: input})
}

func (w *walk) model(t types.Type, pos token.Pos, path string, opt fieldOptions) contract.Type {
	var m contract.Type
	fail := func(reason, fix string) contract.Type {
		w.reportModel(w.at(pos), "MORPH201", path, ": "+reason, fix)
		return contract.Type{}
	}
	urlField := opt.source == "path" || opt.source == "query"
	inURL := urlField || opt.item
	t = types.Unalias(t)
	p, pointer := t.(*types.Pointer)
	if pointer {
		if opt.source == "path" {
			return fail("pointer not permitted here.", "Use a non-pointer value.")
		}
		t = types.Unalias(p.Elem())
		m.Nullable = !opt.optional
	}
	if types.IsInterface(t) {
		fix := rawFix
		if inURL {
			fix = "Use a supported scalar, such as string."
		}
		return fail("interface type "+label(t)+" has no TypeScript type.", fix)
	}

	c := codecOf(t)
	if inURL {
		c = kindCodec
		if readsText(t) {
			c = textCodec
		}
	}
	raw := isRaw(t)
	// Text and JSON codecs hide the Go kind: net.IP is a slice, but one string on the wire.
	_, slice := t.Underlying().(*types.Slice)
	slice = slice && c == kindCodec
	_, dict := t.Underlying().(*types.Map)
	dict = dict && c == kindCodec

	if opt.source == "path" && slice {
		// A catch-all segment. The URL always has the list, so it is not nullable.
		if !types.Identical(t, types.NewSlice(types.Typ[types.String])) {
			return fail("invalid catch-all path type.", "Use []string.")
		}
		return catchAll()
	}
	if pointer {
		if raw {
			return fail("pointer to json.RawMessage.", "Use json.RawMessage without the pointer. It already holds a JSON null.")
		}
		if slice || dict {
			// A nil slice or map already means that the value was not sent.
			kind, example, wire := "slice", "[]string", "[]"
			if dict {
				kind, example, wire = "map", "map[string]string", "{}"
			}
			fix := "Use the " + kind + " without the pointer. Morph sends a nil " + kind + " as " + wire + "."
			switch {
			case opt.source == "query" && slice:
				fix = "Use the slice without the pointer. A query list is always optional."
			case opt.source == "json":
				fix = fmt.Sprintf("Use the %s without the pointer. For an optional JSON %s, add omitzero, such as %s with json:\"tags,omitzero\".", kind, map[bool]string{false: "list", true: "map"}[dict], example)
			}
			return fail("pointer to "+kind+".", fix)
		}
		if _, ok := t.(*types.Pointer); ok {
			return fail("pointer to pointer.", "Use a single pointer, such as *string.")
		}
	} else if opt.optional && !slice && !dict {
		return fail("omitempty and omitzero require a pointer, a slice or a map.", "Use a single pointer such as *string, a slice such as []string, a map such as map[string]string, or remove the option.")
	}

	switch {
	case exact(t, "time", "Time"):
		m.Kind = "time"
	case raw:
		m.Kind = "json"
	case exact(t, "encoding/json", "Number"):
		fix := `Use float64, an integer type such as int64, or int64 with the string option for values beyond 2^53-1, such as json:"id,string".`
		if inURL {
			fix = `Use string for text, int64 for safe integers, or int64 with morph:"bigint" for the full range.`
		}
		return fail("json.Number has no exact TypeScript type.", fix)
	default:
		if n, ok := t.(*types.Named); ok {
			// A type with a codec is a string in TypeScript, so it needs no name.
			if reason, fix := w.name(&m, n); reason != "" && c == kindCodec {
				return fail(reason, fix)
			}
		}
	}
	if c != kindCodec {
		if opt.input {
			return fail(fmt.Sprintf("the operation input has its own or promoted %s methods.", c), "Remove the methods, or give an embedded type that has them a field name. Morph reads the fields of the input itself.")
		}
		if reason, fix := w.codecProblem(t, c, pointer, false); reason != "" {
			return fail(reason, fix)
		}
		if c == jsonCodec && opt.codec != "string" {
			reason := label(t) + " has its own JSON methods, so Morph cannot tell what it sends."
			if opt.source == "json" {
				return fail(reason, `Add morph:"string" if the type writes a JSON string. Otherwise use string or a struct without JSON methods.`)
			}
			return fail(reason, "Use string or a struct without JSON methods. If the type writes a JSON string, use a struct with a field such as "+taggedField("string", label(t))+".")
		}
		m.Kind = "string"
	}
	basic, _ := t.Underlying().(*types.Basic)
	if m.Kind == "" {
		if basic != nil {
			if m.Kind = basicKind(basic); m.Kind == "" {
				fix := "Use string, bool, an integer type other than uintptr, float32 or float64."
				if opt.source == "path" {
					fix = pathTypes
				}
				return fail("unsupported scalar "+basic.Name()+".", fix)
			}
		} else {
			switch u := t.Underlying().(type) {
			case *types.Struct:
				m.Kind = "struct"
			case *types.Slice:
				m.Kind = "slice"
				if isBytes(t) {
					if w.losesRaw(t) {
						return fail(label(t)+" is defined from json.RawMessage but does not have its methods, so encoding/json sends base64.", "Use json.RawMessage, or an alias such as type "+label(t)+" = json.RawMessage.")
					}
					m.Kind = "bytes"
				} else if types.Identical(u.Elem().Underlying(), types.Typ[types.Uint8]) {
					return fail("slice of the byte type "+label(u.Elem())+".", "Use []byte for binary data, or a slice of a wider integer such as []uint16 for a list of numbers.")
				}
			case *types.Array:
				if u.Len() > 32 {
					return fail("array exceeds 32 entries.", "Use a slice or a shorter array.")
				}
				m.Kind = "array"
			case *types.Map:
				m.Kind = "map"
			default:
				return fail("unsupported type "+label(t)+".", "Use a supported scalar, struct, slice, array or map.")
			}
		}
	}

	wide := m.Kind == "int64" || m.Kind == "uint64"
	items := m.Kind == "slice" || m.Kind == "array" || m.Kind == "map"
	switch {
	case opt.source == "path" && !wide && m.Kind != "string" && m.Kind != "enum":
		return fail("invalid path type.", pathTypes)
	case opt.source == "query" && m.Kind == "slice":
		// A query list repeats its key once per item, so each item is one scalar value.
		if !urlScalar(t.Underlying().(*types.Slice).Elem()) {
			return fail("invalid query list item type.", "Use a slice of a supported scalar, such as []string or []int64.")
		}
	case opt.source == "query" && !urlScalar(t):
		return fail("invalid query type.", queryTypes)
	}
	// Tags never reach elements, so suggest a shape the user can tag.
	if opt.quoted && items {
		return fail("the JSON string option does not apply to elements.", "Remove the option to send the elements as JSON numbers, or use struct elements with a field such as Value int64 `json:\"value,string\"` for values beyond 2^53-1.")
	}
	if items && codecElements(opt.codec, t) {
		if urlField {
			return fail("conversion "+opt.codec+" does not apply to elements.", "Remove the tag. For items above 2^53-1, use []string with decimal text.")
		}
		return fail("conversion "+opt.codec+" does not apply to elements.", "Remove the tag, or use struct elements with a field such as "+taggedField(opt.codec, label(element(t)))+".")
	}

	w.expand(&m, t, pos, path, opt)

	// Wide integers must be safe unless JSON uses the string option or a URL field uses bigint.
	if opt.quoted && !wide {
		return fail("unexpected JSON string option.", "Use the string option only for int, int64, uint and uint64.")
	}
	m.Text = wide && (opt.quoted || urlField && opt.codec == "bigint")
	switch opt.codec {
	case "":
	case "bigint":
		if wide && !m.Text {
			return fail(`morph:"bigint" requires the JSON string option.`, `Add the string option, such as json:"id,string" morph:"bigint", or remove the tag to send a JSON number.`)
		}
		if !wide {
			fix := `Remove the tag, or change the field type to int64 or uint64 with the JSON string option, such as json:"id,string".`
			if urlField {
				fix = "Remove the tag, or change the field type to int64 or uint64."
			}
			return fail(`morph:"bigint" applies only to an int, int64, uint or uint64 field.`, fix)
		}
	case "date":
		if m.Kind != "time" {
			return fail(`morph:"date" applies only to a time.Time JSON field.`, "Remove the tag, or change the field type to time.Time.")
		}
	case "base64":
		if m.Kind != "bytes" {
			return fail(`morph:"base64" applies only to a []byte JSON field.`, "Remove the tag, or change the field type to []byte.")
		}
	case "string":
		if c != jsonCodec {
			fix := "Remove the tag."
			switch {
			case c == textCodec:
				fix = "Remove the tag. Morph already sends " + label(t) + " as a string."
			case wide && opt.source == "json":
				fix = `Remove the tag. To send the integer as a string, use the JSON string option, such as json:"id,string".`
			}
			return fail(`morph:"string" applies only to a JSON field with a type that has its own JSON methods.`, fix)
		}
		return m // A plain string for TypeScript.
	default:
		return fail("unknown conversion "+opt.codec+".", `Use morph:"bigint", morph:"date", morph:"base64" or morph:"string".`)
	}
	m.Codec = opt.codec
	return m
}

// name sets the name, the comment and the enum values of a named type, or returns why Morph cannot name it.
func (w *walk) name(m *contract.Type, n *types.Named) (reason, fix string) {
	name, identity, unnamed := typeName(n)
	if unnamed != nil {
		if types.IsInterface(unnamed) {
			return "interface type " + label(unnamed) + " has no TypeScript type.", rawFix
		}
		return "a type argument of " + n.Obj().Name() + " has no name.", "Declare a named type for " + label(unnamed) + " and use it as the type argument."
	}
	m.Name, m.Identity, m.Doc = name, identity, w.docs[n.Obj().Pos()]
	if n.Obj().Pos().IsValid() {
		m.Declaration = w.at(n.Obj().Pos())
	}
	if values, ok := w.enums[n.Obj()]; ok {
		m.Kind = "enum"
		m.Values = values
	}
	return "", ""
}

// expand adds the fields, or the key and the elements, of a struct or a collection. A recursive type
// that already has its definition stays a Ref.
func (w *walk) expand(m *contract.Type, t types.Type, pos token.Pos, path string, opt fieldOptions) {
	if n, ok := t.(*types.Named); ok && !slices.Contains([]string{"string", "json", "time"}, m.Kind) && w.recursive(n) {
		if w.expanded[m.Identity] {
			m.Ref = true
			return
		}
		w.expanded[m.Identity] = true
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		if m.Kind == "struct" {
			m.Fields = w.fields(u, path, opt.input, map[string]wireField{})
		}
	case *types.Slice:
		// A list is never null: Morph sends a nil slice as [], and leaves out a nil optional list.
		if m.Kind == "slice" {
			elem := w.model(u.Elem(), pos, path+"[]", fieldOptions{item: opt.source == "query"})
			m.Elem = &elem
		}
	case *types.Array:
		if m.Kind == "array" {
			m.Length = int(u.Len())
			elem := w.model(u.Elem(), pos, path+"[]", fieldOptions{})
			m.Elem = &elem
		}
	case *types.Map:
		// A map is never null either.
		if m.Kind == "map" {
			key := w.key(u.Key(), pos, path+"[key]")
			elem := w.model(u.Elem(), pos, path+"[]", fieldOptions{})
			m.Key, m.Elem = &key, &elem
		}
	}
}

// key returns the model of a map key. encoding/json uses the text methods of a key, and never its
// JSON methods. It writes a key of string kind without MarshalText, but reads it with UnmarshalText.
func (w *walk) key(t types.Type, pos token.Pos, path string) contract.Type {
	var m contract.Type
	fail := func(reason, fix string) contract.Type {
		w.reportModel(w.at(pos), "MORPH201", path, ": "+reason, fix)
		return contract.Type{}
	}
	t = types.Unalias(t)
	basic, _ := t.Underlying().(*types.Basic)
	hasText := slices.ContainsFunc(codecMethods, func(method codecMethod) bool {
		_, ok := method.on(t)
		return ok && method.codec == textCodec
	})
	switch {
	case types.IsInterface(t) || isPointer(t) || exact(t, "time", "Time") || exact(t, "encoding/json", "Number") || hasText && codecOf(t) == jsonCodec:
		return fail("invalid map key type "+label(t)+".", keyTypes)
	case hasText && basic != nil && basic.Kind() == types.String:
		return fail("encoding/json writes the map key "+label(t)+" without its text methods but reads it with them.", "Use string or a named string type without text methods as the key.")
	case hasText:
		if reason, fix := w.codecProblem(t, textCodec, false, true); reason != "" {
			return fail(reason, fix)
		}
		m.Kind = "string"
	}
	if n, ok := t.(*types.Named); ok {
		if reason, fix := w.name(&m, n); reason != "" && !hasText {
			return fail(reason, fix)
		}
	}
	if m.Kind == "" && basic != nil && basic.Info()&(types.IsString|types.IsInteger) != 0 {
		m.Kind = basicKind(basic)
	}
	if m.Kind == "" {
		return fail("invalid map key type "+label(t)+".", keyTypes)
	}
	return m
}

// basicKind returns the contract kind of a scalar, or nothing for an unsupported one.
func basicKind(b *types.Basic) string {
	switch b.Kind() {
	case types.String, types.Bool, types.Int8, types.Int16, types.Int32, types.Int64, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Float32, types.Float64:
		return types.Typ[b.Kind()].Name()
	case types.Int:
		return "int64" // int and uint have the same wire form as their 64-bit types.
	case types.Uint:
		return "uint64"
	}
	return ""
}

// urlScalar reports whether a query parameter can hold one value of t.
func urlScalar(t types.Type) bool {
	_, basic := t.Underlying().(*types.Basic)
	return basic || readsText(t) && !isPointer(t)
}

// taggedField returns an example of a struct field with a morph tag.
func taggedField(codec, typ string) string {
	option := ""
	switch codec {
	case "bigint":
		typ, option = "int64", ",string"
	case "date":
		typ = "time.Time"
	case "base64":
		typ = "[]byte"
	}
	return fmt.Sprintf("Value %s `json:\"value%s\" morph:%q`", typ, option, codec)
}

// element returns the type of the elements of a slice, array or map, without a pointer.
func element(t types.Type) types.Type {
	elem := t.Underlying().(interface{ Elem() types.Type }).Elem()
	if p, ok := types.Unalias(elem).(*types.Pointer); ok {
		elem = p.Elem()
	}
	return elem
}

// codecElements reports whether the elements of the slice, array or map t have the type that the
// conversion needs, so only the missing element tag is wrong.
func codecElements(codec string, t types.Type) bool {
	elem := element(t)
	switch codec {
	case "date":
		return exact(elem, "time", "Time")
	case "base64":
		return codecOf(elem) == kindCodec && isBytes(elem) && !isRaw(elem)
	case "string":
		return codecOf(elem) == jsonCodec
	}
	b, ok := elem.Underlying().(*types.Basic)
	return codec == "bigint" && ok && slices.Contains([]types.BasicKind{types.Int, types.Int64, types.Uint, types.Uint64}, b.Kind())
}

// wireField is the first field with a wire name and the struct that declares it.
type wireField struct {
	contract.Location
	owner *types.Struct
}

// fields returns the wire fields of a struct in declaration order, with the fields of an embedded
// struct in its place. seen has the wire names of the outer object.
func (w *walk) fields(st *types.Struct, path string, input bool, seen map[string]wireField) []contract.Field {
	var fields []contract.Field
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		loc := w.at(f.Pos())
		fieldPath := path + "." + f.Name()
		name, opt, err := tags(st.Tag(i), input)
		if f.Embedded() && (err != nil || name != "") {
			untagged := err == errNoSource && opt.codec == ""
			if problem, fix := w.embedProblem(f, untagged, input); problem != "" {
				w.reportModel(loc, "MORPH203", fieldPath, problem, fix)
				continue
			}
			if untagged {
				if f.Type() == w.pathParams {
					fields = append(fields, w.pathFields(st, loc, fieldPath, seen)...)
				} else {
					fields = append(fields, w.fields(f.Type().Underlying().(*types.Struct), fieldPath, input, seen)...)
				}
				continue
			}
		}
		if !f.Exported() {
			continue
		}
		if err != nil {
			fix := "Use one explicit wire name and supported tag options. Use a pointer with omitempty for optional JSON fields."
			if e, ok := err.(interface{ fix() string }); ok {
				fix = e.fix()
			} else if f.Embedded() && err == errEmptyName {
				fix = "Remove the tag. Without one, the fields of an embedded struct go into the outer object."
			}
			w.reportModel(loc, "MORPH203", fieldPath, ": "+err.Error(), fix)
			continue
		}
		if name == "" {
			continue
		}
		if first, ok := seen[name]; ok {
			fix := "Choose a unique wire name."
			if first.owner != st {
				fix = "Choose a unique wire name. Go drops one or both of the fields when an embedded struct repeats a name."
			}
			w.reportModel(loc, "MORPH203", fieldPath, fmt.Sprintf(" duplicates %q at %s:%d:%d.", name, first.Source, first.Line, first.Column), fix)
			continue
		}
		seen[name] = wireField{loc, st}
		if opt.source == "query" {
			// A pointer or a list makes a query field optional. A slice with UnmarshalText is one value.
			_, pointer := types.Unalias(f.Type()).(*types.Pointer)
			_, list := f.Type().Underlying().(*types.Slice)
			opt.optional = pointer || list && !readsText(f.Type())
		}
		model := w.model(f.Type(), f.Pos(), fieldPath, opt)
		fields = append(fields, contract.Field{Name: name, Source: opt.source, Optional: opt.optional, Type: model, Doc: w.docs[f.Pos()]})
	}
	return fields
}

// pathFields returns the fields of the generated PathParams that the input struct st embeds.
func (w *walk) pathFields(st *types.Struct, loc contract.Location, path string, seen map[string]wireField) []contract.Field {
	var fields []contract.Field
	params := w.pathParams.Underlying().(*types.Struct)
	for i := range params.NumFields() {
		p := params.Field(i)
		name, _, _ := tags(params.Tag(i), true)
		if _, exists := seen[name]; exists || shadowsPath(st, p.Name()) {
			w.reportModel(loc, "MORPH203", path, " conflicts with "+name+".", "Rename the conflicting input field.")
			continue
		}
		seen[name] = wireField{loc, st}
		typ := contract.Type{Kind: "string"}
		if _, ok := p.Type().(*types.Slice); ok {
			typ = catchAll()
		}
		fields = append(fields, contract.Field{Name: name, Source: "path", Type: typ})
	}
	return fields
}

// embedProblem explains why Morph cannot use an embedded field, or returns no problem. An untagged
// struct adds its fields to the outer object, and any other type needs a wire name.
func (w *walk) embedProblem(f *types.Var, untagged, input bool) (problem, fix string) {
	named := fmt.Sprintf("Give the field a name, such as %s %s `json:%q`.", title(f.Name()), label(f.Type()), strings.ToLower(f.Name()))
	_, structure := f.Type().Underlying().(*types.Struct)
	switch {
	case w.pathParams != nil && f.Type() == w.pathParams && !(input && untagged):
		return " embeds PathParams outside the fields of an operation input.", "Embed PathParams without a tag in the input, or write the fields in the struct."
	case isPointer(f.Type()):
		return " is an embedded pointer.", "Embed the struct by value. For an optional object, give the field a name, such as " + title(f.Name()) + " " + label(f.Type()) + " `json:\"" + strings.ToLower(f.Name()) + ",omitempty\"`."
	case !untagged && !f.Exported():
		return " is an embedded field with a tag, but its type is not exported.", named + " Without the tag, the fields of an embedded struct go into the outer object."
	case !untagged:
		return "", ""
	case !structure:
		return " is embedded but is not a struct.", named
	case exact(f.Type(), "time", "Time") || codecOf(f.Type()) != kindCodec:
		return " is embedded but has its own JSON or text methods.", named
	}
	return "", ""
}

func isPointer(t types.Type) bool {
	_, ok := types.Unalias(t).(*types.Pointer)
	return ok
}

func shadowsPath(st *types.Struct, name string) bool {
	for f := range st.Fields() {
		if f.Name() == name {
			return true
		}
	}
	return false
}
