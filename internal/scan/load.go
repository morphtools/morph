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
	"regexp"
	"slices"
	"strings"
)

type packageInfo struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	Standard                bool
	Error                   *struct{ Err string }
}

type loader struct {
	*scanState
	module   struct{ Path, Dir string }
	metadata map[string]packageInfo
	standard types.Importer
	packages map[string]*types.Package
}

func (s *scanState) list(args ...string) ([]byte, error) {
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Dir = s.root
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0")
	out, err := cmd.Output()
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("go list: %s", strings.TrimSpace(string(e.Stderr)))
	}
	return out, err
}

// Use export data for the standard library. Check application dependencies
// from source to retain comments, field positions and private enum constants.
func (s *scanState) load(imports map[string]bool) (*loader, error) {
	l := &loader{scanState: s, metadata: map[string]packageInfo{}, packages: map[string]*types.Package{}}
	mod, err := s.list("-m", "-json")
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(mod, &l.module); err != nil {
		return nil, err
	}
	if l.module.Dir == "" {
		return nil, fmt.Errorf("no Go module found for the app")
	}
	args := []string{"-e", "-deps", "-export", "-json=ImportPath,Dir,GoFiles,Standard,Export,Error", "--"}
	if len(imports) > 0 {
		data, err := s.list(append(args, slices.Sorted(maps.Keys(imports))...)...)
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

var invalidImport = regexp.MustCompile(`[^a-zA-Z0-9._~-]`)

// Escape virtual Next segments without conflating them with real Go directories.
func (l *loader) identity(dir string) string {
	rel, _ := filepath.Rel(l.module.Dir, dir)
	segments := strings.Split(filepath.ToSlash(rel), "/")
	for i, v := range segments {
		if invalidImport.MatchString(v) || strings.HasPrefix(v, "_morph_") {
			segments[i] = fmt.Sprintf("_morph_%x", v)
		}
	}
	return l.module.Path + "/" + strings.Join(segments, "/")
}

func (l *loader) Import(path string) (*types.Package, error) {
	p, ok := l.metadata[path]
	if !ok {
		return nil, fmt.Errorf("unknown import %q", path)
	}
	if p.Standard {
		return l.standard.Import(path)
	}
	if pkg, seen := l.packages[path]; seen {
		if pkg == nil {
			return nil, fmt.Errorf("cyclic or invalid import %q", path)
		}
		return pkg, nil
	}
	l.packages[path] = nil
	var files []*ast.File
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
	if len(files) == 0 {
		if p.Error != nil {
			return nil, fmt.Errorf("%s", p.Error.Err)
		}
		return nil, fmt.Errorf("no active Go files for %q", path)
	}
	pkg, err := l.check(path, files)
	if err != nil {
		return nil, err
	}
	l.packages[path] = pkg
	return pkg, nil
}

func (l *loader) check(path string, files []*ast.File) (*types.Package, error) {
	cfg := types.Config{Importer: l, Error: func(err error) {
		e := err.(types.Error)
		l.report(l.at(e.Pos), "MORPH002", e.Msg, "Fix the Go declaration or import.")
	}}
	pkg, err := cfg.Check(path, l.files, files, l.info)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok == token.TYPE {
					l.readEnums(pkg, d)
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
