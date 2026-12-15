package contract

import (
	"go/parser"
	"go/token"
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
	src, err := ParamsSource("posts", []string{"id", "slug", "userId"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "params.go", src, 0); err != nil {
		t.Fatalf("invalid Go: %v\n%s", err, src)
	}
	for _, want := range []string{"package posts\n", "type PathParams struct {", "ID     string `path:\"id\"`", "Slug   string `path:\"slug\"`", "UserID string `path:\"userId\"`"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("missing %q in:\n%s", want, src)
		}
	}
	for _, params := range [][]string{{"_x"}, {"pathParams"}, {"id", "iD"}, {"a", "A"}} {
		if _, err := ParamsSource("posts", params); err == nil {
			t.Errorf("accepted %v", params)
		}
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
