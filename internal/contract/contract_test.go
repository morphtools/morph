package contract

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path"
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

// The shared cases in testdata/routes.json also run in packages/core/test/runtime.test.mjs.
func TestRoutes(t *testing.T) {
	data, err := os.ReadFile("testdata/routes.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			Path        string
			Routes      []string
			Competitors []string
			MinItems    int
			Calls       []struct {
				Input map[string]any
				Route string
			}
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		if got := Competitors(c.Path, c.Routes); !slices.Equal(got, c.Competitors) && len(got)+len(c.Competitors) > 0 {
			t.Errorf("Competitors(%s) = %q, want %q", c.Path, got, c.Competitors)
		}
		if p, ok := ParseSegment(path.Base(c.Path)); ok && p.CatchAll && OneItemTaken(c.Path, c.Competitors) != (c.MinItems == 2) {
			t.Errorf("OneItemTaken(%s) = %v", c.Path, c.MinItems != 2)
		}
		for _, call := range c.Calls {
			values := map[string][]string{}
			for name, value := range call.Input {
				if items, ok := value.([]any); ok {
					for _, item := range items {
						values[name] = append(values[name], item.(string))
					}
				} else {
					values[name] = []string{value.(string)}
				}
			}
			if got := Preferred(CallSegments(c.Path, values), c.Competitors); got != call.Route {
				t.Errorf("%s %v: Preferred = %q, want %q", c.Path, call.Input, got, call.Route)
			}
		}
	}
}

// CompareRoutes must be transitive, as slices.SortFunc requires. The routes of the shared cases
// include intercepting segments next to static segments with a marker, such as (.)[id] and (.)z.
func TestCompareRoutesTransitive(t *testing.T) {
	data, err := os.ReadFile("testdata/routes.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Cases []struct{ Routes []string } }
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var routes [][]string
	for _, c := range file.Cases {
		for _, route := range c.Routes {
			routes = append(routes, Segments(route))
		}
	}
	for _, a := range routes {
		for _, b := range routes {
			if CompareRoutes(a, b) != -CompareRoutes(b, a) {
				t.Fatalf("CompareRoutes(%q, %q) is not antisymmetric", a, b)
			}
			for _, c := range routes {
				if CompareRoutes(a, b) <= 0 && CompareRoutes(b, c) <= 0 && CompareRoutes(a, c) > 0 {
					t.Fatalf("CompareRoutes is not transitive for %q, %q and %q", a, b, c)
				}
			}
		}
	}
}

func TestEncodeSegment(t *testing.T) {
	for item, want := range map[string]string{"a b": "a%20b", "a/b": "a%2Fb", "(.)x": "(.)x", "-_.!~*'()": "-_.!~*'()", "eé": "e%C3%A9", "%2F": "%252F", "a+b&c=d?#": "a%2Bb%26c%3Dd%3F%23"} {
		if got := EncodeSegment(item); got != want {
			t.Errorf("EncodeSegment(%q) = %q, want %q", item, got, want)
		}
	}
}

// The cases match next dev and next start of Next.js 16.5.2. next build passes for most of them.
func TestDynamicConflict(t *testing.T) {
	for _, c := range []struct{ a, b, sa, sb string }{
		{"/api/x/[id]", "/api/x/[slug]", "[id]", "[slug]"},
		{"/api/x/[id]/a", "/api/x/[slug]/b", "[id]", "[slug]"},
		{"/api/x/[id]", "/api/x/[slug]/b", "[id]", "[slug]"},
		{"/api/x/[id]/[...rest]", "/api/x/[slug]/[[...more]]", "[id]", "[slug]"},
		{"/api/x/[id]/[a]", "/api/x/[id]/[b]", "[a]", "[b]"},
		{"/api/x/[...slug]", "/api/x/[[...rest]]", "[...slug]", "[[...rest]]"},
		{"/api/x/[...slug]", "/api/x/[...path]", "[...slug]", "[...path]"},
		{"/api/x/[[...a]]", "/api/x/[[...b]]", "[[...a]]", "[[...b]]"},
		// Next.js serves these routes together.
		{"/api/x/[id]", "/api/x/[...slug]", "", ""},
		{"/api/x/[id]", "/api/x/[[...slug]]", "", ""},
		{"/api/x/[id]", "/api/x/[id]/a", "", ""},
		{"/api/x/a/[id]", "/api/x/b/[slug]", "", ""},
		{"/api/x/[id]", "/api/y/[slug]", "", ""},
		{"/api/x/(.)[id]", "/api/x/[slug]", "", ""},
		{"/api/x/[id]", "/api/x/[id]", "", ""},
	} {
		if sa, sb := DynamicConflict(c.a, c.b); sa != c.sa || sb != c.sb {
			t.Errorf("DynamicConflict(%q, %q) = %q, %q, want %q, %q", c.a, c.b, sa, sb, c.sa, c.sb)
		}
	}
}
