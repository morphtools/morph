package scan

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morphtools/morph/internal/contract"
)

func write(t *testing.T, root, path, src string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(strings.ReplaceAll(src, "§", "`")), 0644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	return fixtureAt(t, t.TempDir())
}

func fixtureAt(t *testing.T, root string) string {
	t.Helper()
	write(t, root, "go.mod", `module example.test/app
go 1.27
require github.com/morphtools/morph v0.0.0
replace github.com/morphtools/morph => ./sdk
`)
	write(t, root, "sdk/go.mod", "module github.com/morphtools/morph\ngo 1.27\n")
	write(t, root, "sdk/context.go", `package morph
type Context struct{}
func Invalid(field,msg string)error{return nil}
`)
	return root
}

func valid(t *testing.T, root string) []contract.Operation {
	t.Helper()
	ops, ds := Scan(root)
	if len(ds) > 0 {
		t.Fatalf("unexpected diagnostics: %+v", ds)
	}
	return ops
}

func TestVirtualRoute(t *testing.T) {
	root := fixture(t)
	const dir = "src/app/api/(private)/post-items/[id]/"
	write(t, root, "src/app/api/hello/route.go", "package hello\nfunc GET(){unknown()}\n")
	write(t, root, dir+"route.go", generated+"\r\npackage stale = broken")
	write(t, root, dir+"ignored_test.go", "bad syntax")
	write(t, root, dir+"_ignored.go", "bad syntax")
	write(t, root, dir+"withcgo.go", "//go:build cgo\n\nbad syntax")
	write(t, root, dir+"inactive.go", "//go:build ignore\n\nbad syntax")
	write(t, root, "models/post.go", `package models
import "time"
// morph:enum
type Status string
const (
 Draft Status="draft"
 Alias=Draft
 Other="unused"
)
type Post struct{
 State Status §json:"state"§
 ID int64 §json:"id,string" morph:"bigint"§
 Created *time.Time §json:"created,omitempty" morph:"date"§
 Tags []string §json:"tags"§
 Title *string §json:"title"§
 Bytes [3]byte §json:"bytes"§
 Ignore map[int]int §json:"-"§
 hidden int
}
`)
	write(t, root, "models/more.go", "package models\nconst private Status=\"active\"")
	write(t, root, "models/unused.go", "//go:build ignore\n\npackage models\nconst inactive Status=\"inactive\"")
	write(t, root, dir+"helper.go", `package posts
import h "net/http"
import "example.test/app/models"
type Request = h.Request
type Result = models.Post
type Read struct{
 ID uint64 §path:"id" morph:"bigint"§
 Limit *int32 §query:"limit"§
}
func (Read) Validate()error{return nil}
func Middleware(next h.Handler)h.Handler{return next}
func helper()Result{return Result{}}
`)
	src := `package posts

// byId reads a post.
// morph:GET
func byId(r *Request,in Read)(Result,error){return helper(),nil}
`
	write(t, root, dir+"byId.go", src)
	edit := `package posts
import m "github.com/morphtools/morph"
type Edit struct{
 ID string §path:"id"§
 Title *string §json:"title,omitempty"§
}
//morph:PATCH
func edit(ctx *m.Context,in Edit)(Result,error){return helper(),m.Invalid("title","empty")}
`
	write(t, root, dir+"edit.go", edit)
	ops := valid(t, root)
	if len(ops) != 2 {
		t.Fatal(ops)
	}
	a, b := ops[0], ops[1]
	if a.Source != dir+"byId.go" || a.Line != 5 || a.Column != 6 || a.Name != "postItems.byId" || a.Method != "GET" || a.Path != "/api/post-items/[id]" || a.Symbol != "byId" || a.Package != "posts" || a.Doc != "byId reads a post." || a.Context || !a.Middleware || !b.Context || b.Method != "PATCH" || !b.Middleware {
		t.Fatalf("%+v %+v", a, b)
	}
	if a.Input == nil || !strings.HasPrefix(a.Input.Identity, "example.test/app/src/app/api/") || strings.ContainsAny(a.Input.Identity, "[]()") || !a.Input.Fields[1].Optional || a.Input.Fields[1].Type.Nullable || a.Input.Fields[0].Type.Codec != "bigint" || !b.Input.Fields[1].Optional {
		t.Fatalf("%+v", a.Input)
	}
	if a.Output.Identity != "example.test/app/models.Post" || len(a.Output.Fields) != 6 || !reflect.DeepEqual(a.Output, b.Output) {
		t.Fatalf("%+v", a.Output)
	}
	f := a.Output.Fields
	if f[0].Type.Kind != "enum" || !slices.Equal(f[0].Type.Values, []string{"active", "draft"}) || f[1].Type.Codec != "bigint" || !f[2].Optional || f[2].Type.Nullable || f[2].Type.Codec != "date" || f[3].Type.Nullable || f[3].Type.Elem.Kind != "string" || !f[4].Type.Nullable || f[5].Type.Length != 3 || f[5].Type.Elem.Kind != "uint8" {
		t.Fatalf("%+v", f)
	}
	formatted, err := format.Source([]byte(strings.ReplaceAll(src, "§", "`")))
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, dir+"byId.go", string(formatted))
	again := valid(t, root)
	if len(again) != 2 || again[0].Doc != a.Doc || again[0].Name != a.Name {
		t.Fatal(again)
	}
	write(t, root, "models/more.go", "package models\nconst private Status=\"published\"")
	if got := valid(t, root)[0].Output.Fields[0].Type.Values; !slices.Equal(got, []string{"draft", "published"}) {
		t.Fatal(got)
	}
}

func TestRootAndRemoval(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/hello.go", `package route
import "net/http"
// morph:GET
func hello(*http.Request)(bool,error){return true,nil}
`)
	write(t, root, "app/api/remove.go", `package route
import "github.com/morphtools/morph"
// morph:DELETE
func remove(*morph.Context)([]*string,error){return nil,nil}
`)
	ops := valid(t, root)
	if len(ops) != 2 || ops[0].Name != "hello" || ops[0].Path != "/api" || ops[0].Input != nil || ops[0].Middleware || ops[1].Input != nil || !ops[1].Context || !ops[1].Output.Elem.Nullable {
		t.Fatal(ops)
	}
	write(t, root, "app/api/route.go", generated+"\npackage route\nvar _=hello")
	write(t, root, "app/api/hello.go", "package route")
	write(t, root, "app/api/remove.go", "package route")
	if ops := valid(t, root); len(ops) != 0 {
		t.Fatal(ops)
	}
}

func TestDiagnostics(t *testing.T) {
	root := fixture(t)
	tests := []struct{ dir, code, src string }{
		{"method", "101", "// morph:HEAD\nfunc head(){}"},
		{"twice", "101", "// morph:GET\n//morph:POST\nfunc twice(){}"},
		{"trailing", "101", "// morph:GET more\nfunc more(){}"},
		{"receiver", "101", "type R struct{}\n// morph:GET\nfunc (R) get(*http.Request)(bool,error){panic(0)}"},
		{"generic", "101", "// morph:GET\nfunc get[T any](*http.Request)(bool,error){panic(0)}"},
		{"request", "101", "type Request http.Request\n// morph:GET\nfunc get(*Request)(bool,error){panic(0)}"},
		{"arity", "101", "// morph:GET\nfunc get(){}"},
		{"input", "101", "// morph:GET\nfunc get(*http.Request,struct{})(bool,error){panic(0)}"},
		{"ptr", "101", "type In struct{}\n// morph:GET\nfunc get(*http.Request,*In)(bool,error){panic(0)}"},
		{"error", "101", "// morph:GET\nfunc get(*http.Request)(bool,any){panic(0)}"},
		{"body", "102", `type In struct{ A string §json:"a"§ }
 // morph:GET
 func get(*http.Request,In)(bool,error){panic(0)}`},
		{"missing/[id]", "102", "// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
		{"extra", "102", `type In struct{ A string §path:"id"§ }
 // morph:GET
 func get(*http.Request,In)(bool,error){panic(0)}`},
		{"collision", "103", "var morphGET bool\n// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
		{"exported", "103", "func GET(){}\n// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
		{"catch/[...id]/more", "104", "// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
		{"constructor", "104", "// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
		{"unsafe", "104", "// morph:GET\nfunc __proto__(*http.Request)(bool,error){panic(0)}"},
		{"multiple", "105", "// morph:GET\nfunc one(*http.Request)(bool,error){panic(0)}\n// morph:GET\nfunc two(*http.Request)(bool,error){panic(0)}"},
		{"middleware", "106", "func Middleware(){}\n// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
		{"validator", "107", "type In struct{}\nfunc (*In) Validate()error{return nil}\n// morph:GET\nfunc get(*http.Request,In)(bool,error){panic(0)}"},
		{"invalid", "107", `import m "github.com/morphtools/morph"
 type In struct{}
 func (In) Validate()error{return m.Invalid("bad","invalid")}
 // morph:GET
 func get(*http.Request,In)(bool,error){panic(0)}`},
		{"bare", "201", "// morph:GET\nfunc get(*http.Request)(uintptr,error){panic(0)}"},
		{"result", "201", "// morph:GET\nfunc get(*http.Request)(**string,error){panic(0)}"},
		{"empty", "202", "// morph:enum\ntype E string\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"grouped", "202", "// morph:enum\ntype (E string)\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"codec", "201", "type E string\nfunc (*E) UnmarshalJSON([]byte)error{return nil}\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"text", "201", "type E string\nfunc (*E) MarshalText()([]byte,error){panic(0)}\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"broken", "002", "// morph:GET\nfunc get(*http.Request)(Missing,error){panic(0)}"},
		{"syntax", "002", "// morph:GET\nfunc get("},
	}
	for _, tc := range tests {
		write(t, root, "app/api/"+tc.dir+"/op.go", "package route\nimport \"net/http\"\n"+tc.src+"\nvar _ *http.Request\n")
	}
	ops, ds := Scan(root)
	if len(ops) > 0 {
		t.Fatal("partial result")
	}
	for _, tc := range tests {
		if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
			return d.Code == "MORPH"+tc.code && d.Source == "app/api/"+tc.dir+"/op.go" && d.Line > 0 && d.Column > 0 && d.Message != "" && d.Fix != ""
		}) {
			t.Errorf("missing diagnostic for %s", tc.dir)
		}
	}
	if t.Failed() {
		t.Logf("%+v", ds)
	}
	_, again := Scan(root)
	if !reflect.DeepEqual(ds, again) {
		t.Fatal("unstable diagnostics")
	}
}

func TestInvalidFields(t *testing.T) {
	root := fixture(t)
	cases := []string{
		"A uintptr", "A complex128", "A []uintptr", "A map[bool]int", "A any", "A *[]byte", "A []B", "A [33]string", "A **string", "A *[]string", "A *map[string]int",
		"A int64 §json:\"x\" morph:\"bigint\"§", "A []uint64 §json:\"x,string\"§", "A float32 §json:\"x,string\"§", "A int8 §json:\"x,string\"§",
		"A float32 §path:\"x\"§", "A int32 §path:\"x\"§", "A [2]int §query:\"x\"§", "A []time.Time §query:\"x\"§",
		"A [][]string §query:\"x\"§", "A []*string §query:\"x\"§", "A []struct{} §query:\"x\"§", "A *[]string §query:\"x\"§",
		"A []int64 §query:\"x\" morph:\"bigint\"§", "A [2]string §json:\"x,omitempty\"§", "A *[]string §json:\"x,omitempty\"§",
		"A string §json:\"x,string\"§", "A string §json:\"x,omitempty\"§", "A []string §json:\"x,omitempty,omitzero\"§", "A struct{} §json:\"x,omitzero\"§",
		"A string §json:\"x\" morph:\"date\"§", "A string §json:\"x\" morph:\"bigint\"§",
		"A uint64 §json:\"x,string\" morph:\"bigint\" morph:\"bigint\"§",
		"A string §json:\"x\" query:\"y\"§", "A string §json:\"\"§", "A string §json:\"x\"§; B bool §query:\"x\"§",
		"A string §query:\"x,optional\"§", "A []string §query:\"x,omitempty\"§", "A *int64 §path:\"x\"§", "A bool §path:\"x\"§",
		"A string §json:\"constructor\"§", "A string §other:\"x\"§", "A string §json:\"x\" json:\"x\"§", "A string §json:x§",
		"A struct{ X bool §query:\"x\"§ } §json:\"a\"§", "B",
	}
	for i, c := range cases {
		if !strings.Contains(c, "§") && c != "B" {
			c += " §json:\"a\"§"
		}
		write(t, root, fmt.Sprintf("app/api/item%d/op.go", i), `package route
import ("net/http"; "time")
var _ time.Time
type B uint8
type Input struct{`+c+`}
// morph:PUT
func put(*http.Request,Input)(string,error){panic(0)}
`)
	}
	_, ds := Scan(root)
	for i, c := range cases {
		if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
			return d.Source == fmt.Sprintf("app/api/item%d/op.go", i) && d.Line == 5 && strings.HasPrefix(d.Code, "MORPH2")
		}) {
			t.Errorf("accepted %s", c)
		}
	}
}

func TestOwnershipAndNamespaces(t *testing.T) {
	root := fixture(t)
	op := func(dir, method, name string) {
		write(t, root, "app/api/"+dir+"/"+name+".go", fmt.Sprintf("package route\nimport \"net/http\"\n// morph:%s\nfunc %s(*http.Request)(bool,error){panic(0)}", method, name))
	}
	op("hello", "GET", "hello")
	write(t, root, "app/api/hello/route.go", "package route\n")
	op("a", "GET", "b")
	op("a/b", "POST", "list")
	op("(first)/posts", "GET", "list")
	op("(second)/posts", "POST", "list")
	op("(third)/posts", "GET", "all")
	_, ds := Scan(root)
	// Two group directories resolve to /api/posts, plus two name conflicts. The folder conflict
	// covers the GET of (first) and (third).
	if len(ds) != 5 {
		t.Fatalf("%+v", ds)
	}
	for _, d := range ds {
		if d.Code != "MORPH103" && (d.Code != "MORPH105" || !strings.Contains(d.Message, ".go:") && !strings.Contains(d.Message, "resolves to /api/posts")) {
			t.Fatal(d)
		}
	}
}

func TestNextRouteConflicts(t *testing.T) {
	op := func(root, dir, method, name string) {
		write(t, root, "app/api/"+dir+"/"+name+".go", fmt.Sprintf("package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:%s\nfunc %s(*http.Request,In)(bool,error){panic(0)}", method, name))
	}
	check := func(root, source, code, message string) {
		t.Helper()
		_, ds := Scan(root)
		if len(ds) != 1 || ds[0].Source != source || ds[0].Code != code || !strings.Contains(ds[0].Message, message) {
			t.Fatalf("%+v", ds)
		}
	}
	root := fixture(t)
	write(t, root, "app/api/(a)/items/list.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){panic(0)}")
	write(t, root, "app/api/(b)/items/save.go", "package route\nimport \"net/http\"\n// morph:POST\nfunc save(*http.Request)(bool,error){panic(0)}")
	check(root, "app/api/(b)/items/save.go", "MORPH105", "Directory app/api/(b)/items resolves to /api/items like app/api/(a)/items.")

	root = fixture(t)
	op(root, "x/[id]", "GET", "read")
	op(root, "x/[slug]/y", "GET", "nested")
	check(root, "app/api/x/[slug]/y/nested.go", "MORPH105", "Segment [slug] conflicts with [id] in app/api/x/[id].")

	// Sibling dynamic folders give one diagnostic, not one more for the URL and the method.
	root = fixture(t)
	op(root, "posts/[id]", "GET", "fetchPost")
	op(root, "posts/[slug]", "GET", "bySlug")
	check(root, "app/api/posts/[slug]/bySlug.go", "MORPH105", "Segment [slug] conflicts with [id] in app/api/posts/[id].")
	if _, ds := Scan(root); ds[0].Fix != "Next.js does not allow different names for dynamic segments at the same level: next dev and next start stop with an error, also when next build passes. Rename the folder [slug] to [id], or move its routes. [id] has 1 operation and [slug] has 1 operation." {
		t.Fatal(ds[0].Fix)
	}

	// The diagnostic points at the name with fewer operations, in either scan order.
	for _, small := range []string{"id", "slug"} {
		root = fixture(t)
		for name, method := range map[string]string{"list": "GET", "rename": "PATCH", "remove": "DELETE", "replace": "PUT"} {
			write(t, root, "app/api/posts/[postId]/"+name+".go", fmt.Sprintf("package route\nimport \"net/http\"\ntype %sInput struct{ PathParams }\n// morph:%s\nfunc %s(*http.Request,%[1]sInput)(bool,error){panic(0)}", name, method, name))
		}
		op(root, "posts/[postId]/comments", "GET", "comments")
		op(root, "posts/["+small+"]", "POST", "other")
		check(root, "app/api/posts/["+small+"]/other.go", "MORPH105", "Segment ["+small+"] conflicts with [postId] in app/api/posts/[postId].")
		if _, ds := Scan(root); !strings.HasSuffix(ds[0].Fix, "Rename the folder ["+small+"] to [postId], or move its routes. [postId] has 5 operations and ["+small+"] has 1 operation.") {
			t.Fatal(ds[0].Fix)
		}
	}

	// Each other name gets one diagnostic that asks for the name with the most operations, the
	// first in scan order on a tie.
	root = fixture(t)
	op(root, "teams/[a]", "GET", "one")
	op(root, "teams/[b]", "GET", "two")
	op(root, "teams/[b]/members", "GET", "members")
	op(root, "teams/[c]", "GET", "three")
	op(root, "teams/[c]/projects", "GET", "projects")
	_, ds := Scan(root)
	got := map[string]string{}
	for _, d := range ds {
		got[d.Source] = d.Message + " " + d.Fix
	}
	const fix = "Next.js does not allow different names for dynamic segments at the same level: next dev and next start stop with an error, also when next build passes. Rename the folder "
	if want := map[string]string{
		"app/api/teams/[a]/one.go":   "Segment [a] conflicts with [b] in app/api/teams/[b]. " + fix + "[a] to [b], or move its routes. [b] has 2 operations and [a] has 1 operation.",
		"app/api/teams/[c]/three.go": "Segment [c] conflicts with [b] in app/api/teams/[b]. " + fix + "[c] to [b], or move its routes. [b] has 2 operations and [c] has 2 operations.",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}

	for _, next := range []string{"route.ts", "route.js", "page.tsx"} {
		root = fixture(t)
		op(root, "x/[id]", "GET", "read")
		write(t, root, "app/api/x/[id]/"+next, "export {}\n")
		check(root, "app/api/x/[id]/read.go", "MORPH103", next+" in the same directory")
	}
	// Files with other extensions are not Next routes or pages: by default, Next.js serves page and
	// route files with the extensions tsx, ts, jsx and js.
	root = fixture(t)
	op(root, "x/[id]", "GET", "read")
	for _, file := range []string{"route.md", "route.mjs", "page.mdx"} {
		write(t, root, "app/api/x/[id]/"+file, "notes\n")
	}
	if _, _, ds, _ := Plan(root, "", nil); len(ds) != 0 {
		t.Fatal(ds)
	}
	write(t, root, "next.config.mjs", "export default { pageExtensions: [\"mdx\"] };\n")
	check(root, "app/api/x/[id]/read.go", "MORPH103", "page.mdx in the same directory")
	// When Morph cannot read the page extensions, it cannot prove the conflict: it warns, and
	// generates the operation.
	write(t, root, "next.config.mjs", "export default { ...(process.env.MDX ? { pageExtensions: [\"mdx\"] } : {}) };\n")
	ops, _, ds, warnings := Plan(root, "", nil)
	if len(ds) != 0 || len(ops) != 1 || len(warnings) != 2 || !strings.HasPrefix(warnings[0], "app/api/x/[id]/read.go:5:6 route.mjs in the same directory conflicts with the generated route.go if Next.js serves it.") || !strings.HasPrefix(warnings[1], "Morph cannot read pageExtensions in next.config.mjs, so it cannot tell whether Next.js serves app/api/x/[id]/page.mdx, which can take URLs of x.read.") {
		t.Fatal(ds, ops, warnings)
	}

	root = fixture(t)
	op(root, "docs/[...slug]/(group)/edit", "PATCH", "edit")
	check(root, "app/api/docs/[...slug]/(group)/edit/edit.go", "MORPH104", `catch-all segment "[...slug]" must be the last URL segment`)
	if _, _, ds, _ := Plan(root, "", nil); len(ds) != 1 || ds[0].Fix != "Next.js requires a catch-all folder to be the last folder of the URL. Move edit out of [...slug]: before it, as in /api/docs/edit/[...slug], or next to it, as in /api/docs/edit." {
		t.Fatal(ds)
	}
	root = fixture(t)
	op(root, "docs/[...slug]/edit/(group)/history", "GET", "history")
	if _, _, ds, _ := Plan(root, "", nil); len(ds) != 1 || ds[0].Fix != "Next.js requires a catch-all folder to be the last folder of the URL. Move edit/history out of [...slug]: before it, as in /api/docs/edit/history/[...slug], or next to it, as in /api/docs/edit/history." {
		t.Fatal(ds)
	}

	root = fixture(t)
	op(root, "docs/[...slug]", "GET", "read")
	op(root, "docs/[...path]/(group)", "POST", "save")
	check(root, "app/api/docs/[...slug]/read.go", "MORPH105", "Segment [...slug] conflicts with [...path] in app/api/docs/[...path]/(group).")

	root = fixture(t)
	op(root, "docs/[...slug]", "GET", "read")
	op(root, "docs/[[...slug]]", "POST", "save")
	check(root, "app/api/docs/[[...slug]]/save.go", "MORPH105", "Segment [[...slug]] conflicts with [...slug] in app/api/docs/[...slug].")

	// An optional catch-all also serves the URL without its segment, in either scan order.
	for _, dir := range []string{"docs/[[...slug]]", "(a)/docs/[[...slug]]"} {
		root = fixture(t)
		op(root, dir, "GET", "read")
		write(t, root, "app/api/docs/list.go", "package route\nimport \"net/http\"\n// morph:POST\nfunc list(*http.Request)(bool,error){panic(0)}")
		_, ds := Scan(root)
		if len(ds) != 1 || ds[0].Code != "MORPH105" || !strings.Contains(ds[0].Message, "Directory app/api/"+dir+" also serves /api/docs, the URL of app/api/docs.") {
			t.Fatalf("%s: %+v", dir, ds)
		}
	}

	// Next.js stops the build on a route that Morph does not manage with the URL of an operation
	// folder, in another route group or a parallel route slot, or at the URL of an optional
	// catch-all.
	list := "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){panic(0)}"
	for _, tc := range []struct{ dir, file, message string }{
		{"go/[...slug]", "app/(archive)/api/go/[...slug]/route.js", "Directory app/api/go/[...slug] resolves to /api/go/[...slug] like app/(archive)/api/go/[...slug]/route.js."},
		{"go/[...slug]", "app/(archive)/api/go/[...path]/route.go", "Directory app/api/go/[...slug] resolves to /api/go/[...slug] like app/(archive)/api/go/[...path]/route.go."},
		{"go/[id]", "app/api/@modal/go/[slug]/page.tsx", "Directory app/api/go/[id] resolves to /api/go/[id] like app/api/@modal/go/[slug]/page.tsx."},
		{"go/[[...slug]]", "app/(a)/api/go/route.ts", "Directory app/api/go/[[...slug]] also serves /api/go, the URL of app/(a)/api/go/route.ts."},
		{"go", "app/(a)/api/go/[[...rest]]/route.ts", "app/(a)/api/go/[[...rest]]/route.ts also serves /api/go, the URL of app/api/go."},
	} {
		root = fixture(t)
		if tc.dir == "go" {
			write(t, root, "app/api/go/list.go", list)
		} else {
			op(root, tc.dir, "GET", "list")
		}
		write(t, root, tc.file, "export {}\n")
		check(root, "app/api/"+tc.dir+"/list.go", "MORPH105", tc.message)
	}
	// next build passes, but next dev and next start stop on another name for a dynamic segment at
	// the same level, or a catch-all next to an optional catch-all, also in another route group.
	for _, tc := range []struct{ dir, file, message string }{
		{"go/[id]/edit", "app/api/go/[slug]/view/route.ts", "Segment [id] conflicts with [slug] in app/api/go/[slug]/view/route.ts."},
		{"go/[id]", "app/(a)/api/go/[slug]/view/page.tsx", "Segment [id] conflicts with [slug] in app/(a)/api/go/[slug]/view/page.tsx."},
		{"go/[[...slug]]", "app/(a)/api/go/[...rest]/route.ts", "Segment [[...slug]] conflicts with [...rest] in app/(a)/api/go/[...rest]/route.ts."},
		{"go/[...slug]", "app/api/go/[[...slug]]/route.go", "Segment [...slug] conflicts with [[...slug]] in app/api/go/[[...slug]]/route.go."},
	} {
		root = fixture(t)
		op(root, tc.dir, "GET", "list")
		write(t, root, tc.file, map[bool]string{true: "package route\n", false: "export {}\n"}[strings.HasSuffix(tc.file, ".go")])
		check(root, "app/api/"+tc.dir+"/list.go", "MORPH105", tc.message)
	}
	// A page with another extension is no route. With unknown page extensions, Morph reports no
	// conflict with a page or route file that it cannot prove.
	root = fixture(t)
	op(root, "go/[[...slug]]", "GET", "list")
	write(t, root, "app/(a)/api/go/[...rest]/route.ts", "export {}\n")
	write(t, root, "app/(b)/api/go/[[...slug]]/page.mdx", "notes\n")
	write(t, root, "next.config.mjs", "export default withMDX({ pageExtensions: [\"tsx\", \"ts\", \"mdx\"] });\n")
	if ops, _, ds, _ := Plan(root, "", nil); len(ds) != 0 || len(ops) != 1 || ops[0].Competitors != nil {
		t.Fatal(ds, ops)
	}
	// Next.js serves [name] and a catch-all at one level, and two names at one level in folders
	// with different parents.
	root = fixture(t)
	op(root, "go/[id]", "GET", "list")
	write(t, root, "app/api/go/[...rest]/route.ts", "export {}\n")
	write(t, root, "app/api/other/[slug]/route.ts", "export {}\n")
	write(t, root, "app/api/go/x/[slug]/route.ts", "export {}\n")
	if ops := valid(t, root); len(ops) != 1 || ops[0].Competitors != nil {
		t.Fatal(ops)
	}

	// Next.js allows [name] and a catch-all at one level, and a route at the URL of a catch-all.
	root = fixture(t)
	op(root, "docs/[id]", "GET", "byId")
	op(root, "docs/[...slug]", "GET", "bySlug")
	write(t, root, "app/api/docs/list.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){panic(0)}")
	if ops := valid(t, root); len(ops) != 3 {
		t.Fatal(ops)
	}
}

func TestCatchAll(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/docs/[...slug]/read.go", `package route
import "net/http"
type ReadInput struct {
 PathParams
 Lang *string §query:"lang"§
}
// morph:GET
func read(r *http.Request, in ReadInput) ([]string, error) { return ParamValues(r, "slug"), nil }
`)
	write(t, root, "app/api/(files)/files/[[...path]]/list.go", `package route
import "net/http"
type ListInput struct {
 Path []string §path:"path"§
}
// morph:GET
func list(r *http.Request, in ListInput) ([]string, error) { return in.Path, nil }
`)
	ops := valid(t, root)
	if len(ops) != 2 {
		t.Fatal(ops)
	}
	docs, files := ops[0], ops[1]
	if docs.Name != "docs.read" || docs.Path != "/api/docs/[...slug]" || !slices.Equal(docs.Params, []contract.Param{{Name: "slug", CatchAll: true}}) {
		t.Fatalf("%+v", docs)
	}
	if files.Name != "files.list" || files.Path != "/api/files/[[...path]]" || files.Params != nil {
		t.Fatalf("%+v", files)
	}
	want := contract.Type{Kind: "slice", Elem: &contract.Type{Kind: "string"}}
	if f := docs.Input.Fields[0]; f.Name != "slug" || f.Source != "path" || f.Optional || !reflect.DeepEqual(f.Type, want) {
		t.Fatalf("%+v", f)
	}
	if f := files.Input.Fields[0]; f.Name != "path" || f.Source != "path" || !f.Optional || !reflect.DeepEqual(f.Type, want) {
		t.Fatalf("%+v", f)
	}
}

func TestCompetitors(t *testing.T) {
	root := fixture(t)
	op := func(dir, name string) {
		write(t, root, "app/api/"+dir+"/"+name+".go", fmt.Sprintf("package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc %s(*http.Request,In)(bool,error){panic(0)}", name))
	}
	op("docs/[...slug]", "bySlug")
	op("docs/[id]", "byId")
	op("docs/[id]/edit", "edit")
	write(t, root, "app/api/docs/search/search.go", "package route\nimport \"net/http\"\n// morph:POST\nfunc search(*http.Request)(bool,error){panic(0)}")
	op("guides/[[...slug]]", "list")
	op("parent/[org]/[...slug]", "pages")
	// Next.js also serves routes and pages that Morph does not manage.
	write(t, root, "app/api/docs/(group)/handwritten/route.go", "package route\n")
	write(t, root, "app/api/docs/write/route.ts", "export {}\n")
	write(t, root, "app/api/guides/[topic]/page.tsx", "export {}\n")
	write(t, root, "app/api/parent/root/stats/route.ts", "export {}\n")
	// Next.js serves no URL for a private folder or a folder without a route.
	write(t, root, "app/api/docs/_private/route.ts", "export {}\n")
	write(t, root, "app/api/docs/notes/readme.md", "notes\n")
	got := map[string][]string{}
	twoItems := map[string]bool{}
	for _, op := range valid(t, root) {
		got[op.Name] = op.Competitors
		if op.Input == nil {
			continue
		}
		for _, f := range op.Input.Fields {
			if f.MinItems == 2 {
				twoItems[op.Name] = true
			}
		}
	}
	want := map[string][]string{
		"docs.bySlug":        {"/api/docs/handwritten", "/api/docs/search", "/api/docs/write", "/api/docs/[id]", "/api/docs/[id]/edit"},
		"docs.byId":          {"/api/docs/handwritten", "/api/docs/search", "/api/docs/write"},
		"docs.edit.edit":     nil,
		"docs.search.search": nil,
		"guides.list":        {"/api/guides/[topic]"},
		"parent.pages":       {"/api/parent/root/stats"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if !reflect.DeepEqual(twoItems, map[string]bool{"docs.bySlug": true, "guides.list": true}) {
		t.Fatal(twoItems)
	}
}

func TestNextRoutes(t *testing.T) {
	setup := func(config string) string {
		root := fixture(t)
		if config != "" {
			write(t, root, "next.config.ts", config)
		}
		write(t, root, "app/api/items/[...rest]/list.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc list(*http.Request,In)(bool,error){panic(0)}")
		// Next.js serves these folder names, also when Morph cannot name an operation folder so.
		for _, file := range []string{"2026/route.ts", "v1.0/route.ts", "foo_bar/route.js", "then/page.jsx", "%5Fsecret/route.ts", "[post-id]/edit/route.ts", ".dot/route.ts", "@slot/preview/page.jsx", "(.)photo/page.tsx", "note/page.mdx", "old/route.mjs"} {
			write(t, root, "app/api/items/"+file, "export {}\n")
		}
		write(t, root, "app/(shop)/api/items/search/page.jsx", "export {}\n")
		write(t, root, "app/api/items/go/route.go", "package route\n")
		// Next.js serves the routes in dot folders, vendor and node_modules, also outside the
		// API folder.
		write(t, root, "app/api/items/.hidden/route.go", "package route\n")
		write(t, root, "app/(shop)/api/items/.well-known/route.js", "export {}\n")
		write(t, root, "app/(shop)/api/items/vendor/page.tsx", "export {}\n")
		write(t, root, "app/(shop)/api/items/node_modules/x/route.go", "package route\n")
		// Next.js serves nothing in a private folder.
		write(t, root, "app/api/items/_private/route.ts", "export {}\n")
		write(t, root, "app/api/items/_lib/deep/route.go", "package route\n")
		write(t, root, "app/(shop)/_lib/api/items/x/route.ts", "export {}\n")
		return root
	}
	competitors := func(root string) []string {
		t.Helper()
		ops, _, ds, warnings := Plan(root, "", nil)
		if len(ds) > 0 || len(ops) != 1 {
			t.Fatal(ds, ops)
		}
		if len(warnings) > 0 {
			return append([]string{"warning"}, ops[0].Competitors...)
		}
		return ops[0].Competitors
	}
	served := []string{"/api/items/(.)photo", "/api/items/.dot", "/api/items/.hidden", "/api/items/.well-known", "/api/items/2026", "/api/items/_secret", "/api/items/foo_bar", "/api/items/go", "/api/items/node_modules/x", "/api/items/preview", "/api/items/search", "/api/items/then", "/api/items/v1.0", "/api/items/vendor", "/api/items/[post-id]/edit"}
	if got := competitors(setup("")); !slices.Equal(got, served) {
		t.Fatalf("%q", got)
	}
	// Next.js serves only the page and route files with a page extension of the config.
	got := competitors(setup("export default { pageExtensions: [\"tsx\", \"ts\", \"jsx\", \"js\", \"mdx\", \"mjs\"] };\n"))
	if want := []string{"/api/items/(.)photo", "/api/items/.dot", "/api/items/.hidden", "/api/items/.well-known", "/api/items/2026", "/api/items/_secret", "/api/items/foo_bar", "/api/items/go", "/api/items/node_modules/x", "/api/items/note", "/api/items/old", "/api/items/preview", "/api/items/search", "/api/items/then", "/api/items/v1.0", "/api/items/vendor", "/api/items/[post-id]/edit"}; !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if got := competitors(setup("export default { pageExtensions: [\"page.tsx\"] };\n")); !slices.Equal(got, []string{"/api/items/.hidden", "/api/items/go", "/api/items/node_modules/x"}) {
		t.Fatalf("%q", got)
	}
	// When Morph cannot read the page extensions, it warns and does not check calls against the
	// page and route files.
	if got := competitors(setup("export default { pageExtensions: extensions };\n")); !slices.Equal(got, []string{"warning", "/api/items/.hidden", "/api/items/go", "/api/items/node_modules/x"}) {
		t.Fatalf("%q", got)
	}
	// A config that Morph cannot read changes nothing when no page or route file can take URLs of an
	// operation, as in most apps whose config a plugin wraps.
	root := fixture(t)
	write(t, root, "next.config.ts", "export default withPlugin({});\n")
	write(t, root, "app/api/items/list.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){panic(0)}")
	write(t, root, "app/page.tsx", "export {}\n")
	write(t, root, "app/api/other/route.ts", "export {}\n")
	if ops, _, ds, warnings := Plan(root, "", nil); len(ds) > 0 || len(ops) != 1 || len(warnings) != 0 {
		t.Fatal(ds, ops, warnings)
	}
	// The same for a config file that Morph cannot read.
	root = setup("export default {};\n")
	if err := os.Chmod(filepath.Join(root, "next.config.ts"), 0); err != nil {
		t.Fatal(err)
	}
	if got := competitors(root); os.Getuid() != 0 && !slices.Equal(got, []string{"warning", "/api/items/.hidden", "/api/items/go", "/api/items/node_modules/x"}) {
		t.Fatalf("%q", got)
	}
}

// Next.js reads next.config.mts only when Node.js supports TypeScript, and the config of a parent
// directory otherwise, so Morph uses the settings only when both files give the same values.
func TestTypeScriptConfigFallback(t *testing.T) {
	outer := t.TempDir()
	root := fixtureAt(t, filepath.Join(outer, "web"))
	write(t, root, "app/api/[id]/list.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc list(*http.Request,In)(bool,error){panic(0)}")
	write(t, root, "app/api/items/route.jsx", "export {}\n")
	write(t, outer, "next.config.mjs", "export default { pageExtensions: [\"jsx\"] };\n")
	write(t, root, "next.config.mts", "export default { pageExtensions: [\"tsx\"] };\n")
	ops, _, ds, warnings := Plan(root, "", nil)
	if len(ds) > 0 || len(ops) != 1 || len(warnings) != 2 || !strings.HasPrefix(warnings[0], "Next.js reads next.config.mts only when Node.js supports TypeScript, and ../next.config.mjs otherwise.") || !strings.HasPrefix(warnings[1], "Morph cannot read pageExtensions in next.config.mts, so it cannot tell whether Next.js serves app/api/items/route.jsx") {
		t.Fatal(ds, ops, warnings)
	}
	write(t, root, "next.config.mts", "export default { pageExtensions: [\"jsx\"] };\n")
	if ops, _, ds, warnings := Plan(root, "", nil); len(ds) > 0 || len(ops) != 1 || len(warnings) != 0 || !slices.Equal(ops[0].Competitors, []string{"/api/items"}) {
		t.Fatal(ds, ops, warnings)
	}
}

func TestNameDiagnostics(t *testing.T) {
	root := fixture(t)
	tests := []struct{ dir, file, code, message, fix string }{
		{"intl/[...café]", "get", "104", `Invalid parameter [...café]: "café" has the non-ASCII character 'é'.`, "Rename the folder to [...slug] or another ASCII identifier"},
		{"special/[[...toString]]", "get", "104", "Invalid parameter [[...toString]]: toString is a reserved JavaScript name.", "Rename the folder to [[...slug]]"},
		{"ctor/[...constructor]", "get", "104", "constructor is a reserved JavaScript name.", "[...slug]"},
		{"proto/[__proto__]", "get", "104", "__proto__ is a reserved JavaScript name.", "Rename the folder to [id]"},
		{"value/[valueOf]", "get", "104", "valueOf is a reserved JavaScript name.", "[id]"},
		{"dash/[post-id]", "get", "104", `"post-id" has the character '-'.`, "[id]"},
		{"dup/[id]/x/[id]", "get", "104", "Duplicate parameter [id]: an earlier folder of this route has the name id.", "its own name"},
		{"query", "get", "203", `field name "toString" is a reserved JavaScript name`, `Rename the query parameter, for example query:"toStringValue".`},
		{"body", "get", "203", `field name "hasOwnProperty" is a reserved JavaScript name`, `Rename the JSON field, for example json:"hasOwnPropertyValue".`},
		{"pathtag/[id]", "get", "203", `field name "constructor" is a reserved JavaScript name`, `Rename the dynamic folder and the path parameter, for example [constructorValue] and path:"constructorValue".`},
	}
	for _, tc := range tests {
		input := "PathParams"
		switch tc.dir {
		case "query":
			input = "A *string §query:\"toString\"§"
		case "body":
			input = "A *string §json:\"hasOwnProperty,omitempty\"§"
		case "pathtag/[id]":
			input = "A string §path:\"constructor\"§"
		}
		write(t, root, "app/api/"+tc.dir+"/"+tc.file+".go", "package route\nimport \"net/http\"\ntype In struct{ "+input+" }\n// morph:PUT\nfunc get(*http.Request, In)(bool,error){panic(0)}\n")
	}
	// A Go keyword is a valid parameter: its Go field starts with an upper case letter.
	write(t, root, "app/api/kw/[...type]/get.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc get(*http.Request, In)([]string,error){return nil,nil}\n")
	_, ds := Scan(root)
	for _, tc := range tests {
		if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
			return d.Code == "MORPH"+tc.code && d.Source == "app/api/"+tc.dir+"/"+tc.file+".go" && strings.Contains(d.Message, tc.message) && strings.Contains(d.Fix, tc.fix)
		}) {
			t.Errorf("missing diagnostic for %s", tc.dir)
		}
	}
	if slices.ContainsFunc(ds, func(d contract.Diagnostic) bool { return strings.HasPrefix(d.Source, "app/api/kw/") }) {
		t.Error("rejected [...type]")
	}
	if t.Failed() {
		t.Logf("%+v", ds)
	}
}

func TestRenamedFolderHint(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/docs/[...path]/bySlug.go", `package route
import ("net/http"; "strings")
type In struct{ PathParams }
// morph:GET
func bySlug(r *http.Request, in In) (string, error) { return strings.Join(in.Slug, "/") + in.Lang, nil }
`)
	_, ds := Scan(root)
	if len(ds) != 2 {
		t.Fatalf("%+v", ds)
	}
	// The hint comes once per folder, on the first error. Each use of an old field is an error.
	for i, d := range ds {
		hint := d.Fix == "The dynamic folder names set the fields of PathParams: Path from [...path]. Use these field names, or rename the folder."
		if d.Code != "MORPH002" || hint != (i == 0) {
			t.Fatalf("%+v", ds)
		}
	}

	// The hint is only for PathParams and the types that embed it, not for a typo in a selector
	// of another type.
	root = fixture(t)
	write(t, root, "app/api/docs/[...path]/bySlug.go", `package route
import "net/http"
type In struct{ PathParams }
type Other struct{ Name string }
// morph:GET
func bySlug(r *http.Request, in In) (string, error) { return r.Methdo + Other{}.Title + in.PathParams.Slug[0], nil }
`)
	_, ds = Scan(root)
	hints := map[string]bool{}
	for _, d := range ds {
		hints[d.Message] = strings.HasPrefix(d.Fix, "The dynamic folder names")
	}
	want := map[string]bool{
		"r.Methdo undefined (type *http.Request has no field or method Methdo)":      false,
		"Other{}.Title undefined (type Other has no field or method Title)":          false,
		"in.PathParams.Slug undefined (type PathParams has no field or method Slug)": true,
	}
	if !reflect.DeepEqual(hints, want) {
		t.Fatalf("%v", hints)
	}
}

func TestCatchAllDiagnostics(t *testing.T) {
	root := fixture(t)
	tests := []struct{ dir, code, message, input string }{
		{"string/[...slug]", "102", `Path field "slug" of get does not match the segment [...slug].`, `Slug string §path:"slug"§`},
		{"slice/[id]", "102", `Path field "id" of get does not match the segment [id].`, `ID []string §path:"id"§`},
		{"ints/[...slug]", "201", "invalid catch-all path type.", `Slug []int32 §path:"slug"§`},
		{"named/[[...slug]]", "201", "invalid catch-all path type.", `Slug Slugs §path:"slug"§`},
		{"pointers/[...slug]", "201", "invalid catch-all path type.", `Slug []*string §path:"slug"§`},
		{"reserved/[...slug]", "103", "ParamValues conflicts with the helper that Next.js generates", `PathParams`},
	}
	for _, tc := range tests {
		src := "package route\nimport \"net/http\"\ntype Slugs []string\ntype In struct{ " + tc.input + " }\n// morph:GET\nfunc get(*http.Request, In)(bool,error){panic(0)}\n"
		if strings.HasPrefix(tc.dir, "reserved") {
			src += "func ParamValues(*http.Request, string) []string { return nil }\n"
		}
		write(t, root, "app/api/"+tc.dir+"/op.go", src)
	}
	_, ds := Scan(root)
	for _, tc := range tests {
		if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
			return d.Code == "MORPH"+tc.code && d.Source == "app/api/"+tc.dir+"/op.go" && strings.Contains(d.Message, tc.message) && d.Fix != ""
		}) {
			t.Errorf("missing diagnostic for %s", tc.dir)
		}
	}
	if t.Failed() {
		t.Logf("%+v", ds)
	}
}

func TestBuildSelectionAndSymlink(t *testing.T) {
	t.Setenv("GOFLAGS", "-tags=feature")
	root := fixture(t)
	write(t, root, "app/api/selected.go", `//go:build feature

package route
import "net/http"
// morph:GET
func hello(*http.Request)(bool,error){return true,nil}
`)
	write(t, root, "app/api/ignored.go", "//go:build !feature\n\ninvalid")
	if ops := valid(t, root); len(ops) != 1 {
		t.Fatal(ops)
	}
	if err := os.Symlink("missing.go", filepath.Join(root, "app/api/route.go")); err != nil {
		t.Skip(err)
	}
	// The scan does not read a linked Go file, also not as a handwritten route.go: the commands
	// refuse it first with a link diagnostic, see output.CheckLinks.
	if _, ds := Scan(root); len(ds) != 0 {
		t.Fatal(ds)
	}
}

// Next.js serves a page or route file that is a link to a regular file, and leaves a link without a
// target out of next build, see layout.RouteFile.
func TestSymlinkedNextRoutes(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/items/[id]/read.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc read(*http.Request,In)(bool,error){panic(0)}")
	write(t, root, "shared/route.ts", "export {}\n")
	link := func(target, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skip(err)
		}
	}
	link("../../../../shared/route.ts", "app/api/items/search/route.ts")
	link("missing.ts", "app/api/items/dangling/route.ts")
	// next build serves the routes in a linked folder, but next dev stops answering, so Morph does
	// not follow it.
	link("../../../shared", "app/api/items/folder")
	ops, _, ds, warnings := Plan(root, "", nil)
	if len(ds) > 0 || len(warnings) > 0 || len(ops) != 1 || !slices.Equal(ops[0].Competitors, []string{"/api/items/search"}) {
		t.Fatal(ds, warnings, ops)
	}
	// Next to an operation, a link to a regular file conflicts with the generated route.go, and a
	// link without a target does not.
	link("missing.ts", "app/api/items/[id]/route.ts")
	if _, ds := Scan(root); len(ds) != 0 {
		t.Fatal(ds)
	}
	write(t, root, "app/api/items/[id]/missing.ts", "export {}\n")
	if _, ds := Scan(root); len(ds) != 1 || ds[0].Code != "MORPH103" {
		t.Fatal(ds)
	}
}

func TestImportedNestedDiagnostic(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/handler.go", `package route
import "net/http"
import "example.test/app/models"
// morph:GET
func get(*http.Request)(models.Post,error){panic(0)}`)
	write(t, root, "models/models.go", `package models
type Post struct{ Author *Author §json:"author"§ }
type Author struct{
 ID uintptr §json:"id"§
}`)
	_, ds := Scan(root)
	if len(ds) != 1 || ds[0].Source != "models/models.go" || ds[0].Line != 4 || !strings.Contains(ds[0].Message, "Post.Author.ID") {
		t.Fatalf("%+v", ds)
	}
}

func TestSourceErrors(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/handler.go", `package route
import "net/http"
import "example.test/app/models"
// morph:GET
func get(*http.Request)(models.Post,error){panic(0)}`)
	if _, ds := Scan(root); len(ds) == 0 || ds[0].Code != "MORPH002" {
		t.Fatal(ds)
	}
	write(t, root, "models/models.go", "package models\ntype Post string")
	if ops := valid(t, root); len(ops) != 1 || ops[0].Output.Identity != "example.test/app/models.Post" {
		t.Fatal(ops)
	}
}

func TestPathParamsConflicts(t *testing.T) {
	for _, fields := range []string{"*PathParams", "PathParams §json:\"params\"§", "PathParams; ID string §query:\"other\"§", "*Other", "PathParams; Other", "PathParams; Other string §query:\"id\"§"} {
		t.Run(fields, func(t *testing.T) {
			root := fixture(t)
			write(t, root, "app/api/products/[id]/read.go", `package route
import "net/http"
type Other struct { ID string §path:"id"§ }
type Input struct { `+fields+` }
// morph:GET
func read(r *http.Request,in Input)(string,error){return "",nil}
`)
			if _, ds := Scan(root); len(ds) == 0 {
				t.Fatal("accepted invalid embedding")
			}
		})
	}
}

func TestFilenameRenamesOnlyPrivateContractModels(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/products/[id]/getProduct.go", `package route
import "net/http"
type ByIDInput struct { PathParams }
type ByIdResult struct { Name string §json:"name"§ }
// morph:GET
func byId(r *http.Request,in ByIDInput)(ByIdResult,error){return ByIdResult{Name:in.ID},nil}
`)
	write(t, root, "app/api/products/[id]/save.go", `package route
import "net/http"
type SaveInput struct { PathParams }
type Saved struct { Items []ByIdResult §json:"items"§ }
// morph:POST
func save(r *http.Request,in SaveInput)(Saved,error){return Saved{},nil}
`)
	ops := valid(t, root)
	if len(ops) != 2 || ops[0].Name != "products.getProduct" || ops[0].Input.Name != "GetProductInput" || ops[0].Output.Name != "ByIdResult" || ops[1].Output.Name != "Saved" {
		t.Fatal(ops)
	}
}

func TestOperationFilenameDiagnostics(t *testing.T) {
	for name, message := range map[string]string{
		"bad-name":    `Invalid operation filename "bad-name.go": "bad-name" has the character '-'.`,
		"func":        `Invalid operation filename "func.go": func is a Go keyword.`,
		"range":       `Invalid operation filename "range.go": range is a Go keyword.`,
		"string":      `Invalid operation filename "string.go": string is a predeclared Go identifier.`,
		"constructor": `Invalid operation filename "constructor.go": constructor is a reserved JavaScript name.`,
		"then":        `Invalid operation filename "then.go": then is a reserved JavaScript name.`,
		"params":      `Invalid operation filename "params.go": Morph generates params.go for PathParams.`,
		"morphGET":    `Invalid operation filename "morphGET.go": morphGET is reserved for the generated route.go.`,
		"café":        `Invalid operation filename "café.go": "café" has the non-ASCII character 'é'.`,
	} {
		root := fixture(t)
		write(t, root, "app/api/items/"+name+".go", "package route\nimport \"net/http\"\n// morph:GET\nfunc hello(*http.Request)(bool,error){return true,nil}")
		if _, edits, ds, _ := Plan(root, "", nil); len(ds) == 0 || ds[0].Code != "MORPH104" || !strings.Contains(ds[0].Message, message) || len(edits) != 0 {
			t.Fatal(name, edits, ds)
		} else if name == "params" != strings.Contains(ds[0].Fix, "params.operation.go") {
			// Only params.go can keep its name with the .operation suffix. A keyword cannot.
			t.Fatal(name, ds[0].Fix)
		}
	}
	root := fixture(t)
	write(t, root, "app/api/constructor/hello.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc hello(*http.Request)(bool,error){return true,nil}")
	if _, _, ds, _ := Plan(root, "", nil); len(ds) != 1 || ds[0].Message != `Unsafe namespace "constructor": constructor is a reserved JavaScript name.` {
		t.Fatal(ds)
	}
	root = fixture(t)
	write(t, root, "app/api/combined.go", `package route
import "net/http"
// morph:GET
func hello(*http.Request)(bool,error){return true,nil}
// morph:POST
func save(*http.Request)(bool,error){return true,nil}
`)
	if _, edits, ds, _ := Plan(root, "", nil); len(ds) != 1 || ds[0].Code != "MORPH105" || len(edits) != 0 {
		t.Fatal(edits, ds)
	}
}

func TestGoWorkspace(t *testing.T) {
	root := fixture(t)
	write(t, root, "go.work", "go 1.27\n\nuse (\n\t./sdk\n\t.\n)\n")
	write(t, root, "app/api/hello.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc hello(*http.Request)(bool,error){return true,nil}")
	if ops := valid(t, root); len(ops) != 1 || ops[0].Name != "hello" {
		t.Fatal(ops)
	}
	if _, err := appModule([]byte(`{"Path":"a","Dir":"/w/a"}{"Path":"b","Dir":"/w/b"}`), "/w/c"); err == nil {
		t.Fatal("accepted a workspace without the app module")
	}
	if m, err := appModule([]byte(`{"Path":"w","Dir":"/w"}{"Path":"web","Dir":"/w/apps/web"}`), "/w/apps/web/"); err != nil || m.Path != "web" {
		t.Fatal(m, err)
	}
}

func TestElementAndNumberDiagnostics(t *testing.T) {
	cases := []struct{ field, message, fix string }{
		{"A json.Number §json:\"a\"§", "json.Number has no exact TypeScript type.", "float64"},
		{"A uintptr §json:\"a\"§", "Input.A: unsupported scalar uintptr.", "float32 or float64"},
		{"A []int64 §json:\"a,string\"§", "string option does not apply to elements", "struct elements with a field such as Value int64 §json:\"value,string\"§"},
		{"A [2]uint §json:\"a,string\"§", "string option does not apply to elements", "Remove the option to send the elements as JSON numbers"},
		{"A float32 §json:\"a,string\"§", "Input.A: unexpected JSON string option.", "only for int, int64, uint and uint64"},
		{"A int64 §json:\"a\" morph:\"bigint\"§", "Input.A: morph:\"bigint\" requires the JSON string option.", "json:\"id,string\" morph:\"bigint\""},
		{"A []int §json:\"a\" morph:\"bigint\"§", "conversion bigint does not apply to elements", "morph:\"bigint\"§"},
		{"A float32 §path:\"a\"§", "Input.A: invalid path type.", "int, int64, uint or uint64"},
		{"A []time.Time §json:\"a\" morph:\"date\"§", "conversion date does not apply to elements", "Value time.Time §json:\"value\" morph:\"date\"§"},
		{"A []int64 §json:\"a\" morph:\"bigint\"§", "conversion bigint does not apply to elements", "morph:\"bigint\"§"},
		{"A []string §json:\"a\" morph:\"date\"§", "Input.A: morph:\"date\" applies only to a time.Time JSON field.", "change the field type to time.Time"},
		{"A []string §json:\"a\" morph:\"bigint\"§", "Input.A: morph:\"bigint\" applies only to an int, int64, uint or uint64 field.", "int64 or uint64"},
		{"A string §json:\"a\" morph:\"uuid\"§", "Input.A: unknown conversion uuid.", "Use morph:\"bigint\", morph:\"date\", morph:\"base64\" or morph:\"string\"."},
	}
	for _, c := range cases {
		t.Run(c.field, func(t *testing.T) {
			root := fixture(t)
			write(t, root, "app/api/op.go", `package route
import ("encoding/json"; "net/http"; "time")
var _ json.Number
var _ time.Time
type Input struct{ `+c.field+` }
// morph:PUT
func put(*http.Request,Input)(string,error){panic(0)}
`)
			_, ds := Scan(root)
			fix := strings.ReplaceAll(c.fix, "§", "`")
			if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
				return d.Code == "MORPH201" && strings.Contains(d.Message, c.message) && strings.Contains(d.Fix, fix) && !strings.Contains(d.Fix, `json:",string"`)
			}) {
				t.Fatalf("%+v", ds)
			}
		})
	}
}

func TestURLNumberDiagnostics(t *testing.T) {
	for _, source := range []string{"path", "query"} {
		for _, tc := range []struct{ typ, tag, message, fix string }{
			{"json.Number", "", "json.Number has no exact TypeScript type.", "Use string for text"},
			{"uintptr", "", "unsupported scalar uintptr.", "Use string"},
			{"complex64", "", "unsupported scalar complex64.", "Use string"},
			{"complex128", "", "unsupported scalar complex128.", "Use string"},
			{"string", ` morph:"bigint"`, `morph:"bigint" applies only`, "change the field type to int64 or uint64."},
		} {
			t.Run(source+"/"+tc.typ, func(t *testing.T) {
				root := fixture(t)
				dir := "app/api/"
				typ := tc.typ
				if source == "path" {
					dir += "[a]/"
				} else {
					typ = "*" + typ
				}
				write(t, root, dir+"op.go", `package route
import ("encoding/json"; "net/http")
var _ json.Number
type Input struct{ A `+typ+` §`+source+`:"a"`+tc.tag+`§ }
// morph:GET
func get(*http.Request,Input)(string,error){panic(0)}
`)
				_, ds := Scan(root)
				if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
					return d.Code == "MORPH201" && strings.Contains(d.Message, tc.message) && strings.Contains(d.Fix, tc.fix) && !strings.Contains(d.Fix, ",string")
				}) {
					t.Fatalf("%+v", ds)
				}
			})
		}
	}
}

func TestURLOptionDiagnostics(t *testing.T) {
	for _, tc := range []struct{ field, message, fix string }{
		{"A *int64 §query:\"a,string\"§", `Input.A: invalid or duplicate query option "string"`, `Remove the option: a query tag takes only the name. For integers above 2^53-1, add morph:"bigint" (TypeScript bigint) or use a Go string field.`},
		{"A int64 §path:\"a,string\"§", `Input.A: invalid or duplicate path option "string"`, `Remove the option: a path tag takes only the name. For integers above 2^53-1, add morph:"bigint"`},
		{"A *string §query:\"a,omitempty\"§", `invalid or duplicate query option "omitempty"`, "For an optional query field, use a pointer."},
	} {
		t.Run(tc.field, func(t *testing.T) {
			root := fixture(t)
			write(t, root, "app/api/[a]/op.go", `package route
import "net/http"
type Input struct{ `+tc.field+` }
// morph:GET
func get(*http.Request,Input)(string,error){panic(0)}
`)
			_, ds := Scan(root)
			if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
				return d.Code == "MORPH203" && strings.Contains(d.Message, tc.message) && strings.Contains(d.Fix, tc.fix)
			}) {
				t.Fatalf("%+v", ds)
			}
		})
	}
}

// A list is never null. A JSON list with omitempty or omitzero and a query list are optional:
// a missing key is nil.
func TestOptionalLists(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/op.go", `package route
import "net/http"
// morph:enum
type State string
const A State = "a"
type Tags []string
type Note struct{ Tags []State §json:"tags,omitempty"§ }
type Input struct{
 Tags []string §json:"tags,omitempty"§
 Named Tags §json:"named,omitzero"§
 Note *Note §json:"note,omitzero"§
 Notes []Note §json:"notes"§
 IDs []int64 §query:"id"§
 States []State §query:"state"§
}
// morph:PATCH
func patch(*http.Request,Input)(Note,error){panic(0)}
`)
	ops := valid(t, root)
	f := ops[0].Input.Fields
	if note := f[2]; !note.Optional || note.Type.Nullable || note.Type.Kind != "struct" {
		t.Errorf("%+v", note)
	}
	f = slices.Delete(f, 2, 3)
	for i, source := range []string{"json", "json", "json", "query", "query"} {
		if f[i].Source != source || f[i].Type.Kind != "slice" || f[i].Optional != (i != 2) || f[i].Type.Nullable {
			t.Errorf("%d: %+v", i, f[i])
		}
	}
	if e := f[3].Type.Elem; e.Kind != "int64" || e.Text || e.Nullable {
		t.Errorf("%+v", e)
	}
	if e := f[4].Type.Elem; e.Kind != "enum" || !slices.Equal(e.Values, []string{"a"}) {
		t.Errorf("%+v", e)
	}
	if out := ops[0].Output.Fields[0]; !out.Optional || out.Type.Nullable || out.Type.Elem.Kind != "enum" {
		t.Errorf("%+v", out)
	}
}

func TestListDiagnostics(t *testing.T) {
	for _, tc := range []struct{ field, message, fix string }{
		{"A string §json:\"a,omitempty\"§", "Input.A: omitempty and omitzero require a pointer, a slice or a map.", "Use a single pointer such as *string, a slice such as []string, a map such as map[string]string, or remove the option."},
		{"A string §json:\"a,omitzero\"§", "Input.A: omitempty and omitzero require a pointer, a slice or a map.", "or remove the option."},
		{"A [2]string §json:\"a,omitempty\"§", "Input.A: omitempty and omitzero require a pointer, a slice or a map.", "a slice such as []string"},
		{"A *[]string §json:\"a,omitempty\"§", "Input.A: pointer to slice.", "Use the slice without the pointer. For an optional JSON list, add omitzero, such as []string with json:\"tags,omitzero\"."},
		{"A *[]string §query:\"a\"§", "Input.A: pointer to slice.", "Use the slice without the pointer. A query list is always optional."},
		{"A []time.Time §query:\"a\"§", "Input.A: invalid query list item type.", "Use a slice of a supported scalar, such as []string or []int64."},
		{"A []*string §query:\"a\"§", "Input.A: invalid query list item type.", "such as []string or []int64"},
		{"A [2]int §query:\"a\"§", "Input.A: invalid query type.", "Use a supported scalar, or a slice of one, such as []string."},
		{"A []int64 §query:\"a\" morph:\"bigint\"§", "Input.A: conversion bigint does not apply to elements.", "Remove the tag. For items above 2^53-1, use []string with decimal text."},
	} {
		t.Run(tc.field, func(t *testing.T) {
			root := fixture(t)
			write(t, root, "app/api/op.go", `package route
import ("net/http"; "time")
var _ time.Time
type Input struct{ `+tc.field+` }
// morph:PATCH
func patch(*http.Request,Input)(string,error){panic(0)}
`)
			_, ds := Scan(root)
			if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
				return d.Code == "MORPH201" && strings.Contains(d.Message, tc.message) && strings.Contains(d.Fix, tc.fix)
			}) || len(ds) != 1 {
				t.Fatalf("%+v", ds)
			}
		})
	}
}

func TestIntegerEnumDiagnostic(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/op.go", `package route
import "net/http"
// morph:enum
type Level int
// morph:GET
func get(*http.Request)(Level,error){panic(0)}
`)
	_, ds := Scan(root)
	if len(ds) != 1 || ds[0].Code != "MORPH202" || !strings.Contains(ds[0].Message, "string type") || !strings.Contains(ds[0].Message, "Level") {
		t.Fatalf("%+v", ds)
	}
}

func TestSharedModelDiagnosticOnce(t *testing.T) {
	root := fixture(t)
	write(t, root, "models/models.go", "package models\ntype Post struct{ ID uintptr §json:\"id\"§ }")
	for _, name := range []string{"one", "two"} {
		write(t, root, "app/api/"+name+"/"+name+".go", "package route\nimport \"net/http\"\nimport \"example.test/app/models\"\n// morph:GET\nfunc "+name+"(*http.Request)(models.Post,error){panic(0)}")
	}
	if _, ds := Scan(root); len(ds) != 1 || ds[0].Source != "models/models.go" {
		t.Fatalf("%+v", ds)
	}
}

func TestParamsFollowAnyEmbedding(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/products/[id]/read.go", `package route
import "net/http"
type Input struct { ID string §path:"id"§ }
type helper struct { PathParams }
// morph:GET
func read(r *http.Request,in Input)(string,error){return helper{}.ID,nil}
`)
	// The scanner synthesized params.go, so the writer must emit it too.
	if ops := valid(t, root); len(ops) != 1 || !slices.Equal(ops[0].Params, []contract.Param{{Name: "id"}}) {
		t.Fatal(ops)
	}
	write(t, root, "app/api/products/[id]/read.go", `package route
import "net/http"
type Input struct { ID string §path:"id"§ }
// morph:GET
func read(r *http.Request,in Input)(string,error){return in.ID,nil}
`)
	if ops := valid(t, root); len(ops) != 1 || ops[0].Params != nil {
		t.Fatal(ops)
	}
}

func TestRenameEmbeddedField(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/products/[id]/getProduct.go", `package route
import "net/http"
type ByIdInput struct { PathParams }
type ByIdResult struct { Name string §json:"name"§ }
type wrapper struct { ByIdResult }
type pointer struct { *ByIdResult }
// morph:GET
func byId(r *http.Request,in ByIdInput)(ByIdResult,error){
	w := wrapper{ByIdResult: ByIdResult{Name: in.ID}}
	p := pointer{&w.ByIdResult}
	return *p.ByIdResult, nil
}
`)
	ops, edits, ds, _ := Plan(root, "", nil)
	if len(ds) != 0 || len(ops) != 1 || ops[0].Output.Name != "GetProductResult" || len(edits) != 1 {
		t.Fatal(ops, edits, ds)
	}
	after := string(edits[0].After)
	for _, want := range []string{"struct { GetProductResult }", "struct { *GetProductResult }", "wrapper{GetProductResult: GetProductResult{", "&w.GetProductResult", "*p.GetProductResult"} {
		if !strings.Contains(after, want) {
			t.Errorf("missing %q in:\n%s", want, after)
		}
	}
	if strings.Contains(after, "ById") {
		t.Errorf("stale name in:\n%s", after)
	}
}

func TestRenameRefusesFilesItCannotRewrite(t *testing.T) {
	other := "plan9"
	if runtime.GOOS == other {
		other = "linux"
	}
	const op = `package route
import "net/http"
type ListResult struct { Name string §json:"name"§ }
// morph:GET
func list(r *http.Request)(ListResult,error){return ListResult{},nil}
`
	for file, src := range map[string]string{
		"app/api/items/helper_" + other + ".go": "package route\nvar _ = ListResult{}\n",
		"app/api/items/tagged.go":               "//go:build never\n\npackage route\nvar _ = list\n",
		"app/api/items/list_test.go":            "package route_test\nimport items \"example.test/app/app/api/items\"\nvar _ items.ListResult\n",
		"internal/use/use.go":                   "package use\nimport items \"example.test/app/app/api/items\"\nvar _ items.ListResult\n",
	} {
		t.Run(file, func(t *testing.T) {
			root := fixture(t)
			write(t, root, "app/api/items/listAll.go", op)
			write(t, root, file, src)
			_, edits, ds, _ := Plan(root, "", nil)
			if len(edits) != 0 || len(ds) != 1 || ds[0].Code != "MORPH109" || ds[0].Source != file || ds[0].Line < 2 || ds[0].Fix == "" {
				t.Fatal(edits, ds)
			}
		})
	}
	// Unrelated importers and same-package active tests do not block the rename.
	root := fixture(t)
	write(t, root, "app/api/items/listAll.go", op)
	write(t, root, "app/api/items/list_test.go", "package route\nvar _ = list\n")
	write(t, root, "internal/use/use.go", "package use\nvar ListResult = 1\n")
	// Local names that only match an operation name are not references.
	write(t, root, "app/api/items/helper_"+other+".go", "package route\nfunc helper() { list := []int{1}; _ = list }\n")
	write(t, root, "app/api/items/x_test.go", "package route_test\nimport items \"example.test/app/app/api/items\"\nfunc helper() { ListResult := 1; _ = ListResult; _ = items.Other }\n")
	if _, edits, ds, _ := Plan(root, "", nil); len(ds) != 0 || len(edits) != 2 {
		t.Fatal(edits, ds)
	}
}

func TestUnservedRoutes(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/page.tsx", "")
	write(t, root, "src/app/api/(blog)/posts/list.go", "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){return true,nil}\n")
	write(t, root, "src/app/api/(blog)/posts/list_test.go", "package route\n// morph:GET\nfunc other(){}\n")
	write(t, root, "src/app/api/lib/util.go", "package lib\n")
	_, ds := Scan(root)
	want := contract.Diagnostic{
		Location: contract.Location{Source: "src/app/api/(blog)/posts/list.go", Line: 4, Column: 6},
		Code:     "MORPH110",
		Message:  "Next.js does not serve src/app/api in an app with a root app or pages folder: it ignores src/app next to a root app folder, and stops with an error when pages and app are in different folders.",
		Fix:      "Move the route folder to app/api/(blog)/posts.",
	}
	if len(ds) != 1 || ds[0] != want {
		t.Fatalf("%+v", ds)
	}
	// Without a root app or pages folder, Next.js serves src/app/api.
	if err := os.Remove(filepath.Join(root, "app/page.tsx")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	if ops := valid(t, root); len(ops) != 1 || ops[0].Source != "src/app/api/(blog)/posts/list.go" {
		t.Fatal(ops)
	}
}

func TestSharedModelProblemOnce(t *testing.T) {
	root := fixture(t)
	write(t, root, "models/post.go", "package models\ntype Post struct {\n\tViews uintptr §json:\"views\"§\n}\n")
	write(t, root, "app/api/posts/list.go", "package route\nimport (\"net/http\"; \"example.test/app/models\")\n// morph:GET\nfunc list(*http.Request)([]models.Post,error){panic(0)}\n")
	write(t, root, "app/api/posts/[id]/byId.go", "package route\nimport (\"net/http\"; \"example.test/app/models\")\ntype ByIdInput struct { PathParams }\n// morph:GET\nfunc byId(*http.Request, ByIdInput)(models.Post,error){panic(0)}\n")
	_, ds := Scan(root)
	if len(ds) != 1 || ds[0].Code != "MORPH201" || ds[0].Message != "Post.Views: unsupported scalar uintptr." || ds[0].Source != "models/post.go" {
		t.Fatalf("%+v", ds)
	}
}

func TestIdleMiddlewareWarning(t *testing.T) {
	root := fixture(t)
	const middleware = "package route\nimport \"net/http\"\nfunc Middleware(next http.Handler) http.Handler { return next }\n"
	const op = "package route\nimport \"net/http\"\n// morph:GET\nfunc list(*http.Request)(bool,error){return true,nil}\n"
	write(t, root, "app/api/admin/middleware.go", middleware)
	write(t, root, "app/api/admin/users/list.go", op)
	write(t, root, "app/api/posts/middleware.go", middleware)
	write(t, root, "app/api/posts/list.go", op)
	ops, _, ds, warnings := Plan(root, "", nil)
	if len(ds) != 0 || len(ops) != 2 || len(warnings) != 1 || !strings.HasPrefix(warnings[0], "app/api/admin/middleware.go:3:6 Middleware runs for no route") {
		t.Fatalf("%+v %q", ds, warnings)
	}
}

func TestBrokenSharedPackageReportedOnce(t *testing.T) {
	root := fixture(t)
	for _, dir := range []string{"a", "b", "c"} {
		write(t, root, "app/api/"+dir+"/get.go", `package route
import "net/http"
import "example.test/app/internal/posts"
// morph:GET
func get(*http.Request)(posts.Post,error){panic(0)}`)
	}
	write(t, root, "internal/posts/posts.go", `package posts
type Post struct{ ID string §json:"id"§; Likes int §json:"likes"§ }
var store = []Post{{"p1"}}`)
	_, ds := Scan(root)
	var own, pointers int
	for _, d := range ds {
		if strings.Contains(d.Message, "cyclic") {
			t.Fatalf("misleading cycle diagnostic: %+v", d)
		}
		if strings.Contains(d.Message, "too few values") {
			own++
			if d.Source != "internal/posts/posts.go" {
				t.Fatalf("compile error outside its own file: %+v", d)
			}
		}
		if strings.Contains(d.Message, "has errors, see internal/posts/posts.go:3:") {
			pointers++
		}
	}
	if own != 1 || pointers != 3 || len(ds) != 4 {
		t.Fatalf("want the compile error once and one pointer per route folder: %+v", ds)
	}
}

func TestBrokenSharedPackageSyntax(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/get.go", `package route
import "net/http"
import "example.test/app/internal/posts"
// morph:GET
func get(*http.Request)(posts.Post,error){panic(0)}`)
	write(t, root, "internal/posts/posts.go", "package posts\ntype Post struct{ ID string §json:\"id\"§ }\n")
	write(t, root, "internal/posts/broken.go", "package posts\nfunc broken( {\n")
	_, ds := Scan(root)
	if len(ds) != 2 || ds[0].Source != "app/api/get.go" || !strings.Contains(ds[0].Message, "has errors, see internal/posts/broken.go:2:") || ds[1].Source != "internal/posts/broken.go" {
		t.Fatalf("%+v", ds)
	}
}

// The watcher watches the folders of the packages that the routes import, also in folders that it
// skips otherwise, such as a module in a dot folder.
func TestPackages(t *testing.T) {
	root := fixture(t)
	if r := Analyze(root, "", nil); r.Packages == nil || len(r.Packages) != 0 {
		t.Fatalf("no routes: %q", r.Packages)
	}
	write(t, root, "go.mod", `module example.test/app
go 1.27
require (
	github.com/morphtools/morph v0.0.0
	example.test/shared v0.0.0
)
replace github.com/morphtools/morph => ./sdk
replace example.test/shared => ./.shared
`)
	write(t, root, ".shared/go.mod", "module example.test/shared\ngo 1.27\n")
	write(t, root, ".shared/state.go", "package shared\nimport \"example.test/app/internal/names\"\ntype State string\nconst Draft State = names.Draft\n")
	write(t, root, "internal/names/names.go", "package names\nconst Draft = \"draft\"\n")
	write(t, root, "internal/unused/unused.go", "package unused\n")
	write(t, root, "app/api/state/list.go", "package route\nimport (\"net/http\"; \"example.test/shared\")\n// morph:GET\nfunc list(*http.Request)(shared.State,error){return shared.Draft,nil}\n")
	r := Analyze(root, "", nil)
	if len(r.Diagnostics) > 0 {
		t.Fatal(r.Diagnostics)
	}
	want := []string{filepath.Join(root, ".shared"), filepath.Join(root, "internal/names")}
	if !slices.Equal(r.Packages, want) {
		t.Fatalf("packages %q, want %q", r.Packages, want)
	}
	// An invalid import stops the scan before it loads the imports.
	write(t, root, "app/api/state/list.go", "package route\nimport (\"net/http\"; \"all\")\n// morph:GET\nfunc list(*http.Request)(bool,error){return true,nil}\n")
	if r := Analyze(root, "", nil); len(r.Diagnostics) == 0 || r.Packages != nil {
		t.Fatalf("invalid import: %q %v", r.Packages, r.Diagnostics)
	}
}

func TestTypeErrorContinuation(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/get.go", `package route
import "net/http"
import "example.test/app/internal/dist"
// morph:GET
func get(*http.Request)(dist.Info,error){panic(0)}`)
	write(t, root, "internal/dist/info.go", "package dist\ntype Info struct {\n Size int\n Size string\n}\n")
	_, ds := Scan(root)
	if len(ds) != 2 || ds[1].Code != "MORPH002" || ds[1].Line != 4 || !strings.Contains(ds[1].Message, "Size redeclared") || !strings.Contains(ds[1].Message, "internal/dist/info.go:3:2: other declaration of Size") || strings.Contains(ds[1].Message, "\t") {
		t.Fatalf("%+v", ds)
	}
}

func TestNumberTypes(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/items/[id]/put.go", `package route
import "net/http"
type Count int
type Item struct{ N uint §json:"n,string"§ }
type Input struct{
 ID Count §path:"id"§
 Limit *Count §query:"limit"§
 Offset uint64 §query:"offset"§
 Page uint §query:"page" morph:"bigint"§
 Ratio *float32 §query:"ratio"§
 Big int64 §query:"big"§
 A int §json:"a"§
 B uint64 §json:"b"§
 C *int64 §json:"c,omitempty"§
 D float32 §json:"d"§
 E Count §json:"e,string"§
 F int64 §json:"f,string" morph:"bigint"§
 G []int64 §json:"g"§
 H [2]uint §json:"h"§
 I []float32 §json:"i"§
 J []Item §json:"j"§
}
// morph:PUT
func put(*http.Request,Input)([]int,error){panic(0)}
`)
	ops := valid(t, root)
	if len(ops) != 1 || ops[0].Output.Elem.Kind != "int64" || ops[0].Output.Elem.Text {
		t.Fatal(ops)
	}
	got := map[string]string{}
	for _, f := range ops[0].Input.Fields {
		typ := f.Type
		if typ.Elem != nil {
			typ = *typ.Elem
		}
		if typ.Kind == "struct" {
			typ = typ.Fields[0].Type
		}
		got[f.Name] = fmt.Sprintf("%s text=%t codec=%s", typ.Kind, typ.Text, typ.Codec)
	}
	want := map[string]string{
		"id":     "int64 text=false codec=",
		"limit":  "int64 text=false codec=",
		"offset": "uint64 text=false codec=",
		"page":   "uint64 text=true codec=bigint",
		"ratio":  "float32 text=false codec=",
		"big":    "int64 text=false codec=",
		"a":      "int64 text=false codec=",
		"b":      "uint64 text=false codec=",
		"c":      "int64 text=false codec=",
		"d":      "float32 text=false codec=",
		"e":      "int64 text=true codec=",
		"f":      "int64 text=true codec=bigint",
		"g":      "int64 text=false codec=",
		"h":      "uint64 text=false codec=",
		"i":      "float32 text=false codec=",
		"j":      "uint64 text=true codec=",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestPreviewModule(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/api/posts/list.go", `package route
import ("net/http"; "example.test/app/internal/posts")
// morph:GET
func list(*http.Request) (posts.Post, error) { panic(0) }
`)
	write(t, root, "internal/posts/post.go", `package posts
type Post struct { Name string §json:"name"§ }
`)
	r := PreviewModule(root, "module example.test/app\ngo 1.27\n")
	if len(r.Diagnostics) != 0 || len(r.Operations) != 1 || r.Operations[0].Name != "posts.list" {
		t.Fatal(r)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
}

func TestClientNameConflicts(t *testing.T) {
	// The URLs differ, so the message names the TypeScript name of the client.
	root := fixture(t)
	write(t, root, "app/api/posts/[id]/details.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc details(*http.Request,In)(bool,error){panic(0)}")
	write(t, root, "app/api/posts/[id]/details/details.go", "package route\nimport \"net/http\"\ntype In struct{ PathParams }\n// morph:GET\nfunc details(*http.Request,In)(bool,error){panic(0)}")
	_, ds := Scan(root)
	if len(ds) != 1 || ds[0].Code != "MORPH105" || !strings.HasPrefix(ds[0].Message, "The client namespace posts.details of posts.details.details conflicts with details at app/api/posts/[id]/details.go:") {
		t.Fatalf("%+v", ds)
	}
}

// shape writes a type in one line: names before the braces, ? for an optional field, |null for a
// nullable type and ^Name for a Ref.
func shape(t contract.Type) string {
	text := t.Kind
	switch {
	case t.Ref:
		text = "^" + t.Name
	case t.Kind == "struct":
		var fields []string
		for _, f := range t.Fields {
			name := f.Name
			if f.Source != "json" {
				name = f.Source + "." + name
			}
			if f.Optional {
				name += "?"
			}
			fields = append(fields, name+":"+shape(f.Type))
		}
		text = t.Name + "{" + strings.Join(fields, " ") + "}"
	case t.Kind == "slice":
		text = "[]" + shape(*t.Elem)
	case t.Kind == "array":
		text = fmt.Sprintf("[%d]%s", t.Length, shape(*t.Elem))
	case t.Kind == "map":
		text = "map[" + shape(*t.Key) + "]" + shape(*t.Elem)
	}
	if t.Codec != "" {
		text += ":" + t.Codec
	}
	if t.Nullable {
		text += "|null"
	}
	return text
}

const typePrelude = `package route
import ("encoding/json"; "encoding/json/jsontext"; "math/big"; "net"; "net/http"; "net/netip"; "time"; "uuid")
var ( _ json.Number; _ jsontext.Value; _ big.Int; _ net.IP; _ netip.Addr; _ time.Time; _ uuid.UUID )
// morph:enum
type State string
const Draft State = "draft"
type Money struct{ cents int }
func (Money) MarshalJSON()([]byte,error){panic(0)}
func (*Money) UnmarshalJSON([]byte)error{panic(0)}
type Stream struct{ n int }
func (Stream) MarshalJSONTo(*jsontext.Encoder)error{panic(0)}
func (*Stream) UnmarshalJSONFrom(*jsontext.Decoder)error{panic(0)}
type Append struct{ n int }
func (Append) AppendText([]byte)([]byte,error){panic(0)}
func (*Append) UnmarshalText([]byte)error{panic(0)}
type Handle string
func (Handle) MarshalText()([]byte,error){panic(0)}
func (*Handle) UnmarshalText([]byte)error{panic(0)}
type Level int
func (Level) MarshalText()([]byte,error){panic(0)}
func (*Level) UnmarshalText([]byte)error{panic(0)}
type Pointers struct{ n int }
func (*Pointers) MarshalText()([]byte,error){panic(0)}
func (*Pointers) UnmarshalText([]byte)error{panic(0)}
type WriteOnly struct{ n int }
func (WriteOnly) MarshalText()([]byte,error){panic(0)}
type ReadOnly struct{ n int }
func (*ReadOnly) UnmarshalText([]byte)error{panic(0)}
type JSONReadOnly struct{ n int }
func (*JSONReadOnly) UnmarshalJSON([]byte)error{panic(0)}
type Encoder = jsontext.Encoder
type Aliased struct{ n int }
func (Aliased) MarshalJSONTo(*Encoder)error{panic(0)}
func (*Aliased) UnmarshalJSONFrom(*jsontext.Decoder)error{panic(0)}
type Tagged[T any] struct{ n int }
func (Tagged[T]) MarshalText()([]byte,error){panic(0)}
func (*Tagged[T]) UnmarshalText([]byte)error{panic(0)}
type Wrapped struct{ uuid.UUID }
type Meta json.RawMessage
type Meta2 Meta
type Data []byte
type B uint8
type Post struct{ ID string §json:"id"§ }
type Page[T any] struct{ Items []T §json:"items"§ }
type Pair[A, B any] struct{ A A §json:"a"§; B B §json:"b"§ }
`

// scanEach scans one route folder for each source, item0 and so on, in one app. It returns the
// operation and the diagnostics of each folder.
func scanEach(t *testing.T, sources []string) ([]contract.Operation, [][]contract.Diagnostic) {
	t.Helper()
	root := fixture(t)
	for i, src := range sources {
		write(t, root, fmt.Sprintf("app/api/item%d/op.go", i), src)
	}
	found, all := Scan(root)
	ops, ds := make([]contract.Operation, len(sources)), make([][]contract.Diagnostic, len(sources))
	index := func(source string) (i int) {
		fmt.Sscanf(source, "app/api/item%d/", &i)
		return i
	}
	for _, op := range found {
		ops[index(op.Source)] = op
	}
	for _, d := range all {
		ds[index(d.Source)] = append(ds[index(d.Source)], d)
	}
	return ops, ds
}

func TestOutputTypes(t *testing.T) {
	tests := []struct{ typ, want string }{
		{"*Post", "Post{id:string}|null"},
		{"*string", "string|null"},
		{"*uuid.UUID", "string|null"},
		{"*Pointers", "string|null"},
		{"[]uuid.UUID", "[]string"},
		{"netip.Addr", "string"},
		{"net.IP", "string"},
		{"*net.IP", "string|null"},
		{"Append", "string"},
		{"WriteOnly", "string"},
		{"[]byte", "bytes"},
		{"Data", "bytes"},
		{"[][]byte", "[]bytes"},
		{"[16]byte", "[16]uint8"},
		{"json.RawMessage", "json"},
		{"jsontext.Value", "json"},
		{"[]json.RawMessage", "[]json"},
		{"map[string]*Post", "map[string]Post{id:string}|null"},
		{"map[State][]int", "map[enum][]int64"},
		{"map[int]string", "map[int64]string"},
		{"map[uint8]string", "map[uint8]string"},
		{"map[time.Duration]string", "map[int64]string"},
		{"map[Tagged[struct{}]]Tagged[struct{}]", "map[string]string"},
		{"map[uuid.UUID]map[Level]bool", "map[string]map[string]bool"},
		{"[]map[string]Raw", "[]map[string]json"},
		{"Page[Page[Post]]", "PagePagePost{items:[]PagePost{items:[]Post{id:string}}}"},
		{"struct{ M map[string]int §json:\"m,omitempty\"§; B []byte §json:\"b,omitzero\" morph:\"base64\"§; R json.RawMessage §json:\"r,omitempty\"§ }", "{m?:map[string]int64 b?:bytes:base64 r?:json}"},
		{"struct{ A Money §json:\"a\" morph:\"string\"§; B *Stream §json:\"b\" morph:\"string\"§; C *big.Int §json:\"c,omitempty\" morph:\"string\"§ }", "{a:string b:string|null c?:string}"},
	}
	var sources []string
	for _, tc := range tests {
		sources = append(sources, typePrelude+"type Raw = json.RawMessage\n// morph:GET\nfunc op(*http.Request)("+tc.typ+",error){panic(0)}\n")
	}
	ops, ds := scanEach(t, sources)
	for i, tc := range tests {
		if len(ds[i]) > 0 {
			t.Errorf("%s: %+v", tc.typ, ds[i])
		} else if got := shape(ops[i].Output); got != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
}

func TestInputTypes(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/[id]/op.go", typePrelude+`
type Input struct{
 ID uuid.UUID §path:"id"§
 IP net.IP §query:"ip"§
 After *uuid.UUID §query:"after"§
 IDs []uuid.UUID §query:"ids"§
 Level Level §query:"level"§
 Slog ReadOnly §query:"slog"§
 Owner uuid.UUID §json:"owner"§
 Ref *uuid.UUID §json:"ref"§
 Opt *net.IP §json:"opt,omitempty"§
 Read ReadOnly §json:"read"§
 Read2 JSONReadOnly §json:"read2" morph:"string"§
 Labels map[string]string §json:"labels,omitzero"§
 By map[Append]State §json:"by"§
 File []byte §json:"file"§
 Text *Handle §json:"text"§
 Meta json.RawMessage §json:"meta,omitempty"§
}
// morph:PUT
func op(*http.Request,Input)(bool,error){panic(0)}
`)
	const want = "Input{path.id:string query.ip:string query.after?:string query.ids?:[]string query.level:string query.slog:string owner:string ref:string|null opt?:string read:string read2:string labels?:map[string]string by:map[string]enum file:bytes text:string|null meta?:json}"
	op := valid(t, root)[0]
	if got := shape(*op.Input); got != want {
		t.Fatal(got)
	}
	if id := op.Input.Fields[0].Type; id.Name != "UUID" || id.Identity != "uuid.UUID" {
		t.Fatalf("%+v", id)
	}
}

func TestTypeDiagnostics(t *testing.T) {
	const field = "struct{ A %s §json:\"a\"§ }"
	tests := []struct{ typ, message, fix string }{
		{"struct{ A Aliased §json:\"a\"§ }", "A: Aliased has its own JSON methods", "Add morph:\"string\""},
		{"*[]string", "[]string: pointer to slice.", "Use the slice without the pointer. Morph sends a nil slice as []."},
		{"*map[string]int", "map[string]int: pointer to map.", "Use the map without the pointer. Morph sends a nil map as {}."},
		{"**Post", "*Post: pointer to pointer.", "Use a single pointer, such as *string."},
		{"*json.RawMessage", "pointer to json.RawMessage.", "Use json.RawMessage without the pointer. It already holds a JSON null."},
		{"any", "any: interface type any has no TypeScript type.", "Use a concrete type, or json.RawMessage for JSON that Morph does not check."},
		{"map[string]error", "map[string]error[]: interface type error has no TypeScript type.", "Use a concrete type"},
		{"func()", "func(): unsupported type func().", "Use a supported scalar, struct, slice, array or map."},
		{"Meta", "Meta: Meta is defined from json.RawMessage but does not have its methods, so encoding/json sends base64.", "Use json.RawMessage, or an alias such as type Meta = json.RawMessage."},
		{"Meta2", "Meta2 is defined from json.RawMessage", "type Meta2 = json.RawMessage."},
		{"[]B", "[]B: slice of the byte type B.", "Use []byte for binary data"},
		{"Money", "Money: Money has its own JSON methods, so Morph cannot tell what it sends.", "use a struct with a field such as Value Money §json:\"value\" morph:\"string\"§."},
		{"map[string]Money", "map[string]Money[]: Money has its own JSON methods", "Use string or a struct without JSON methods."},
		{fmt.Sprintf(field, "Money"), "A: Money has its own JSON methods, so Morph cannot tell what it sends.", "Add morph:\"string\" if the type writes a JSON string. Otherwise use string or a struct without JSON methods."},
		{"ReadOnly", "ReadOnly: ReadOnly has no MarshalText method.", "Add func (v ReadOnly) MarshalText() ([]byte, error), or use string or a struct without text methods."},
		{"JSONReadOnly", "JSONReadOnly has no MarshalJSON method.", "Add func (v JSONReadOnly) MarshalJSON() ([]byte, error)"},
		{"Pointers", "Pointers: Pointers has MarshalText only on a pointer receiver, so encoding/json does not always call it.", "Use a value receiver: func (v Pointers) MarshalText() ([]byte, error). Or use the pointer *Pointers."},
		{"struct{ A big.Int §json:\"a\" morph:\"string\"§ }", "Int has MarshalJSON only on a pointer receiver", "Or use the pointer *Int."},
		{"Wrapped", "Wrapped: Wrapped gets MarshalText, AppendText and UnmarshalText from an embedded field, so encoding/json sends the whole struct as that one value.", "Give the embedded type a field name, such as ID uuid.UUID §json:\"id\"§."},
		{"struct{ uuid.UUID §json:\"-\"§; A int §json:\"a\"§ }", "from an embedded field", "Give the embedded type a field name"},
		{"struct{ time.Time §json:\"at\"§; A int §json:\"a\"§ }", "from an embedded field", "Give the embedded type a field name"},
		{"map[bool]int", "map[bool]int[key]: invalid map key type bool.", "Use a string, an enum, an integer or a text type such as uuid.UUID as the key."},
		{"map[float64]int", "invalid map key type float64.", "Use a string"},
		{"map[Post]int", "invalid map key type Post.", "Use a string"},
		{"map[time.Time]int", "invalid map key type Time.", "Use a string"},
		{"map[*uuid.UUID]int", "invalid map key type *UUID.", "Use a string"},
		{"map[uintptr]int", "invalid map key type uintptr.", "Use a string"},
		{"map[Money]int", "invalid map key type Money.", "Use a string"},
		{"map[any]int", "invalid map key type any.", "Use a string"},
		{"map[Handle]int", "map[Handle]int[key]: encoding/json writes the map key Handle without its text methods but reads it with them.", "Use string or a named string type without text methods as the key."},
		{"map[Pointers]int", "Pointers has MarshalText only on a pointer receiver", "Use a value receiver: func (v Pointers) MarshalText() ([]byte, error)."},
		{"struct{ A map[string]int64 §json:\"a,string\"§ }", "the JSON string option does not apply to elements.", "Remove the option"},
		{"struct{ A map[string]time.Time §json:\"a\" morph:\"date\"§ }", "conversion date does not apply to elements.", "Value time.Time §json:\"value\" morph:\"date\"§"},
		{"struct{ A map[string]int64 §json:\"a\" morph:\"bigint\"§ }", "conversion bigint does not apply to elements.", "Value int64 §json:\"value,string\" morph:\"bigint\"§"},
		{"struct{ A map[string]string §json:\"a\" morph:\"bigint\"§ }", "morph:\"bigint\" applies only", "Remove the tag"},
		{"struct{ A []Money §json:\"a\" morph:\"string\"§ }", "conversion string does not apply to elements.", "Value Money §json:\"value\" morph:\"string\"§"},
		{"struct{ A [][]byte §json:\"a\" morph:\"base64\"§ }", "conversion base64 does not apply to elements.", "Value []byte §json:\"value\" morph:\"base64\"§"},
		{"struct{ A string §json:\"a\" morph:\"base64\"§ }", "morph:\"base64\" applies only to a []byte JSON field.", "Remove the tag, or change the field type to []byte."},
		{"struct{ A json.RawMessage §json:\"a\" morph:\"base64\"§ }", "morph:\"base64\" applies only to a []byte JSON field.", "Remove the tag"},
		{"struct{ A []byte §json:\"a,string\"§ }", "unexpected JSON string option.", "Use the string option only for"},
		{"struct{ A uuid.UUID §json:\"a\" morph:\"string\"§ }", "morph:\"string\" applies only to a JSON field with a type that has its own JSON methods.", "Remove the tag. Morph already sends UUID as a string."},
		{"struct{ A int64 §json:\"a\" morph:\"string\"§ }", "morph:\"string\" applies only", "use the JSON string option, such as json:\"id,string\"."},
		{"struct{ A Money §json:\"a,string\" morph:\"string\"§ }", "unexpected JSON string option.", "Use the string option only for"},
		{"struct{ A uuid.UUID §json:\"a,omitempty\"§ }", "omitempty and omitzero require a pointer, a slice or a map.", "Use a single pointer"},
		{"struct{ A net.IP §json:\"a,omitzero\"§ }", "omitempty and omitzero require a pointer, a slice or a map.", "Use a single pointer"},
		{"struct{ A *map[string]int §json:\"a,omitempty\"§ }", "pointer to map.", "For an optional JSON map, add omitzero, such as map[string]string with json:\"tags,omitzero\"."},
		{"Page[struct{ A int }]", "Page[struct{A int}]: a type argument of Page has no name.", "Declare a named type for struct{A int} and use it as the type argument."},
		{"Page[any]", "interface type any has no TypeScript type.", "Use a concrete type"},
	}
	var sources []string
	for _, tc := range tests {
		sources = append(sources, typePrelude+"// morph:GET\nfunc op(*http.Request)("+tc.typ+",error){panic(0)}\n")
	}
	_, all := scanEach(t, sources)
	for i, tc := range tests {
		if ds := all[i]; len(ds) != 1 || ds[0].Code != "MORPH201" || !strings.Contains(ds[0].Message, tc.message) || !strings.Contains(ds[0].Fix, strings.ReplaceAll(tc.fix, "§", "`")) {
			t.Errorf("%s: %+v", tc.typ, ds)
		}
	}
}

func TestInputTypeDiagnostics(t *testing.T) {
	tests := []struct{ field, message, fix string }{
		{"A WriteOnly §json:\"a\"§", "Input.A: WriteOnly has no UnmarshalText method.", "Add func (v *WriteOnly) UnmarshalText([]byte) error, or use string or a struct without text methods."},
		{"A Money §query:\"a\"§", "Input.A: invalid query type.", "Other types need a JSON field."},
		{"A map[string]string §query:\"a\"§", "Input.A: invalid query type.", "Use a supported scalar, or a slice of one, such as []string."},
		{"A []byte §query:\"a\"§", "Input.A: invalid query type.", "Use a supported scalar"},
		{"A json.RawMessage §query:\"a\"§", "Input.A: invalid query type.", "Use a supported scalar"},
		{"A []*uuid.UUID §query:\"a\"§", "Input.A: invalid query list item type.", "Use a slice of a supported scalar"},
		{"A []map[string]int §query:\"a\"§", "Input.A: invalid query list item type.", "Use a slice of a supported scalar"},
		{"A *any §query:\"a\"§", "Input.A: interface type any has no TypeScript type.", "Use a supported scalar, such as string."},
		{"A uuid.UUID §query:\"a\" morph:\"string\"§", "Input.A: morph:\"string\" applies only to a JSON field", "Remove the tag."},
		{"A Wrapped §query:\"a\"§", "Input.A: Wrapped gets MarshalText, AppendText and UnmarshalText from an embedded field", "Give the embedded type a field name"},
		{"uuid.UUID §json:\"id\"§", "Input: the operation input has its own or promoted text methods.", "give an embedded type that has them a field name"},
		{"A []Input §json:\"a\"§; B *string §query:\"b\"§", "Input: a recursive input can have only JSON fields.", "Move the recursive JSON fields to their own struct"},
	}
	var sources []string
	for _, tc := range tests {
		sources = append(sources, typePrelude+"type Input struct{ "+tc.field+" }\n// morph:PUT\nfunc op(*http.Request,Input)(bool,error){panic(0)}\n")
	}
	_, all := scanEach(t, sources)
	for i, tc := range tests {
		if ds := all[i]; len(ds) != 1 || ds[0].Code != "MORPH201" || !strings.Contains(ds[0].Message, tc.message) || !strings.Contains(ds[0].Fix, tc.fix) {
			t.Errorf("%s: %+v", tc.field, ds)
		}
	}
}

func TestEnumWithCodec(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/op.go", `package route
import "net/http"
// morph:enum
type Status string
const Draft Status = "draft"
func (s *Status) UnmarshalText([]byte)error{return nil}
// morph:GET
func op(*http.Request)(bool,error){panic(0)}
`)
	_, ds := Scan(root)
	if len(ds) != 1 || ds[0].Code != "MORPH202" || ds[0].Message != "Status has morph:enum and its own text methods, which can send other values than its constants." || ds[0].Line != 4 {
		t.Fatalf("%+v", ds)
	}
}

func TestGenericNames(t *testing.T) {
	const app = "@" // The package path of the route folder and a dot.
	tests := []struct{ typ, name, identity string }{
		{"Page[Post]", "PagePost", app + "PagePost[" + app + "Post]"},
		{"Page[string]", "PageString", app + "PageString[string]"},
		{"Page[int64]", "PageInt64", app + "PageInt64[int64]"},
		{"Page[byte]", "PageUint8", app + "PageUint8[uint8]"},
		{"Page[uuid.UUID]", "PageUUID", app + "PageUUID[uuid.UUID]"},
		{"Page[time.Time]", "PageTime", app + "PageTime[time.Time]"},
		{"Page[[]Post]", "PagePostList", app + "PagePostList[[]" + app + "Post]"},
		{"Page[[2]Post]", "PagePostArray2", app + "PagePostArray2[[2]" + app + "Post]"},
		{"Page[*Post]", "PagePostOrNull", app + "PagePostOrNull[*" + app + "Post]"},
		{"Page[map[string]Post]", "PagePostMap", app + "PagePostMap[map[string]" + app + "Post]"},
		{"Page[map[State]Post]", "PagePostMapByState", app + "PagePostMapByState[map[" + app + "State]" + app + "Post]"},
		{"Page[Page[Post]]", "PagePagePost", app + "PagePagePost[" + app + "PagePost[" + app + "Post]]"},
		{"Pair[Post, State]", "PairPostState", app + "PairPostState[" + app + "Post," + app + "State]"},
		{"Page[json.RawMessage]", "PageJSON", app + "PageJSON[encoding/json.RawMessage]"},
		{"Page[jsontext.Value]", "PageJSON", app + "PageJSON[encoding/json.RawMessage]"},
		{"Page[[]byte]", "PageBytes", app + "PageBytes[[]uint8]"},
		{"*Page[lower]", "PageLower", app + "PageLower[" + app + "lower]"},
		{"Alias", "PagePost", app + "PagePost[" + app + "Post]"},
		{"Page[PostAlias]", "PagePost", app + "PagePost[" + app + "Post]"},
		{"OpResult[Post]", "OpResultPost", app + "OpResultPost[" + app + "Post]"},
	}
	var sources []string
	for _, tc := range tests {
		sources = append(sources, typePrelude+"type lower struct{ A int §json:\"a\"§ }\ntype Alias = Page[Post]\ntype PostAlias = Post\ntype OpResult[T any] struct{ V T §json:\"v\"§ }\n// morph:GET\nfunc op(*http.Request)("+tc.typ+",error){panic(0)}\n")
	}
	ops, ds := scanEach(t, sources)
	for i, tc := range tests {
		identity := strings.ReplaceAll(tc.identity, app, fmt.Sprintf("example.test/app/app/api/item%d.", i))
		if out := ops[i].Output; len(ds[i]) > 0 || out.Name != tc.name || out.Identity != identity || out.OperationLocal || out.Declaration.Line == 0 {
			t.Errorf("%s: %+v %+v", tc.typ, out, ds[i])
		}
	}
}

func TestGenericInput(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/op.go", `package route
import ("net/http"; "github.com/morphtools/morph")
type ListInput[T any] struct{ Filter *T §json:"filter"§ }
func (in ListInput[T]) Validate()error{return morph.Invalid("filters","")}
type Post struct{ ID string §json:"id"§ }
// morph:POST
func op(*http.Request,ListInput[Post])(bool,error){panic(0)}
`)
	_, ds := Scan(root)
	if len(ds) != 1 || ds[0].Message != `Unknown validation field "filters".` {
		t.Fatalf("%+v", ds)
	}
	write(t, root, "app/api/op.go", `package route
import "net/http"
type ListInput[T any] struct{ Filter *T §json:"filter"§ }
func (in *ListInput[T]) Validate()error{return nil}
// morph:POST
func op(*http.Request,ListInput[string])(bool,error){panic(0)}
`)
	_, ds = Scan(root)
	if len(ds) != 1 || ds[0].Fix != "Use func (in ListInput[T]) Validate() error." {
		t.Fatalf("%+v", ds)
	}
	write(t, root, "app/api/op.go", strings.ReplaceAll(`package route
import "net/http"
type ListInput[T any] struct{ Filter *T §json:"filter"§ }
// morph:POST
func op(*http.Request,ListInput[string])(bool,error){panic(0)}
`, "§", "`"))
	in := valid(t, root)[0].Input
	if shape(*in) != "ListInputString{filter:string|null}" || in.OperationLocal {
		t.Fatal(shape(*in))
	}
}

func TestRecursiveModels(t *testing.T) {
	const models = `
type Comment struct{ Body string §json:"body"§; Replies []Comment §json:"replies"§ }
type Node struct{ Next *Node §json:"next"§; Kids map[string]Node §json:"kids"§ }
type Tree []Tree
type Index map[string]Index
type User struct{ Posts []Article §json:"posts"§ }
type Article struct{ Author *User §json:"author"§; Related []*Article §json:"related,omitempty"§ }
type Folder struct{ Parent *Folder §json:"-"§; parent *Folder; Name string §json:"name"§ }
type Base struct{ Children []Item §json:"children"§ }
type Item struct{ Base; ID string §json:"id"§ }
type Linked[T any] struct{ Value T §json:"value"§; Next *Linked[T] §json:"next"§ }
type Two struct{ A Comment §json:"a"§; B *Comment §json:"b"§; C map[string]Tree §json:"c"§; D Tree §json:"d"§ }
type Leaves struct{ A Post §json:"a"§; B Post §json:"b"§ }
type Text struct{ Up []Text §json:"up"§ }
func (Text) MarshalText()([]byte,error){panic(0)}
`
	tests := map[string]string{
		"Comment":      "Comment{body:string replies:[]^Comment}",
		"[]*Comment":   "[]Comment{body:string replies:[]^Comment}|null",
		"Node":         "Node{next:^Node|null kids:map[string]^Node}",
		"Tree":         "[]^Tree",
		"Index":        "map[string]^Index",
		"User":         "User{posts:[]Article{author:^User|null related?:[]^Article|null}}",
		"Article":      "Article{author:User{posts:[]^Article}|null related?:[]^Article|null}",
		"[]Folder":     "[]Folder{name:string}",
		"Item":         "Item{children:[]^Item id:string}",
		"Linked[Post]": "LinkedPost{value:Post{id:string} next:^LinkedPost|null}",
		"Two":          "Two{a:Comment{body:string replies:[]^Comment} b:^Comment|null c:map[string][]^Tree d:^Tree}",
		"Leaves":       "Leaves{a:Post{id:string} b:Post{id:string}}",
		"[]Text":       "[]string",
	}
	var types, sources []string
	for typ := range tests {
		types = append(types, typ)
		sources = append(sources, typePrelude+models+"// morph:GET\nfunc op(*http.Request)("+typ+",error){panic(0)}\n")
	}
	ops, ds := scanEach(t, sources)
	for i, typ := range types {
		if len(ds[i]) > 0 {
			t.Errorf("%s: %+v", typ, ds[i])
		} else if got := shape(ops[i].Output); got != tests[typ] {
			t.Errorf("got %s, want %s", got, tests[typ])
		}
	}
	// An input that uses a recursive type twice, and a recursive input. The output has its own
	// definitions.
	root := fixture(t)
	write(t, root, "app/api/op.go", typePrelude+models+`
type Input struct{ A Comment §json:"a"§; B []Comment §json:"b"§; C *Input §json:"c,omitempty"§ }
// morph:POST
func op(*http.Request,Input)(Comment,error){panic(0)}
`)
	op := valid(t, root)[0]
	if got := shape(*op.Input); got != "Input{a:Comment{body:string replies:[]^Comment} b:[]^Comment c?:^Input}" {
		t.Fatal(got)
	}
	if got := shape(op.Output); got != "Comment{body:string replies:[]^Comment}" {
		t.Fatal(got)
	}
	if ref := op.Input.Fields[1].Type.Elem; ref.Identity != "example.test/app/app/api.Comment" || ref.Kind != "struct" || ref.Fields != nil {
		t.Fatalf("%+v", ref)
	}
}

// Every model of an ORM can refer to every other one. The contract has each definition once.
func TestMutuallyRecursiveModels(t *testing.T) {
	const n = 14
	src := "package route\nimport \"net/http\"\n"
	for i := range n {
		src += fmt.Sprintf("type M%d struct{", i)
		for j := range n {
			src += fmt.Sprintf(" F%d []M%d §json:\"f%d\"§;", j, j, j)
		}
		src += "}\n"
	}
	root := fixture(t)
	write(t, root, "app/api/op.go", src+"// morph:GET\nfunc op(*http.Request)(M0,error){panic(0)}\n")
	start := time.Now()
	got := shape(valid(t, root)[0].Output)
	if len(got) > 20*n*n || time.Since(start) > 10*time.Second {
		t.Fatalf("%d bytes in %v", len(got), time.Since(start))
	}
	for i := range n {
		if strings.Count(got, fmt.Sprintf("M%d{", i)) != 1 {
			t.Fatalf("M%d: %s", i, got)
		}
	}
}

func TestEmbedding(t *testing.T) {
	root := fixture(t)
	write(t, root, "models/models.go", `package models
type Audit struct{ By string §json:"by"§ }
type Base struct{ Audit; ID string §json:"baseId"§; hidden int }
`)
	write(t, root, "app/api/items/[id]/op.go", `package route
import ("net/http"; "example.test/app/models"; "github.com/morphtools/morph")
type Common struct{ PathParams; Lang *string §query:"lang"§ }
type paging struct{ Limit int §query:"limit"§ }
func (paging) Validate()error{return morph.Invalid("limit","")}
type Named struct{ X int §json:"x"§ }
type Kind string
type Input struct{
 Title string §json:"title"§
 Common
 paging §validate:"dive"§
 models.Base
 ID string §json:"id2"§
 Named §json:"named"§
 Kind §json:"kind"§
 Skip §json:"-"§
}
type Skip struct{ Bad any }
type Result struct{ First bool §json:"first"§; models.Base; Last bool §json:"last"§ }
// morph:PUT
func op(*http.Request,Input)(Result,error){panic(0)}
`)
	op := valid(t, root)[0]
	if got := shape(*op.Input); got != "Input{title:string path.id:string query.lang?:string query.limit:int64 by:string baseId:string id2:string named:Named{x:int64} kind:string}" {
		t.Fatal(got)
	}
	if got := shape(op.Output); got != "Result{first:bool by:string baseId:string last:bool}" {
		t.Fatal(got)
	}
}

func TestEmbeddingDiagnostics(t *testing.T) {
	const models = `
type Base struct{ ID string §json:"id"§ }
type Other struct{ Base; N int §json:"n"§ }
type base struct{ X string §json:"x"§ }
type Paging struct{ Limit any §query:"limit"§ }
type Kind string
type T1 struct{ A int §json:"a"§ }
func (T1) MarshalText()([]byte,error){panic(0)}
type T2 struct{ B int §json:"b"§ }
func (T2) MarshalText()([]byte,error){panic(0)}
type V1 struct{ A int §json:"a"§ }
func (V1) Validate()error{return nil}
type V2 struct{ B int §json:"b"§ }
func (V2) Validate()error{return nil}
type Near struct{ V1 }
type V3 struct{ C int §json:"c"§ }
func (*V3) Validate()error{return nil}
type Hider struct{ V1; Validate bool §json:"validate"§ }
type Deep struct{ Hider }
`
	for _, tc := range []struct{ fields, code, message, fix string }{
		{"*Base", "203", "Input.Base is an embedded pointer.", "Embed the struct by value. For an optional object, give the field a name, such as Base *Base §json:\"base,omitempty\"§."},
		{"*Base §json:\"base\"§", "203", "Input.Base is an embedded pointer.", "Embed the struct by value."},
		{"Kind", "203", "Input.Kind is embedded but is not a struct.", "Give the field a name, such as Kind Kind §json:\"kind\"§."},
		{"base §json:\"base\"§", "203", "Input.base is an embedded field with a tag, but its type is not exported.", "such as Base base §json:\"base\"§. Without the tag"},
		{"Base §json:\",inline\"§", "203", "Input.Base: empty field name", "Remove the tag. Without one, the fields of an embedded struct go into the outer object."},
		{"Base §morph:\"date\"§", "203", "Input.Base: missing source tag", "Use one explicit wire name"},
		{"Base; ID string §json:\"id\"§", "203", "Input.ID duplicates \"id\" at app/api/op.go:3:19.", "Choose a unique wire name. Go drops one or both of the fields when an embedded struct repeats a name."},
		{"Name string §json:\"id\"§; Base", "203", "Input.Base.ID duplicates \"id\" at", "Go drops one or both"},
		{"Other; Name string §json:\"id\"§", "203", "Input.Name duplicates \"id\" at", "Go drops one or both"},
		{"A int §json:\"a\"§; B int §json:\"a\"§", "203", "Input.B duplicates \"a\" at", "Choose a unique wire name."},
		{"Paging", "201", "Input.Paging.Limit: interface type any has no TypeScript type.", "Use a supported scalar, such as string."},
		{"T1; T2", "203", "Input.T1 is embedded but has its own JSON or text methods.", "Give the field a name, such as T1 T1 §json:\"t1\"§."},
		{"V1; V2", "107", "Input embeds more than one type with a Validate method, but Go promotes at most one of them.", "Write func (in Input) Validate() error that calls the Validate method of each embedded type."},
		{"Near; V2", "107", "Input embeds more than one type with a Validate method, but Go promotes at most one of them.", "calls the Validate method of each embedded type."},
		{"V1; Validate bool §json:\"validate\"§", "107", "Input.Validate is a field, so it hides the Validate method of an embedded type, and Go does not promote that method.", "Rename the Go field, for example to Validated. The wire name in the tag can stay. Then the Validate method of the embedded type runs."},
		{"Hider", "107", "Input.Validate is a field, so it hides", "Rename the Go field"},
		{"Deep", "107", "Input.Validate is a field, so it hides", "Rename the Go field"},
		{"V3", "107", "Invalid Validate method.", "Use func (in V3) Validate() error."},
	} {
		t.Run(tc.fields, func(t *testing.T) {
			root := fixture(t)
			write(t, root, "app/api/op.go", "package route\nimport \"net/http\""+models+"type Input struct{ "+tc.fields+" }\n// morph:POST\nfunc op(*http.Request,Input)(bool,error){panic(0)}\n")
			_, ds := Scan(root)
			if len(ds) == 0 || ds[0].Code != "MORPH"+tc.code || !strings.Contains(ds[0].Message, tc.message) || !strings.Contains(ds[0].Fix, strings.ReplaceAll(tc.fix, "§", "`")) || len(ds) > 1 && tc.fields != "T1; T2" {
				t.Fatalf("%+v", ds)
			}
		})
	}
	root := fixture(t)
	write(t, root, "app/api/[id]/op.go", "package route\nimport \"net/http\"\ntype Result struct{ PathParams }\n// morph:POST\nfunc op(*http.Request, struct2)(Result,error){panic(0)}\ntype struct2 struct{ PathParams }\n")
	if _, ds := Scan(root); len(ds) != 1 || ds[0].Source != "app/api/[id]/op.go" || ds[0].Message != "Result.PathParams embeds PathParams outside the fields of an operation input." {
		t.Fatalf("%+v", ds)
	}
	// An input with its own Validate can embed several types that have one.
	root = fixture(t)
	write(t, root, "app/api/op.go", "package route\nimport \"net/http\""+models+"type Input struct{ V1; V2 }\nfunc (Input) Validate()error{return nil}\n// morph:POST\nfunc op(*http.Request,Input)(bool,error){panic(0)}\n")
	valid(t, root)
	// A field named Validate is fine when no embedded type has a Validate method.
	for _, fields := range []string{"Base; Validate bool §json:\"validate\"§", "F1; F2"} {
		root = fixture(t)
		write(t, root, "app/api/op.go", "package route\nimport \"net/http\""+models+"type F1 struct{ Validate bool §json:\"f1\"§ }\ntype F2 struct{ Validate bool §json:\"f2\"§ }\ntype Input struct{ "+fields+" }\n// morph:POST\nfunc op(*http.Request,Input)(bool,error){panic(0)}\n")
		valid(t, root)
	}
}

func TestPointerResultRename(t *testing.T) {
	root := fixture(t)
	write(t, root, "app/api/items/get.go", `package route
import "net/http"
type FetchResult struct { Name string §json:"name"§; Parent *FetchResult §json:"parent"§ }
// morph:GET
func fetch(*http.Request)(*FetchResult,error){return nil,nil}
`)
	ops, edits, ds, _ := Plan(root, "", nil)
	if len(ds) != 0 || len(edits) != 1 || !ops[0].Output.OperationLocal || shape(ops[0].Output) != "GetResult{name:string parent:^GetResult|null}|null" {
		t.Fatalf("%+v %+v", ops, ds)
	}
	// The key of a map in another operation keeps the name shared.
	root = fixture(t)
	write(t, root, "app/api/items/get.go", "package route\nimport \"net/http\"\ntype FetchResult string\n// morph:GET\nfunc fetch(*http.Request)(*FetchResult,error){return nil,nil}\n")
	write(t, root, "app/api/items/save.go", "package route\nimport \"net/http\"\n// morph:POST\nfunc save(*http.Request)(map[FetchResult]int,error){return nil,nil}\n")
	if ops := valid(t, root); ops[0].Output.Name != "FetchResult" || ops[0].Output.OperationLocal || ops[1].Output.Key.Name != "FetchResult" {
		t.Fatalf("%+v", ops)
	}
}

func TestModelDocs(t *testing.T) {
	root := fixture(t)
	write(t, root, "models/page.go", `package models
// Page is one page of results.
type Page[T any] struct {
	// Items on this page.
	Items []T §json:"items"§
}
`)
	write(t, root, "app/api/posts/[id]/byId.go", `package posts
import (
	"net/http"
	"example.test/app/models"
)
// ByIdInput selects a post.
type ByIdInput struct {
	// ID of the post.
	ID string §path:"id"§ // Not in the document.
	Lang *string §query:"lang"§ // Language of the response.
	Plain *string §query:"plain"§
}
// Returns one post.
//
// morph:GET
func byId(r *http.Request, in ByIdInput) (models.Page[string], error) { panic(0) }
`)
	write(t, root, "app/api/posts/[id]/save.go", `package posts
import (
	"net/http"
	"example.test/app/models"
)
// State of a post.
// morph:enum
type State string
const Draft State = "draft"
// These types have no comment of their own.
type (
	// Meta has details.
	Meta struct { Note string §json:"note"§ }
	Plain struct { Note string §json:"note"§ }
)
type SaveInput struct {
	PathParams
	State State §json:"state"§
	// morph:unused
	Meta §json:"meta"§ // Details of the post.
	// Page of links.
	models.Page[string] §json:"page"§
	Plain §json:"plain"§
	Nested struct {
		Deep string §json:"deep"§ // A nested field.
	} §json:"nested"§
}
// morph:POST
func save(r *http.Request, in SaveInput) (bool, error) { panic(0) }
`)
	ops := valid(t, root)
	equal := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	in, out := ops[0].Input, ops[0].Output
	equal("input", in.Doc, "ByIdInput selects a post.")
	equal("comment above a field and at the end of its line", in.Fields[0].Doc, "ID of the post.")
	equal("comment at the end of the line", in.Fields[1].Doc, "Language of the response.")
	equal("field without a comment", in.Fields[2].Doc, "")
	equal("generic output", out.Doc, "Page is one page of results.")
	equal("field of a generic output", out.Fields[0].Doc, "Items on this page.")

	in = ops[1].Input
	equal("input without a comment", in.Doc, "")
	equal("generated path field", in.Fields[0].Doc, "")
	equal("enum", in.Fields[1].Type.Doc, "State of a post.")
	equal("field with a directive above", in.Fields[2].Doc, "Details of the post.")
	equal("type in a group", in.Fields[2].Type.Doc, "Meta has details.")
	equal("embedded field with a tag", in.Fields[3].Doc, "Page of links.")
	equal("type without its own comment in a group", in.Fields[4].Type.Doc, "")
	equal("nested field", in.Fields[5].Type.Fields[0].Doc, "A nested field.")
}
