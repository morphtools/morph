package generate

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/contract"
)

func openAPI(t *testing.T, ops []contract.Operation, info APIInfo) map[string]any {
	t.Helper()
	data, warnings, ds := OpenAPI(ops, info)
	if len(ds) != 0 || len(warnings) != 0 {
		t.Fatal(ds, warnings)
	}
	return decoded(t, string(data)).(map[string]any)
}

func decoded(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("%v in:\n%s", err, text)
	}
	return value
}

// at returns the value at a path of object keys, or nil.
func at(value any, keys ...string) any {
	for _, key := range keys {
		object, _ := value.(map[string]any)
		value = object[key]
	}
	return value
}

func equalJSON(t *testing.T, what string, got any, want string) {
	t.Helper()
	if !reflect.DeepEqual(got, decoded(t, want)) {
		text, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("%s: got\n%s\nwant\n%s", what, text, want)
	}
}

func jsonField(name string, typ contract.Type) contract.Field {
	return contract.Field{Name: name, Source: "json", Type: typ}
}

var (
	text = contract.Type{Kind: "string"}
	post = contract.Type{Kind: "struct", Name: "Post", Identity: "example.com/posts.Post", Fields: []contract.Field{jsonField("title", text)}}
)

func TestOpenAPIOperation(t *testing.T) {
	const path = "/blog/api/posts/[id]/"
	id := contract.Field{Name: "id", Source: "path", Type: text, Doc: "ID of the post."}
	rename := contract.Type{Kind: "struct", Name: "RenameInput", Identity: "app/posts.RenameInput", Doc: "RenameInput selects a post.", Fields: []contract.Field{
		id,
		{Name: "notify", Source: "query", Optional: true, Type: contract.Type{Kind: "bool"}},
		{Name: "tag", Source: "query", Optional: true, Type: contract.Type{Kind: "slice", Elem: &text}},
		jsonField("title", text),
	}}
	get := contract.Type{Kind: "struct", Name: "GetInput", Identity: "app/posts.GetInput", Fields: []contract.Field{
		{Name: "id", Source: "path", Type: contract.Type{Kind: "int64", Codec: "bigint", Text: true}},
		{Name: "page", Source: "query", Type: contract.Type{Kind: "uint8"}},
	}}
	doc := openAPI(t, []contract.Operation{
		{Name: "posts.rename", Method: "PATCH", Path: path, Context: true, Doc: "Renames a post.\n\nOnly the owner can.", Input: &rename, Output: post},
		{Name: "get", Method: "GET", Path: path, Input: &get, Output: post},
		{Name: "posts.tasks.run", Method: "POST", Path: "/blog", Doc: "Authorizes a run. Then starts it.", Output: text},
	}, APIInfo{"shop", "1.2.0", "/blog"})

	equalJSON(t, "openapi", doc["openapi"], `"3.1.0"`)
	equalJSON(t, "info", doc["info"], `{"title":"shop","version":"1.2.0"}`)
	equalJSON(t, "servers", doc["servers"], `[{"url":"/blog"}]`)
	equalJSON(t, "patch", at(doc, "paths", "/api/posts/{id}/", "patch"), `{
  "operationId": "posts.rename",
  "tags": ["posts"],
  "summary": "Renames a post.",
  "description": "Renames a post.\n\nOnly the owner can.",
  "parameters": [
    { "name": "id", "in": "path", "required": true, "description": "ID of the post.", "schema": { "type": "string" } },
    { "name": "notify", "in": "query", "schema": { "type": "boolean" } },
    { "name": "tag", "in": "query", "schema": { "type": "array", "items": { "type": "string" } } }
  ],
  "requestBody": {
    "required": true,
    "content": { "application/json": { "schema": {
      "type": "object",
      "properties": { "title": { "type": "string" } },
      "required": ["title"],
      "additionalProperties": false
    } } }
  },
  "responses": {
    "200": { "description": "OK", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Post" } } } },
    "201": { "description": "Created", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Post" } } } },
    "default": { "$ref": "#/components/responses/MorphError" }
  }
}`)
	// No context, comment, namespace or JSON fields.
	equalJSON(t, "get", at(doc, "paths", "/api/posts/{id}/", "get"), `{
  "operationId": "get",
  "parameters": [
    { "name": "id", "in": "path", "required": true, "schema": { "type": "string", "pattern": "^(0|-?[1-9][0-9]*)$" } },
    { "name": "page", "in": "query", "required": true, "schema": { "type": "integer", "minimum": 0, "maximum": 255 } }
  ],
  "responses": {
    "200": { "description": "OK", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Post" } } } },
    "default": { "$ref": "#/components/responses/MorphError" }
  }
}`)
	// A route at the base path itself, and a comment that starts like a copyright notice.
	run := at(doc, "paths", "/", "post")
	equalJSON(t, "nested namespace", at(run, "tags"), `["posts.tasks"]`)
	equalJSON(t, "summary", at(run, "summary"), `"Authorizes a run."`)
	equalJSON(t, "components", doc["components"], `{
  "schemas": {
    "MorphError": {
      "type": "object",
      "properties": { "error": {
        "type": "object",
        "properties": { "code": { "type": "string" }, "field": { "type": "string" }, "message": { "type": "string" } },
        "required": ["code", "message"]
      } },
      "required": ["error"]
    },
    "Post": { "type": "object", "properties": { "title": { "type": "string" } }, "required": ["title"] }
  },
  "responses": { "MorphError": { "description": "Error", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/MorphError" } } } } }
}`)
}

func TestOpenAPISchemas(t *testing.T) {
	status := contract.Type{Kind: "enum", Name: "Status", Identity: "example.com/posts.Status", Values: []string{"draft", "published"}}
	kind := func(kind string) contract.Type { return contract.Type{Kind: kind} }
	dict := func(key contract.Type) contract.Type {
		return contract.Type{Kind: "map", Key: &key, Elem: &contract.Type{Kind: "bool"}}
	}
	nullable := func(typ contract.Type) contract.Type {
		typ.Nullable = true
		return typ
	}
	nullablePost := nullable(post)
	tests := []struct {
		name  string
		field contract.Field
		want  string
	}{
		{"string", jsonField("v", text), `{"type":"string"}`},
		{"bool", jsonField("v", kind("bool")), `{"type":"boolean"}`},
		{"time", jsonField("v", kind("time")), `{"type":"string","format":"date-time"}`},
		{"date", jsonField("v", contract.Type{Kind: "time", Codec: "date"}), `{"type":"string","format":"date-time"}`},
		{"bytes", jsonField("v", kind("bytes")), `{"type":"string","contentEncoding":"base64"}`},
		{"base64", jsonField("v", contract.Type{Kind: "bytes", Codec: "base64"}), `{"type":"string","contentEncoding":"base64"}`},
		{"json", jsonField("v", kind("json")), `{}`},
		{"int8", jsonField("v", kind("int8")), `{"type":"integer","minimum":-128,"maximum":127}`},
		{"int16", jsonField("v", kind("int16")), `{"type":"integer","minimum":-32768,"maximum":32767}`},
		{"int32", jsonField("v", kind("int32")), `{"type":"integer","minimum":-2147483648,"maximum":2147483647}`},
		{"uint8", jsonField("v", kind("uint8")), `{"type":"integer","minimum":0,"maximum":255}`},
		{"uint16", jsonField("v", kind("uint16")), `{"type":"integer","minimum":0,"maximum":65535}`},
		{"uint32", jsonField("v", kind("uint32")), `{"type":"integer","format":"int64","minimum":0,"maximum":4294967295}`},
		{"int64", jsonField("v", kind("int64")), `{"type":"integer","format":"int64","minimum":-9007199254740991,"maximum":9007199254740991}`},
		{"uint64", jsonField("v", kind("uint64")), `{"type":"integer","format":"int64","minimum":0,"maximum":9007199254740991}`},
		{"int64 text", jsonField("v", contract.Type{Kind: "int64", Text: true}), `{"type":"string","pattern":"^(0|-?[1-9][0-9]*)$"}`},
		{"uint64 text", jsonField("v", contract.Type{Kind: "uint64", Text: true, Codec: "bigint"}), `{"type":"string","pattern":"^(0|[1-9][0-9]*)$"}`},
		{"float32", jsonField("v", kind("float32")), `{"type":"number","format":"float"}`},
		{"float64", jsonField("v", kind("float64")), `{"type":"number","format":"double"}`},
		{"enum", jsonField("v", status), `{"$ref":"#/components/schemas/Status"}`},
		{"slice", jsonField("v", contract.Type{Kind: "slice", Elem: &nullablePost}), `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/Post"},{"type":"null"}]}}`},
		{"array", jsonField("v", contract.Type{Kind: "array", Length: 2, Elem: &text}), `{"type":"array","items":{"type":"string"},"minItems":2,"maxItems":2}`},
		{"empty array", jsonField("v", contract.Type{Kind: "array", Elem: &text}), `{"type":"array","items":{"type":"string"},"minItems":0,"maxItems":0}`},
		{"map", jsonField("v", dict(text)), `{"type":"object","additionalProperties":{"type":"boolean"}}`},
		{"map with an enum key", jsonField("v", dict(status)), `{"type":"object","propertyNames":{"$ref":"#/components/schemas/Status"},"additionalProperties":{"type":"boolean"}}`},
		{"map with an int64 key", jsonField("v", dict(kind("int64"))), `{"type":"object","propertyNames":{"type":"string","pattern":"^(0|-?[1-9][0-9]*)$"},"additionalProperties":{"type":"boolean"}}`},
		{"map with a uint8 key", jsonField("v", dict(kind("uint8"))), `{"type":"object","propertyNames":{"type":"string","pattern":"^(0|[1-9][0-9]*)$"},"additionalProperties":{"type":"boolean"}}`},
		{"struct", jsonField("v", contract.Type{Kind: "struct", Fields: []contract.Field{
			jsonField("b", text), {Name: "c", Source: "json", Optional: true, Type: text}, jsonField("a", text),
		}}), `{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"},"c":{"type":"string"}},"required":["b","a"]}`},
		{"nullable scalar", jsonField("v", nullable(text)), `{"type":["string","null"]}`},
		{"nullable model", jsonField("v", nullablePost), `{"anyOf":[{"$ref":"#/components/schemas/Post"},{"type":"null"}]}`},
		{"field doc", contract.Field{Name: "v", Source: "json", Type: text, Doc: "A value."}, `{"type":"string","description":"A value."}`},
		{"field doc next to a reference", contract.Field{Name: "v", Source: "json", Type: post, Doc: "The post."}, `{"$ref":"#/components/schemas/Post","description":"The post."}`},
		{"doc of a named scalar", jsonField("v", contract.Type{Kind: "string", Name: "UUID", Identity: "uuid.UUID", Doc: "A UUID is a UUID."}), `{"type":"string"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			box := contract.Type{Kind: "struct", Name: "Box", Identity: "example.com.Box", Fields: []contract.Field{test.field}}
			doc := openAPI(t, []contract.Operation{{Name: "box", Method: "GET", Path: "/api", Output: box}}, APIInfo{})
			equalJSON(t, "schema", at(doc, "components", "schemas", "Box", "properties", "v"), test.want)
		})
	}
}

func TestOpenAPIModels(t *testing.T) {
	reply := contract.Type{Kind: "struct", Name: "Comment", Identity: "app/models.Comment", Doc: "Comment is one comment.", Ref: true}
	comment := reply
	comment.Ref = false
	comment.Fields = []contract.Field{
		jsonField("meta", contract.Type{Kind: "struct", Fields: []contract.Field{jsonField("note", text)}}),
		jsonField("replies", contract.Type{Kind: "slice", Elem: &reply}),
	}
	// The first occurrence is nullable, but the component is not.
	first := post
	first.Nullable = true
	doc := openAPI(t, []contract.Operation{
		{Name: "comments.add", Method: "POST", Path: "/api/comments", Input: &comment, Output: comment},
		{Name: "a", Method: "GET", Path: "/api/a", Output: first},
	}, APIInfo{})
	equalJSON(t, "schemas", at(doc, "components", "schemas", "Comment"), `{
  "type": "object",
  "description": "Comment is one comment.",
  "properties": {
    "meta": { "type": "object", "properties": { "note": { "type": "string" } }, "required": ["note"], "additionalProperties": false },
    "replies": { "type": "array", "items": { "$ref": "#/components/schemas/Comment" } }
  },
  "required": ["meta", "replies"],
  "additionalProperties": false
}`)
	const ref = `{"application/json":{"schema":{"$ref":"#/components/schemas/Comment"}}}`
	add := at(doc, "paths", "/api/comments", "post")
	equalJSON(t, "request", at(add, "requestBody"), `{"required":true,"content":`+ref+`}`)
	equalJSON(t, "response", at(add, "responses", "200", "content"), ref)
	equalJSON(t, "output model", at(doc, "components", "schemas", "Post"), `{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}`)
	if n := len(at(doc, "components", "schemas").(map[string]any)); n != 3 {
		t.Errorf("got %d components, want Comment, Post and MorphError", n)
	}

	status := contract.Type{Kind: "enum", Name: "Status", Identity: "example.com/posts.Status", Doc: "Status of a post.", Values: []string{"draft", "published"}}
	doc = openAPI(t, []contract.Operation{{Name: "status", Method: "GET", Path: "/api/status", Output: status}}, APIInfo{})
	equalJSON(t, "enum", at(doc, "components", "schemas", "Status"), `{"type":"string","description":"Status of a post.","enum":["draft","published"]}`)

	user := func(pkg string) contract.Type {
		return contract.Type{Kind: "struct", Name: "User", Identity: pkg + ".User"}
	}
	doc = openAPI(t, []contract.Operation{
		{Name: "a", Method: "GET", Path: "/api/a", Output: user("a/models")},
		{Name: "b", Method: "GET", Path: "/api/b", Output: user("b/models")},
	}, APIInfo{})
	for route, name := range map[string]string{"/api/a": "AModelsUser", "/api/b": "BModelsUser"} {
		equalJSON(t, route, at(doc, "paths", route, "get", "responses", "200", "content", "application/json", "schema"), `{"$ref":"#/components/schemas/`+name+`"}`)
		equalJSON(t, name, at(doc, "components", "schemas", name), `{"type":"object"}`)
	}

	// A name conflict stops the document, as it stops the TypeScript client.
	data, _, ds := OpenAPI([]contract.Operation{
		{Name: "a", Method: "GET", Path: "/api/a", Output: user("a/models")},
		{Name: "b", Method: "GET", Path: "/api/b", Output: user("a/models_")},
	}, APIInfo{})
	if data != nil || len(ds) != 1 || ds[0].Code != "MORPH312" {
		t.Errorf("expected a conflict, got %v", ds)
	}
}

// OpenAPI allows only ASCII letters, digits, dots, hyphens and underscores in a component name.
func TestOpenAPIComponentNames(t *testing.T) {
	ref := contract.Type{Kind: "struct", Name: "Café", Identity: "app/models.Café", Ref: true}
	nullable := ref
	nullable.Nullable = true
	cafe := ref
	cafe.Ref = false
	cafe.Fields = []contract.Field{
		jsonField("branches", contract.Type{Kind: "slice", Elem: &ref}),
		jsonField("parent", nullable),
	}
	doc := openAPI(t, []contract.Operation{{Name: "cafe", Method: "GET", Path: "/api/cafe", Output: cafe}}, APIInfo{})
	equalJSON(t, "output", at(doc, "paths", "/api/cafe", "get", "responses", "200", "content", "application/json", "schema"), `{"$ref":"#/components/schemas/Caf-0000E9"}`)
	equalJSON(t, "component", at(doc, "components", "schemas", "Caf-0000E9"), `{
  "type": "object",
  "properties": {
    "branches": { "type": "array", "items": { "$ref": "#/components/schemas/Caf-0000E9" } },
    "parent": { "anyOf": [{ "$ref": "#/components/schemas/Caf-0000E9" }, { "type": "null" }] }
  },
  "required": ["branches", "parent"]
}`)
	if n := len(at(doc, "components", "schemas").(map[string]any)); n != 2 {
		t.Errorf("got %d components, want Caf-0000E9 and MorphError", n)
	}
	for name, want := range map[string]string{"Post_2": "Post_2", "Öl": "-0000D6l", "A𝒳": "A-01D4B3", "Aက0": "A-0010000", "A𐀀": "A-010000"} {
		if got := componentName(name); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}

	// The code of a letter never gives the name of another Go type.
	user := func(name string) contract.Type {
		return contract.Type{Kind: "struct", Name: name, Identity: "app/models." + name, Fields: []contract.Field{jsonField(name, text)}}
	}
	list := []contract.Field{jsonField("a", user("Café")), jsonField("b", user("Caf_00E9"))}
	doc = openAPI(t, []contract.Operation{{Name: "cafes", Method: "GET", Path: "/api/cafes", Output: contract.Type{Kind: "struct", Fields: list}}}, APIInfo{})
	equalJSON(t, "fields", at(doc, "paths", "/api/cafes", "get", "responses", "200", "content", "application/json", "schema", "properties"), `{"a":{"$ref":"#/components/schemas/Caf-0000E9"},"b":{"$ref":"#/components/schemas/Caf_00E9"}}`)
	for component, field := range map[string]string{"Caf-0000E9": "Café", "Caf_00E9": "Caf_00E9"} {
		equalJSON(t, component, at(doc, "components", "schemas", component), `{"type":"object","properties":{"`+field+`":{"type":"string"}},"required":["`+field+`"]}`)
	}
}

func TestOpenAPICatchAll(t *testing.T) {
	list := contract.Type{Kind: "slice", Elem: &text}
	input := contract.Type{Kind: "struct", Name: "SlugInput", Identity: "app.SlugInput", Fields: []contract.Field{{Name: "slug", Source: "path", Type: list}}}
	data, warnings, ds := OpenAPI([]contract.Operation{
		{Name: "guides.bySlug", Method: "GET", Path: "/api/guides/[[...slug]]", Input: &input, Output: post},
		{Name: "docs.bySlug", Method: "GET", Path: "/api/docs/[...slug]", Input: &input, Output: post},
	}, APIInfo{})
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	want := []string{
		"GET /api/docs/[...slug] (docs.bySlug) is not in the OpenAPI document, because OpenAPI has no standard form for catch-all segments.",
		"GET /api/guides/[[...slug]] (guides.bySlug) is not in the OpenAPI document, because OpenAPI has no standard form for catch-all segments.",
	}
	if !slices.Equal(warnings, want) {
		t.Errorf("got %q", warnings)
	}
	doc := decoded(t, string(data))
	equalJSON(t, "paths", at(doc, "paths"), `{}`)
	if at(doc, "components", "schemas", "Post") != nil {
		t.Error("a model that nothing refers to is a component")
	}
}

func TestOpenAPIEmpty(t *testing.T) {
	doc := openAPI(t, nil, APIInfo{})
	equalJSON(t, "info", doc["info"], `{"title":"API","version":"0.0.0"}`)
	equalJSON(t, "servers", doc["servers"], `[{"url":"/"}]`)
	equalJSON(t, "paths", doc["paths"], `{}`)
	for _, section := range []string{"schemas", "responses"} {
		components, _ := at(doc, "components", section).(map[string]any)
		if len(components) != 1 || components["MorphError"] == nil {
			t.Errorf("%s: got %v", section, components)
		}
	}
}

func TestOpenAPIDeterministic(t *testing.T) {
	ops := fixture()
	ops[0].Doc = "Makes the title <b>bold</b>."
	data, _, _ := OpenAPI(ops, APIInfo{})
	if ops[0].Symbol != "update" {
		t.Fatal("modified caller's order")
	}
	slices.Reverse(ops)
	if reversed, _, _ := OpenAPI(ops, APIInfo{}); !bytes.Equal(data, reversed) {
		t.Error("order affected output")
	}
	contains(t, data, "<b>bold</b>")
	if !strings.HasPrefix(string(data), "{\n  \"openapi\": \"3.1.0\",\n  \"info\": {") || !strings.HasSuffix(string(data), "\n}\n") {
		t.Errorf("unexpected layout:\n%s", data)
	}
}
