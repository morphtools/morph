package contract

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

func TestValidOperationName(t *testing.T) {
	for _, name := range []string{"getProduct", "byId", "list2", "Save", "rename_v2"} {
		if !ValidOperationName(name) {
			t.Errorf("rejected %q", name)
		}
	}
	for _, name := range []string{
		"", "_", "_private", "2fast", "get-product", "get.product", "ünicode",
		"func", "type", "string", "len", "nil", "true",
		"constructor", "prototype", "then", "init", "Middleware", "http", "morph", "route", "time",
		"GET", "POST", "PUT", "PATCH", "DELETE", "morphGET", "morphDELETE",
	} {
		if ValidOperationName(name) {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestVirtualPath(t *testing.T) {
	tests := map[string]string{
		".":                            ".",
		"src/app/api/posts":            "src/app/api/posts",
		"src/app/api/blog-posts/v1.2~": "src/app/api/blog-posts/v1.2~",
		"src/app/api/[id]":             "src/app/api/_morph_5b69645d",
		"src/app/api/(blog)/posts":     "src/app/api/_morph_28626c6f6729/posts",
		"src/app/api/_morph_x":         "src/app/api/_morph_5f6d6f7270685f78",
		"src/app/api/a b":              "src/app/api/_morph_612062",
	}
	for rel, want := range tests {
		if got := VirtualPath(rel); got != want {
			t.Errorf("VirtualPath(%q) = %q, want %q", rel, got, want)
		}
	}
	// Distinct directories keep distinct package paths.
	if VirtualPath("x/[id]") == VirtualPath("x/[slug]") || VirtualPath("x/[id]") == VirtualPath("x/_morph_5b69645d") {
		t.Error("virtual paths collide")
	}
}

func TestParamsSource(t *testing.T) {
	src, err := ParamsSource("posts", []Param{{Name: "id"}, {Name: "userId"}, {Name: "slug", CatchAll: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "params.go", src, 0); err != nil {
		t.Fatalf("invalid Go: %v\n%s", err, src)
	}
	for _, want := range []string{"package posts\n", "type PathParams struct {", "ID     string   `path:\"id\"`", "UserID string   `path:\"userId\"`", "Slug   []string `path:\"slug\"`"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("missing %q in:\n%s", want, src)
		}
	}
	for _, names := range [][]string{{"_x"}, {"pathParams"}, {"id", "iD"}, {"a", "A"}} {
		var params []Param
		for _, name := range names {
			params = append(params, Param{Name: name})
		}
		if _, err := ParamsSource("posts", params); err == nil {
			t.Errorf("accepted %v", names)
		}
	}
}

func TestParseSegment(t *testing.T) {
	tests := map[string]Param{
		"[id]":        {Name: "id"},
		"[...slug]":   {Name: "slug", CatchAll: true},
		"[[...slug]]": {Name: "slug", CatchAll: true, Optional: true},
		"[[id]]":      {Name: "[id]"},
		"[[...slug]":  {Name: "[...slug"},
		"[...[slug]]": {Name: "[slug]", CatchAll: true},
		"[]":          {},
		"[[...]]":     {CatchAll: true, Optional: true},
		"[...a.b]":    {Name: "a.b", CatchAll: true},
	}
	for segment, want := range tests {
		got, ok := ParseSegment(segment)
		if !ok || got != want {
			t.Errorf("ParseSegment(%q) = %+v, %v, want %+v", segment, got, ok, want)
		}
		if ok && got.Segment() != segment && (got.Name == "id" || got.Name == "slug") {
			t.Errorf("%+v.Segment() = %q, want %q", got, got.Segment(), segment)
		}
	}
	for _, segment := range []string{"posts", "(group)", "[id", "id]", ""} {
		if p, ok := ParseSegment(segment); ok {
			t.Errorf("ParseSegment(%q) = %+v", segment, p)
		}
	}
}

func TestParamValuesStub(t *testing.T) {
	src := ParamValuesStub("route")
	f, err := parser.ParseFile(token.NewFileSet(), ParamValuesFile, src, 0)
	if err != nil || f.Name.Name != "route" || !strings.Contains(string(src), "func ParamValues(r *http.Request, name string) []string") {
		t.Fatalf("%v\n%s", err, src)
	}
}

func TestFieldName(t *testing.T) {
	tests := map[string]string{
		"id": "ID", "postId": "PostID", "userID": "UserID", "slug": "Slug", "apiUrl": "APIURL",
		"httpServer": "HTTPServer", "HTTPServer": "HTTPServer", "page2Id": "Page2ID", "idea": "Idea",
		"uuid": "UUID", "valid": "Valid", "user_id": "User_id", "ids": "Ids",
	}
	for name, want := range tests {
		if got := FieldName(name); got != want {
			t.Errorf("FieldName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestNameProblem(t *testing.T) {
	for _, name := range []string{"id", "slug", "postId", "_x", "type", "func", "range", "a1"} {
		if problem := NameProblem(name); problem != "" {
			t.Errorf("%s: %s", name, problem)
		}
	}
	for name, want := range map[string]string{
		"":                 "the name is empty",
		"café":             `"café" has the non-ASCII character 'é'`,
		"post-id":          `"post-id" has the character '-'`,
		"2x":               `"2x" starts with a digit`,
		"constructor":      "constructor is a reserved JavaScript name",
		"__proto__":        "__proto__ is a reserved JavaScript name",
		"toString":         "toString is a reserved JavaScript name",
		"valueOf":          "valueOf is a reserved JavaScript name",
		"hasOwnProperty":   "hasOwnProperty is a reserved JavaScript name",
		"__lookupSetter__": "__lookupSetter__ is a reserved JavaScript name",
		"then":             "then is a reserved JavaScript name",
	} {
		if got := NameProblem(name); got != want {
			t.Errorf("NameProblem(%q) = %q, want %q", name, got, want)
		}
	}
	if got := OperationNameProblem("range"); got != "range is a Go keyword" {
		t.Error(got)
	}
	if got := OperationNameProblem("_x"); got != `"_x" starts with _` {
		t.Error(got)
	}
	if got := (Param{Name: "x", CatchAll: true, Optional: true}).Suggestion(); got != "[[...slug]]" {
		t.Error(got)
	}
}

func TestSiblings(t *testing.T) {
	routes := []string{
		"/api/docs/[...slug]", "/api/docs", "/api/docs/[id]", "/api/docs/[id]/edit", "/api/docs/search", "/api/docs/search",
		"/api/docs/deep/[q]", "/api/docs/[[...slug]]", "/api/other/x", "/api/docsx/y",
	}
	if got := Siblings("/api/docs/[...slug]", routes); !slices.Equal(got, []string{"[id]", "[id]/edit", "deep/[q]", "search"}) {
		t.Fatal(got)
	}
	if got := Siblings("/api/[...all]", []string{"/api", "/api/hello", "/api/[...all]"}); !slices.Equal(got, []string{"hello"}) {
		t.Fatal(got)
	}
	if !OneItemSibling([]string{"search", "[id]"}) || OneItemSibling([]string{"search", "[id]/edit"}) {
		t.Fatal("OneItemSibling")
	}
}

// The cases follow what Next.js 16.5.2 does with these folders next to docs/[...slug].
func TestSiblingFor(t *testing.T) {
	siblings := []string{"[id]/edit", "deep/[...rest]", "deep/[q]", "opt/[[...rest]]", "search", "write"}
	for items, want := range map[string]string{
		"search": "search", "write": "write", "a/edit": "[id]/edit", "deep/x": "deep/[...rest]", "deep/x/y": "deep/[...rest]",
		"opt": "opt/[[...rest]]", "opt/x/y": "opt/[[...rest]]",
		"Search": "", "search/x": "", "deep": "", "a": "", "a/edit/x": "", "other": "",
	} {
		if got := SiblingFor(strings.Split(items, "/"), siblings); got != want {
			t.Errorf("SiblingFor(%s) = %q, want %q", items, got, want)
		}
	}
	if got := SiblingFor([]string{"a"}, []string{"[id]"}); got != "[id]" {
		t.Error(got)
	}
	if got := SiblingFor(nil, []string{"[id]", "search"}); got != "" {
		t.Error(got)
	}
}
