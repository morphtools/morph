package scan

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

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
	root := t.TempDir()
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
	if f[0].Type.Kind != "enum" || !slices.Equal(f[0].Type.Values, []string{"active", "draft"}) || f[1].Type.Codec != "bigint" || !f[2].Optional || f[2].Type.Nullable || f[2].Type.Codec != "date" || !f[3].Type.Nullable || f[3].Type.Elem.Kind != "string" || !f[4].Type.Nullable || f[5].Type.Length != 3 || f[5].Type.Elem.Kind != "uint8" {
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
		{"catch/[...id]", "104", "// morph:GET\nfunc get(*http.Request)(bool,error){panic(0)}"},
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
		{"bare", "201", "// morph:GET\nfunc get(*http.Request)(int64,error){panic(0)}"},
		{"result", "201", "// morph:GET\nfunc get(*http.Request)(*string,error){panic(0)}"},
		{"empty", "202", "// morph:enum\ntype E string\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"grouped", "202", "// morph:enum\ntype (E string)\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"codec", "201", "type E string\nfunc (*E) UnmarshalJSON([]byte)error{return nil}\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
		{"text", "201", "type E string\nfunc (E) MarshalText()([]byte,error){panic(0)}\n// morph:GET\nfunc get(*http.Request)(E,error){panic(0)}"},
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
		"A int", "A float32", "A map[string]int", "A any", "A []byte", "A []B", "A [33]string", "A **string", "A *[]string", "A *Input", "A int64", "A []uint64",
		"A string §json:\"x,string\"§", "A string §json:\"x,omitempty\"§", "A *string §json:\"x,omitzero\"§",
		"A string §json:\"x\" morph:\"date\"§", "A string §json:\"x\" morph:\"bigint\"§",
		"A uint64 §json:\"x,string\" morph:\"bigint\" morph:\"bigint\"§",
		"A string §json:\"x\" query:\"y\"§", "A string §json:\"\"§", "A string §json:\"x\"§; B bool §query:\"x\"§",
		"A string §query:\"x,optional\"§", "A []string §query:\"x\"§", "A *int64 §path:\"x\"§", "A bool §path:\"x\"§",
		"A string §json:\"constructor\"§", "A string §other:\"x\"§", "A string §json:\"x\" json:\"x\"§", "A string §json:x§",
		"A struct{ X bool §query:\"x\"§ } §json:\"a\"§", "B",
	}
	for i, c := range cases {
		if !strings.Contains(c, "§") && c != "B" {
			c += " §json:\"a\"§"
		}
		write(t, root, fmt.Sprintf("app/api/item%d/op.go", i), `package route
import "net/http"
type B uint8
type Input struct{`+c+`}
// morph:PUT
func put(*http.Request,Input)(string,error){panic(0)}
`)
	}
	_, ds := Scan(root)
	for i, c := range cases {
		if !slices.ContainsFunc(ds, func(d contract.Diagnostic) bool {
			return d.Source == fmt.Sprintf("app/api/item%d/op.go", i) && d.Line == 4 && strings.HasPrefix(d.Code, "MORPH2")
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
	if len(ds) != 4 {
		t.Fatalf("%+v", ds)
	}
	for _, d := range ds {
		if d.Code != "MORPH103" && (d.Code != "MORPH105" || !strings.Contains(d.Message, ".go:")) {
			t.Fatal(d)
		}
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
 ID int64 §json:"id"§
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

func TestOnlyGeneratedParamsMayBeEmbedded(t *testing.T) {
	for _, fields := range []string{"*PathParams", "PathParams §json:\"params\"§", "PathParams; ID string §query:\"other\"§", "Other", "PathParams; Other string §query:\"id\"§"} {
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
	for _, name := range []string{"bad-name", "func", "constructor", "params", "morphGET"} {
		root := fixture(t)
		write(t, root, "app/api/"+name+".go", "package route\nimport \"net/http\"\n// morph:GET\nfunc hello(*http.Request)(bool,error){return true,nil}")
		if _, edits, ds := Plan(root, "", nil); len(ds) == 0 || ds[0].Code != "MORPH104" || len(edits) != 0 {
			t.Fatal(name, edits, ds)
		}
	}
	root := fixture(t)
	write(t, root, "app/api/combined.go", `package route
import "net/http"
// morph:GET
func hello(*http.Request)(bool,error){return true,nil}
// morph:POST
func save(*http.Request)(bool,error){return true,nil}
`)
	if _, edits, ds := Plan(root, "", nil); len(ds) != 1 || ds[0].Code != "MORPH105" || len(edits) != 0 {
		t.Fatal(edits, ds)
	}
}
