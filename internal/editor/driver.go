// Package editor presents Next route directories to Go tooling as ordinary packages.
package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"go/version"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/morphtools/morph/internal/contract"
)

// The external go/packages protocol supplies the environment to the driver
// process and sends unsaved buffers as base64-encoded bytes on stdin.
type request struct {
	Mode       int      `json:"mode"`
	BuildFlags []string `json:"build_flags"`
	Tests      bool
	Overlay    map[string][]byte
}

// Bits of the go/packages LoadMode in the request.
const (
	needDeps       = 1 << 4
	needExportFile = 1 << 5
	needTypes      = 1 << 6
)

// exportData reports whether the client loads types from compiled export data, as the default
// go/packages driver decides. gopls does not: it type-checks the sources itself. Building export
// data compiles every package and turns compile errors into errors without a position.
func (r request) exportData() bool {
	return r.Mode&needExportFile != 0 || r.Mode&needTypes != 0 && r.Mode&needDeps == 0
}

type response struct {
	NotHandled     bool `json:",omitempty"`
	Compiler, Arch string
	GoVersion      int
	Roots          []string
	Packages       []*metadata
}

type diagnostic struct {
	Pos, Msg string
	Kind     int
}

type metadata struct {
	ID, Name, PkgPath, ExportFile                                  string
	GoFiles, CompiledGoFiles, IgnoredFiles, OtherFiles, EmbedFiles []string
	Imports                                                        map[string]string
	Errors                                                         []diagnostic
}

type listed struct {
	Dir, ImportPath, Name, Export                                                   string
	DepOnly                                                                         bool
	GoFiles, CompiledGoFiles, IgnoredGoFiles, EmbedFiles, CgoFiles, SFiles, Imports []string
	ImportMap                                                                       map[string]string
	Error                                                                           *struct{ Pos, Err string }
}

type overlay struct {
	Replace map[string]string
	dirs    map[string]string // virtual directory to actual directory
	stubs   map[string]string // ParamValues stub in a route folder to its file in the cache
}

func (o *overlay) add(app, path, backing string) {
	dir := filepath.Dir(path)
	rel, _ := filepath.Rel(app, dir)
	virtual := filepath.Join(app, contract.VirtualPath(filepath.ToSlash(rel)))
	if virtual != dir {
		o.dirs[virtual] = dir
		path = filepath.Join(virtual, filepath.Base(path))
	}
	if path != backing {
		o.Replace[path] = backing
	}
}

// addStub adds the ParamValues helper that Next.js generates in the route package of route.go.
// gopls reads package files after the driver exits, so the stub lives in the user cache.
func (o *overlay) addStub(app, route string) error {
	f, err := parser.ParseFile(token.NewFileSet(), route, nil, parser.PackageClauseOnly)
	if err != nil {
		return nil // gopls reports the syntax error.
	}
	// os.UserCacheDir fails without HOME or with a relative XDG_CACHE_HOME, for example in a
	// systemd unit. Then skip the stub: gopls reports only ParamValues as undefined, and the other
	// packages keep working. A fixed name in the shared temporary folder is not safe.
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil
	}
	dir := filepath.Dir(route)
	sum := sha256.Sum256([]byte(dir))
	backing := filepath.Join(cache, "morph", "editor", hex.EncodeToString(sum[:8]), contract.ParamValuesFile)
	data := contract.ParamValuesStub(f.Name.Name)
	if old, err := os.ReadFile(backing); err != nil || !bytes.Equal(old, data) {
		if err := os.MkdirAll(filepath.Dir(backing), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(backing, data, 0600); err != nil {
			return err
		}
	}
	stub := filepath.Join(dir, contract.ParamValuesFile)
	o.stubs[stub] = backing
	o.add(app, stub, backing)
	return nil
}

func makeOverlay(app, cwd, tmp string, buffers map[string][]byte) (*overlay, error) {
	o := &overlay{Replace: map[string]string{}, dirs: map[string]string{}, stubs: map[string]string{}}
	for _, base := range []string{"src/app/api", "app/api"} {
		dir := filepath.Join(app, base)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() && strings.HasSuffix(path, ".go") {
				o.add(app, path, path)
				if d.Name() == "route.go" {
					return o.addStub(app, path)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for i, path := range slices.Sorted(maps.Keys(buffers)) {
		data := buffers[path]
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		if !strings.HasSuffix(path, ".go") {
			continue
		}
		backing := filepath.Join(tmp, fmt.Sprintf("buffer%d.go", i))
		if err := os.WriteFile(backing, data, 0600); err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(app, path)
		if strings.HasPrefix(rel, "src/app/api/") || strings.HasPrefix(rel, "app/api/") {
			o.add(app, path, backing)
		} else {
			o.Replace[path] = backing
		}
	}
	return o, nil
}

// Packages implements GOPACKAGESDRIVER. Go list selects active files and resolves
// module dependencies. Only the package directory is virtual, never the editor URI.
func Packages(app, workspace, cwd string, patterns []string, in io.Reader, out io.Writer) error {
	var req request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "morph-packages-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	o, err := makeOverlay(app, cwd, tmp, req.Overlay)
	if err != nil {
		return err
	}
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	overlayFile := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayFile, data, 0600); err != nil {
		return err
	}
	targets := map[string][]string{}
	for _, pat := range patterns {
		pat = strings.TrimPrefix(pat, "pattern=")
		switch {
		case pat == "builtin":
			targets[app] = append(targets[app], "builtin")
		case pat == "./..." || pat == "..." || pat == workspace+"/..." || pat == app+"/...":
			targets[app] = append(targets[app], "./...")
			for _, dir := range slices.Sorted(maps.Keys(o.dirs)) {
				targets[app] = append(targets[app], dir)
			}
			if workspace != app {
				if _, err := os.Stat(filepath.Join(workspace, "go.mod")); err == nil {
					targets[workspace] = []string{"./..."}
				}
			}
		case strings.HasPrefix(pat, "file="):
			file := strings.TrimPrefix(pat, "file=")
			if !filepath.IsAbs(file) {
				file = filepath.Join(cwd, file)
			}
			dir := filepath.Dir(file)
			rel, _ := filepath.Rel(app, dir)
			if !filepath.IsLocal(rel) {
				return json.NewEncoder(out).Encode(response{NotHandled: true})
			}
			targets[app] = append(targets[app], filepath.Join(app, contract.VirtualPath(filepath.ToSlash(rel))))
		case strings.Contains(pat, "/_morph_"):
			targets[app] = append(targets[app], pat)
		default:
			return json.NewEncoder(out).Encode(response{NotHandled: true})
		}
	}
	minor, _ := strconv.Atoi(strings.TrimPrefix(version.Lang(runtime.Version()), "go1."))
	arch := os.Getenv("GOARCH")
	if arch == "" {
		arch = runtime.GOARCH
	}
	result := response{Compiler: runtime.Compiler, Arch: arch, GoVersion: minor}
	seen := map[string]bool{}
	for _, dir := range slices.Sorted(maps.Keys(targets)) {
		args := []string{"list", "-e", "-deps", "-compiled", "-json=Dir,ImportPath,Name,Export,DepOnly,GoFiles,CompiledGoFiles,IgnoredGoFiles,EmbedFiles,CgoFiles,SFiles,Imports,ImportMap,Error", "-overlay", overlayFile}
		if req.exportData() {
			args = append(args, "-export")
		}
		if req.Tests {
			args = append(args, "-test")
		}
		args = append(args, req.BuildFlags...)
		args = append(args, "--")
		cmd := exec.Command("go", append(args, targets[dir]...)...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GOPACKAGESDRIVER=off")
		if dir == app {
			cmd.Env = append(cmd.Env, "CGO_ENABLED=0")
		}
		raw, err := cmd.Output()
		if exit, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("go list: %s", exit.Stderr)
		}
		if err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		for dec.More() {
			var p listed
			if err := dec.Decode(&p); err != nil {
				return err
			}
			// The wildcard also discovers invalid real directory names.
			if dir == app && o.duplicate(app, p) {
				continue
			}
			if !p.DepOnly {
				result.Roots = append(result.Roots, p.ImportPath)
			}
			if seen[p.ImportPath] {
				continue
			}
			m := o.metadata(p)
			seen[m.ID] = true
			result.Packages = append(result.Packages, m)
		}
	}
	slices.Sort(result.Roots)
	result.Roots = slices.Compact(result.Roots)
	return json.NewEncoder(out).Encode(result)
}

// Skip only the wildcard duplicates replaced by explicit virtual packages.
// A malformed user import elsewhere must still reach the editor.
func (o *overlay) duplicate(app string, p listed) bool {
	if p.Dir != "" || p.Error == nil || p.DepOnly || !strings.Contains(p.Error.Err, "malformed import path") {
		return false
	}
	for _, real := range o.dirs {
		rel, _ := filepath.Rel(app, real)
		if strings.HasSuffix(p.ImportPath, "/"+filepath.ToSlash(rel)) {
			return true
		}
	}
	return false
}

func (o *overlay) metadata(p listed) *metadata {
	dir := p.Dir
	if actual, ok := o.dirs[dir]; ok {
		dir = actual
	}
	paths := func(files []string) []string {
		for i, name := range files {
			if !filepath.IsAbs(name) {
				files[i] = filepath.Join(dir, name)
			}
			if backing, ok := o.stubs[files[i]]; ok {
				files[i] = backing
			}
		}
		return files
	}
	pkgPath, _, _ := strings.Cut(p.ImportPath, " [")
	m := &metadata{
		ID: p.ImportPath, Name: p.Name, PkgPath: pkgPath,
		ExportFile: p.Export, Imports: map[string]string{},
		GoFiles:         paths(append(p.GoFiles, p.CgoFiles...)),
		CompiledGoFiles: paths(p.CompiledGoFiles),
		OtherFiles:      paths(p.SFiles), IgnoredFiles: paths(p.IgnoredGoFiles), EmbedFiles: paths(p.EmbedFiles),
	}
	if len(m.CompiledGoFiles) == 0 {
		m.CompiledGoFiles = m.GoFiles
	}
	for _, key := range p.Imports {
		if key != "C" {
			m.Imports[key] = key
		}
	}
	for source, id := range p.ImportMap {
		delete(m.Imports, id)
		m.Imports[source] = id
	}
	if p.Error != nil {
		m.Errors = append(m.Errors, diagnostic{p.Error.Pos, p.Error.Err, 1})
	}
	return m
}
