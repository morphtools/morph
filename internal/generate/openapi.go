package generate

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"go/doc"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/morphtools/morph/internal/contract"
)

// APIInfo describes the application in an OpenAPI document. Empty fields get a fallback.
type APIInfo struct{ Title, Version, BasePath string }

// The structs list their fields in the order of the document. encoding/json sorts the keys of maps.
type (
	apiDocument struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Title   string `json:"title"`
			Version string `json:"version"`
		} `json:"info"`
		Servers    []apiServer                         `json:"servers"`
		Paths      map[string]map[string]*apiOperation `json:"paths"` // By path and lowercase method.
		Components struct {
			Schemas   map[string]*apiSchema  `json:"schemas"`
			Responses map[string]apiResponse `json:"responses"`
		} `json:"components"`
	}
	apiServer struct {
		URL string `json:"url"`
	}
	apiOperation struct {
		OperationID string                 `json:"operationId"`
		Tags        []string               `json:"tags,omitempty"`
		Summary     string                 `json:"summary,omitempty"`
		Description string                 `json:"description,omitempty"`
		Parameters  []apiParameter         `json:"parameters,omitempty"`
		RequestBody *apiBody               `json:"requestBody,omitempty"`
		Responses   map[string]apiResponse `json:"responses"`
	}
	apiParameter struct {
		Name        string     `json:"name"`
		In          string     `json:"in"`
		Required    bool       `json:"required,omitempty"`
		Description string     `json:"description,omitempty"`
		Schema      *apiSchema `json:"schema"`
	}
	apiBody struct {
		Required bool                `json:"required"`
		Content  map[string]apiMedia `json:"content"`
	}
	apiResponse struct {
		Ref         string              `json:"$ref,omitempty"`
		Description string              `json:"description,omitempty"`
		Content     map[string]apiMedia `json:"content,omitempty"`
	}
	apiMedia struct {
		Schema *apiSchema `json:"schema"`
	}
	apiSchema struct {
		Ref                  string                `json:"$ref,omitempty"`
		AnyOf                []*apiSchema          `json:"anyOf,omitempty"`
		Type                 any                   `json:"type,omitempty"` // A name, or a list with "null".
		Description          string                `json:"description,omitempty"`
		Format               string                `json:"format,omitempty"`
		ContentEncoding      string                `json:"contentEncoding,omitempty"`
		Pattern              string                `json:"pattern,omitempty"`
		Enum                 []string              `json:"enum,omitempty"`
		Minimum              *int64                `json:"minimum,omitempty"`
		Maximum              *int64                `json:"maximum,omitempty"`
		Items                *apiSchema            `json:"items,omitempty"`
		MinItems             *int                  `json:"minItems,omitempty"`
		MaxItems             *int                  `json:"maxItems,omitempty"`
		Properties           map[string]*apiSchema `json:"properties,omitempty"`
		Required             []string              `json:"required,omitempty"`
		PropertyNames        *apiSchema            `json:"propertyNames,omitempty"`
		AdditionalProperties any                   `json:"additionalProperties,omitempty"` // A schema or false.
	}
)

// apiSchemas adds a model to components when a schema first refers to it.
type apiSchemas struct {
	models     models
	components map[string]*apiSchema
}

// OpenAPI returns the document without its ownership field, and a warning for each operation that
// OpenAPI cannot describe. The paths of ops include info.BasePath.
func OpenAPI(ops []contract.Operation, info APIInfo) (doc []byte, warnings []string, diagnostics []contract.Diagnostic) {
	ops = slices.Clone(ops)
	slices.SortFunc(ops, func(a, b contract.Operation) int { return cmp.Compare(a.Name, b.Name) })
	// Also collect the models of the operations left out below, so that each model has the name of
	// its TypeScript type.
	all, diagnostics := collectModels(ops)
	if len(diagnostics) != 0 {
		return nil, nil, diagnostics
	}

	var d apiDocument
	d.OpenAPI = "3.1.0"
	d.Info.Title = cmp.Or(info.Title, "API")
	d.Info.Version = cmp.Or(info.Version, "0.0.0")
	d.Servers = []apiServer{{cmp.Or(info.BasePath, "/")}}
	d.Paths = map[string]map[string]*apiOperation{}
	// MorphError is a reserved model name, so no model has it.
	d.Components.Schemas = map[string]*apiSchema{"MorphError": errorSchema()}
	d.Components.Responses = map[string]apiResponse{
		"MorphError": {Description: "Error", Content: jsonContent(&apiSchema{Ref: "#/components/schemas/MorphError"})},
	}
	schemas := apiSchemas{all, d.Components.Schemas}
	for _, op := range ops {
		if strings.Contains(op.Path, "[...") {
			warnings = append(warnings, fmt.Sprintf("%s %s (%s) is not in the OpenAPI document, because OpenAPI has no standard form for catch-all segments.", op.Method, op.Path, op.Name))
			continue
		}
		route := apiPath(op.Path, info.BasePath)
		if d.Paths[route] == nil {
			d.Paths[route] = map[string]*apiOperation{}
		}
		d.Paths[route][strings.ToLower(op.Method)] = schemas.operation(op)
	}

	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(d); err != nil {
		panic(err) // The document has only strings, numbers, lists and maps with string keys.
	}
	return b.Bytes(), warnings, nil
}

// apiPath returns a Next.js path without the base path, which is the server URL, and with {id} for
// each [id].
func apiPath(path, base string) string {
	segments := strings.Split(strings.TrimPrefix(path, base), "/")
	for i, s := range segments {
		if strings.HasPrefix(s, "[") {
			segments[i] = "{" + strings.Trim(s, "[]") + "}"
		}
	}
	return cmp.Or(strings.Join(segments, "/"), "/")
}

func (s apiSchemas) operation(op contract.Operation) *apiOperation {
	o := &apiOperation{OperationID: op.Name, Summary: summary(op.Doc), Description: op.Doc}
	if i := strings.LastIndexByte(op.Name, '.'); i > 0 {
		o.Tags = []string{op.Name[:i]}
	}
	if op.Input != nil {
		var body []contract.Field
		for _, f := range op.Input.Fields {
			if f.Source == "json" {
				body = append(body, f)
				continue
			}
			o.Parameters = append(o.Parameters, apiParameter{
				Name: f.Name, In: f.Source, Required: !f.Optional, Description: f.Doc, Schema: s.schema(f.Type, true),
			})
		}
		if len(body) > 0 {
			input := *op.Input
			if len(o.Parameters) > 0 {
				// The model also has the parameters, so it does not describe the body.
				input = contract.Type{Kind: "struct", Fields: body}
			}
			o.RequestBody = &apiBody{Required: true, Content: jsonContent(s.schema(input, true))}
		}
	}
	output := jsonContent(s.schema(op.Output, false))
	o.Responses = map[string]apiResponse{
		"200":     {Description: "OK", Content: output},
		"default": {Ref: "#/components/responses/MorphError"},
	}
	if op.Context {
		// ctx.Status allows only these two.
		o.Responses["201"] = apiResponse{Description: "Created", Content: output}
	}
	return o
}

// summary returns the first sentence of a comment. Synopsis returns nothing for a text that starts
// like a copyright notice, and "Authorizes a user." starts with "author", so put a word before it.
func summary(comment string) string {
	const word = "_ "
	if comment == "" {
		return ""
	}
	return strings.TrimPrefix(new(doc.Package).Synopsis(word+comment), word)
}

func jsonContent(s *apiSchema) map[string]apiMedia {
	return map[string]apiMedia{"application/json": {s}}
}

// errorSchema describes the body of each failed response, see writeError in the morph package.
func errorSchema() *apiSchema {
	text := &apiSchema{Type: "string"}
	return &apiSchema{Type: "object", Required: []string{"error"}, Properties: map[string]*apiSchema{
		"error": {
			Type: "object", Required: []string{"code", "message"},
			Properties: map[string]*apiSchema{"code": text, "message": text, "field": text},
		},
	}}
}

// schema refers to a model or describes an inline type. input marks a type that the server reads.
func (s apiSchemas) schema(t contract.Type, input bool) *apiSchema {
	m, ok := s.models[t.Identity]
	if !ok {
		schema := s.definition(t, input)
		if t.Nullable && schema.Type != nil {
			schema.Type = []any{schema.Type, "null"}
		}
		return schema
	}
	name := componentName(m.name)
	if s.components[name] == nil {
		// A recursive model refers to itself, so add it before its fields.
		component := &apiSchema{}
		s.components[name] = component
		*component = *s.definition(m.typ, m.input)
		component.Description = m.typ.Doc
	}
	ref := &apiSchema{Ref: "#/components/schemas/" + name}
	if t.Nullable {
		return &apiSchema{AnyOf: []*apiSchema{ref, {Type: "null"}}}
	}
	return ref
}

// componentName replaces each rune that OpenAPI does not allow in a component name with "-" and its
// code point. Go and TypeScript also allow letters outside ASCII, such as in Café. Two models never
// share a name: a Go identifier has no "-", and the fixed width of six digits tells U+1000 before a
// digit 0 from U+10000.
func componentName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".-_", r)) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "-%06X", r)
		}
	}
	return b.String()
}

// definition describes the JSON of t itself. A conversion such as date changes only the TypeScript
// type, and nullability belongs to each reference, so neither is here.
func (s apiSchemas) definition(t contract.Type, input bool) *apiSchema {
	switch t.Kind {
	case "string":
		return &apiSchema{Type: "string"}
	case "bool":
		return &apiSchema{Type: "boolean"}
	case "time":
		return &apiSchema{Type: "string", Format: "date-time"}
	case "bytes":
		return &apiSchema{Type: "string", ContentEncoding: "base64"}
	case "json":
		return &apiSchema{}
	case "int8":
		return integer(-1<<7, 1<<7-1)
	case "int16":
		return integer(-1<<15, 1<<15-1)
	case "int32":
		return integer(-1<<31, 1<<31-1)
	case "uint8":
		return integer(0, 1<<8-1)
	case "uint16":
		return integer(0, 1<<16-1)
	case "uint32":
		return integer(0, 1<<32-1)
	case "int64", "uint64":
		// The server rejects a JSON number that JavaScript cannot hold exactly.
		const maxSafe = 1<<53 - 1
		switch {
		case t.Text:
			return decimal(t.Kind)
		case t.Kind == "uint64":
			return integer(0, maxSafe)
		}
		return integer(-maxSafe, maxSafe)
	case "float32":
		return &apiSchema{Type: "number", Format: "float"}
	case "float64":
		return &apiSchema{Type: "number", Format: "double"}
	case "enum":
		return &apiSchema{Type: "string", Enum: t.Values}
	case "slice":
		return &apiSchema{Type: "array", Items: s.schema(*t.Elem, input)}
	case "array":
		return &apiSchema{Type: "array", Items: s.schema(*t.Elem, input), MinItems: &t.Length, MaxItems: &t.Length}
	case "map":
		schema := &apiSchema{Type: "object", AdditionalProperties: s.schema(*t.Elem, input)}
		switch t.Key.Kind {
		case "string": // Each property name is a string.
		case "enum":
			schema.PropertyNames = s.schema(*t.Key, input)
		default:
			schema.PropertyNames = decimal(t.Key.Kind)
		}
		return schema
	case "struct":
		schema := &apiSchema{Type: "object", Properties: map[string]*apiSchema{}}
		for _, f := range t.Fields {
			property := s.schema(f.Type, input)
			property.Description = f.Doc
			schema.Properties[f.Name] = property
			if !f.Optional {
				schema.Required = append(schema.Required, f.Name)
			}
		}
		if input {
			schema.AdditionalProperties = false // The server rejects unknown fields.
		}
		return schema
	default:
		panic("unknown contract type: " + t.Kind)
	}
}

// integer sets a format when the range does not fit in a signed 32-bit integer. Without it, some
// client generators use a 32-bit type.
func integer(minimum, maximum int64) *apiSchema {
	schema := &apiSchema{Type: "integer", Minimum: &minimum, Maximum: &maximum}
	if maximum > math.MaxInt32 {
		schema.Format = "int64"
	}
	return schema
}

// decimal describes an integer kind as decimal text: a map key, or a value with the full range.
func decimal(kind string) *apiSchema {
	if strings.HasPrefix(kind, "u") {
		return &apiSchema{Type: "string", Pattern: "^(0|[1-9][0-9]*)$"}
	}
	return &apiSchema{Type: "string", Pattern: "^(0|-?[1-9][0-9]*)$"}
}
