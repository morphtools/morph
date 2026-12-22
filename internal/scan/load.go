package scan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"

	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

type packageInfo struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	Standard                bool
	Error                   *struct{ Err string }
}

type module struct{ Path, Dir string }

type loader struct {
	*scanState
	module   module
	metadata map[string]packageInfo
	standard types.Importer
	packages map[string]*types.Package
	failed   map[string]error
}

func (s *scanState) list(flags []string, args ...string) ([]byte, error) {
	args = append(flags, args...)
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Dir = s.root
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0")
	if s.previewMod != "" {
		// A dry run may use cached dependencies, but must not fetch new ones.
		cmd.Env = append(cmd.Env, "GOPROXY=off")
	}
	out, err := cmd.Output()
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("go list: %s", strings.TrimSpace(string(e.Stderr)))
	}
	return out, err
}

// Use export data for the standard library. Check application dependencies
// from source to retain comments, field positions and private enum constants.
func (s *scanState) load(imports map[string]bool) (*loader, error) {
	l := &loader{scanState: s, metadata: map[string]packageInfo{}, packages: map[string]*types.Package{}, failed: map[string]error{}}
	var flags []string
	if s.previewMod != "" {
		dir, err := os.MkdirTemp("", "morph-preview-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		flags, err = previewFlags(dir, s.root, s.previewMod)
		if err != nil {
			return nil, err
		}
	}
	mod, err := s.list(flags, "-m", "-json")
	if err != nil {
		return nil, err
	}
	if l.module, err = appModule(mod, s.root); err != nil {
		return nil, err
	}
	args := []string{"-e", "-deps", "-export", "-json=ImportPath,Dir,GoFiles,Standard,Export,Error", "--"}
	if len(imports) > 0 {
		data, err := s.list(flags, append(args, slices.Sorted(maps.Keys(imports))...)...)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		for dec.More() {
			var p packageInfo
			if err := dec.Decode(&p); err != nil {
				return nil, err
			}
			l.metadata[p.ImportPath] = p
		}
	}
	l.standard = importer.ForCompiler(s.files, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(l.metadata[path].Export)
	})
	return l, nil
}

// The overlay lets Go discover the new module. The alternate modfile keeps any
// changes Go makes to the module and its checksums in the temporary folder.
func previewFlags(dir, root, goMod string) ([]string, error) {
	mod := filepath.Join(dir, "preview.mod")
	if err := os.WriteFile(mod, []byte(goMod), 0600); err != nil {
		return nil, err
	}
	data, err := json.Marshal(map[string]map[string]string{"Replace": {filepath.Join(root, "go.mod"): mod}})
	if err != nil {
		return nil, err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		return nil, err
	}
	return []string{"-overlay=" + overlay, "-modfile=" + mod, "-mod=mod"}, nil
}

// appModule picks the module that contains the app root. With a go.work file,
// go list prints one JSON object for each workspace module.
func appModule(data []byte, root string) (module, error) {
	var modules []module
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var m module
		if err := dec.Decode(&m); err != nil {
			return module{}, err
		}
		modules = append(modules, m)
	}
	if len(modules) == 1 && modules[0].Dir != "" {
		return modules[0], nil
	}
	root = filepath.Clean(root)
	var best module
	for _, m := range modules {
		dir := filepath.Clean(m.Dir)
		inside := dir == root || strings.HasPrefix(root, dir+string(filepath.Separator))
		if m.Dir != "" && inside && len(dir) > len(best.Dir) {
			best = m
		}
	}
	if best.Dir == "" {
		return module{}, fmt.Errorf("no Go module found for the app")
	}
	return best, nil
}

func (l *loader) identity(dir string) string {
	rel, _ := filepath.Rel(l.module.Dir, dir)
	return l.module.Path + "/" + contract.VirtualPath(filepath.ToSlash(rel))
}

func (l *loader) Import(path string) (*types.Package, error) {
	p, ok := l.metadata[path]
	if !ok {
		return nil, fmt.Errorf("unknown import %q", path)
	}
	if p.Standard {
		return l.standard.Import(path)
	}
	if err, failed := l.failed[path]; failed {
		return nil, err
	}
	if pkg, seen := l.packages[path]; seen {
		if pkg == nil {
			return nil, fmt.Errorf("import cycle through %q", path)
		}
		return pkg, nil
	}
	l.packages[path] = nil
	pkg, err := l.source(path, p)
	if err != nil {
		// Every later importer gets the same error, so a broken shared
		// package does not look like a cycle in the second route folder.
		delete(l.packages, path)
		l.failed[path] = err
		return nil, err
	}
	l.packages[path] = pkg
	return pkg, nil
}

// source checks an imported package from source. When the package has syntax
// or type errors, they are already reported at their own lines, so the error
// for the importers only points at the first one.
func (l *loader) source(path string, p packageInfo) (*types.Package, error) {
	var files []*ast.File
	reported := len(l.diagnostics)
	for _, name := range p.GoFiles {
		file := filepath.Join(p.Dir, name)
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if generatedRoute(name, data) {
			continue
		}
		if f := l.parse(file, data); f != nil {
			files = append(files, f)
		}
	}
	if len(l.diagnostics) > reported {
		return nil, l.broken(l.diagnostics[reported].Location)
	}
	if len(files) == 0 {
		if p.Error != nil {
			return nil, fmt.Errorf("%s", p.Error.Err)
		}
		return nil, fmt.Errorf("no active Go files for %q", path)
	}
	pkg, err := l.check(path, files)
	if e, ok := err.(types.Error); ok {
		return nil, l.broken(l.at(e.Pos))
	}
	return pkg, err
}

func (l *loader) broken(at contract.Location) error {
	return fmt.Errorf("it has errors, see %s:%d:%d", at.Source, at.Line, at.Column)
}

func (l *loader) check(path string, files []*ast.File) (*types.Package, error) {
	previous := -1
	cfg := types.Config{Importer: l, Error: func(err error) {
		e := err.(types.Error)
		at := l.at(e.Pos)
		// go/types prefixes related locations with a tab. Keep them with the primary error.
		if detail, ok := strings.CutPrefix(e.Msg, "\t"); ok && previous >= 0 {
			l.diagnostics[previous].Message += fmt.Sprintf(" (%s:%d:%d: %s)", at.Source, at.Line, at.Column, detail)
			return
		}
		previous = len(l.diagnostics)
		l.report(at, "MORPH002", e.Msg, "Fix the Go declaration or import.")
	}}
	pkg, err := cfg.Check(path, l.files, files, l.info)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		l.readDocs(f)
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok == token.TYPE {
					l.readEnums(pkg, d)
					l.readDefinitions(d)
				}
			case *ast.FuncDecl:
				if d.Recv != nil && d.Name.Name == "Validate" {
					l.validators[l.info.Defs[d.Name].(*types.Func)] = d
				}
			}
		}
	}
	return pkg, nil
}
