package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/morphtools/morph/internal/editor"
	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/output"
	"github.com/morphtools/morph/internal/setup"
)

const (
	modulePath = "github.com/morphtools/morph"
	toolPath   = modulePath + "/cmd/morph"
	corePkg    = "@morphtools/core"
)

type setupOptions struct {
	workspace string
	module    string
	dryRun    bool
	// version is the Morph release that this binary belongs to, or "" for a development build.
	version string
	// run runs a command in the app. Tests replace it.
	run func(dir string, name string, args ...string) error
}

type setupReport struct {
	Version int      `json:"version"`
	App     string   `json:"app"`
	DryRun  bool     `json:"dryRun"`
	Changes []string `json:"changes"`
	Manual  []string `json:"manual"`
	Error   string   `json:"error,omitempty"`
}

// setupApp brings a Next.js app to a working Morph setup. Every step checks the current state first,
// so a second run changes nothing. With dryRun, it only reports the changes.
func setupApp(root string, opts setupOptions) (setupReport, error) {
	r := setupReport{Version: 1, App: root, DryRun: opts.dryRun, Changes: []string{}, Manual: []string{}}
	pkg, err := readPackage(root)
	if err != nil {
		return r, err
	}
	if !pkg.has("next") {
		return r, fmt.Errorf("package.json does not list next. Run morph init from the root of a Next.js app")
	}
	if err := checkNext(root, pkg); err != nil {
		return r, err
	}
	if _, err := loadConfig(root); err != nil {
		return r, err
	}
	change := func(text string, apply func() error) error {
		r.Changes = append(r.Changes, text)
		if opts.dryRun {
			return nil
		}
		return apply()
	}
	command := func(name string, args ...string) error {
		return change(strings.Join(append([]string{name}, args...), " "), func() error {
			return opts.run(root, name, args...)
		})
	}

	// Go module and tool.
	mod, err := readModule(root)
	if err != nil {
		return r, err
	}
	if mod == nil {
		name := opts.module
		if name == "" {
			name = moduleName(pkg.Name, root)
		}
		if err := command("go", "mod", "init", name); err != nil {
			return r, err
		}
	}
	declared := mod != nil && mod.declares(toolPath)
	version := opts.version
	if declared {
		version = mod.version()
	} else {
		if version == "" {
			return r, fmt.Errorf("this development build of Morph cannot choose a version. Run go get -tool %s@latest first", toolPath)
		}
		if err := command("go", "get", "-tool", toolPath+"@"+version); err != nil {
			return r, err
		}
	}

	// npm package, at the same version as the Go tool.
	if !pkg.has(corePkg) {
		if version == "" {
			r.Manual = append(r.Manual, fmt.Sprintf("Install %s at the same version as %s in go.mod.", corePkg, modulePath))
		} else {
			manager := packageManager(root)
			verb := "add"
			if manager == "npm" {
				verb = "install"
			}
			if err := command(manager, verb, corePkg+"@"+strings.TrimPrefix(version, "v")); err != nil {
				return r, err
			}
		}
	}

	// next.config and package.json scripts.
	if err := nextConfig(root, &r, change); err != nil {
		return r, err
	}
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return r, err
	}
	scripts, manual, err := setup.Scripts(raw)
	if err != nil {
		return r, err
	}
	r.Manual = append(r.Manual, manual...)
	fix := `Make the "dev" script run "morph dev" and the "build" script run "morph check && next build".`
	if err := writeChange(root, "package.json", raw, scripts, fix, &r, change); err != nil {
		return r, err
	}

	// morph.json, with the trailing slash of next.config, and editor support.
	_, trailingSlash := nextTrailingSlash(root)
	morphJSON, err := os.ReadFile(filepath.Join(root, "morph.json"))
	switch {
	case os.IsNotExist(err):
		unit := setup.Indent(raw)
		if unit == "" {
			unit = "  "
		}
		data := "{\n" + unit + "\"basePath\": \"\",\n"
		if trailingSlash {
			data += unit + "\"trailingSlash\": true,\n"
		}
		data += unit + "\"adapters\": []\n}\n"
		if err := change("morph.json", func() error { return writeNew(filepath.Join(root, "morph.json"), data) }); err != nil {
			return r, err
		}
	case err != nil:
		return r, err
	case trailingSlash:
		fix := `Set "trailingSlash": true in morph.json, because next.config sets trailingSlash: true.`
		if updated, ok := setup.MorphTrailingSlash(morphJSON); !ok {
			r.Manual = append(r.Manual, fix)
		} else if err := writeChange(root, "morph.json", morphJSON, updated, fix, &r, change); err != nil {
			return r, err
		}
	}
	if declared || !opts.dryRun {
		files, err := editor.Init(root, opts.workspace, !opts.dryRun)
		if err != nil {
			return r, err
		}
		for _, file := range files {
			r.Changes = append(r.Changes, relative(root, file))
		}
	} else {
		// Without the tool in go.mod, the editor check cannot run yet. A new app gets both files.
		for _, name := range []string{"morph-packages", "settings.json"} {
			r.Changes = append(r.Changes, relative(root, filepath.Join(opts.workspace, ".vscode", name)))
		}
	}

	// Linters and formatters skip the generated folder.
	return r, ignores(root, pkg, &r, change)
}

// minNext is the first Next.js release with experimental Go routes (experimental.goRoutes).
const minNext = "16.5.0"

// checkNext stops init, before any change, in an app whose Next.js has no Go routes. The installed
// next package decides, because it is the version that runs. Without one, the lowest version that
// package.json allows decides. A range that this check cannot read, such as "latest" or "catalog:",
// does not stop init.
func checkNext(root string, pkg packageJSON) error {
	version := installedNext(root)
	found := "Next.js " + version + " is installed"
	if version == "" {
		version = pkg.Dependencies["next"]
		if version == "" {
			version = pkg.DevDependencies["next"]
		}
		found = fmt.Sprintf("package.json allows next %q", version)
	}
	if !olderThanMinNext(version) {
		return nil
	}
	return fmt.Errorf("%s, but Morph needs Next.js %s or later, the first version with experimental Go routes (experimental.goRoutes). morph init made no changes. Upgrade Next.js to %s or later, then run morph init again", found, minNext, minNext)
}

// installedNext returns the version of the next package that Node.js resolves from root, or "".
func installedNext(root string) string {
	for dir := root; ; dir = filepath.Dir(dir) {
		data, err := os.ReadFile(filepath.Join(dir, "node_modules", "next", "package.json"))
		if err == nil {
			var pkg struct{ Version string }
			json.Unmarshal(stripBOM(data), &pkg)
			return pkg.Version
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

// npmVersion matches one npm version, or a range with one lower bound such as ^16.5.1, ~16.5, >=16.5.0 or 16.x.
var npmVersion = regexp.MustCompile(`^(?:\^|~|>=|=)?\s*v?(\d+)(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(-[0-9A-Za-z.-]+)?$`)

// olderThanMinNext reports whether the lowest version that an npm version or range allows is older
// than minNext. A prerelease of minNext, such as 16.5.0-canary.1, is older. It returns false when it
// cannot read the range.
func olderThanMinNext(version string) bool {
	got, prerelease, ok := lowestVersion(version)
	if !ok {
		return false
	}
	want, _, _ := lowestVersion(minNext)
	if c := slices.Compare(got, want); c != 0 {
		return c < 0
	}
	return prerelease
}

// lowestVersion returns the major, minor and patch numbers of the lowest version that an npm version
// or range allows, and whether that version is a prerelease.
func lowestVersion(version string) (numbers []int, prerelease, ok bool) {
	m := npmVersion.FindStringSubmatch(strings.TrimSpace(version))
	if m == nil {
		return nil, false, false
	}
	for _, part := range m[1:4] {
		n, _ := strconv.Atoi(part) // A missing part or a wildcard is 0.
		numbers = append(numbers, n)
	}
	return numbers, m[4] != "", true
}

var nextConfigNames = []string{"next.config.ts", "next.config.mts", "next.config.mjs", "next.config.js", "next.config.cjs"}

// nextTrailingSlash returns the name of the Next.js config and whether it clearly sets
// trailingSlash: true.
func nextTrailingSlash(root string) (string, bool) {
	for _, name := range nextConfigNames {
		if raw, err := os.ReadFile(filepath.Join(root, name)); err == nil {
			return name, setup.TrailingSlash(raw)
		}
	}
	return "", false
}

func nextConfig(root string, r *setupReport, change func(string, func() error) error) error {
	for _, name := range nextConfigNames {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		fix := fmt.Sprintf("Add experimental: { goRoutes: true } to the configuration in %s.", name)
		updated, ok := setup.NextConfig(raw)
		if !ok {
			r.Manual = append(r.Manual, fix)
			return nil
		}
		return writeChange(root, name, raw, updated, fix, r, change)
	}
	_, err := os.Stat(filepath.Join(root, "tsconfig.json"))
	name, data := setup.NewNextConfig(err == nil)
	return change(name, func() error { return writeNew(filepath.Join(root, name), string(data)) })
}

func ignores(root string, pkg packageJSON, r *setupReport, change func(string, func() error) error) error {
	dir := layout.Detect(root).Client
	configs := []struct {
		names []string
		patch func([]byte, string) ([]byte, bool)
		fix   string
	}{
		{[]string{"eslint.config.mjs", "eslint.config.js", "eslint.config.ts", "eslint.config.mts", "eslint.config.cjs"}, setup.ESLint, "Add \"%s/**\" to the ignored files in %s."},
		{[]string{".oxlintrc.json"}, setup.IgnorePatterns, "Add \"%s/**\" to ignorePatterns in %s."},
		{[]string{".oxfmtrc.json", ".oxfmtrc.jsonc"}, setup.IgnorePatterns, "Add \"%s/**\" to ignorePatterns in %s."},
	}
	for _, config := range configs {
		for _, name := range config.names {
			raw, err := os.ReadFile(filepath.Join(root, name))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			fix := fmt.Sprintf(config.fix, dir, name)
			updated, ok := config.patch(raw, dir)
			if !ok {
				r.Manual = append(r.Manual, fix)
			} else if err := writeChange(root, name, raw, updated, fix, r, change); err != nil {
				return err
			}
			break
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, ".prettierignore"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil || pkg.has("prettier") {
		return writeChange(root, ".prettierignore", raw, setup.IgnoreFile(raw, dir), "Add "+dir+" to .prettierignore.", r, change)
	}
	return nil
}

// writeChange writes updated to the file when it differs from raw, and keeps the file mode. Like
// the editor setup, it does not replace a symbolic link or another special file: it asks for the
// change by hand with fix, so a shared target is not left behind.
func writeChange(root, name string, raw, updated []byte, fix string, r *setupReport, change func(string, func() error) error) error {
	if string(raw) == string(updated) {
		return nil
	}
	path := filepath.Join(root, name)
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		r.Manual = append(r.Manual, fmt.Sprintf("%s is a symbolic link or another special file, so morph init did not change it. %s", name, fix))
		return nil
	}
	return change(name, func() error {
		mode := os.FileMode(0644)
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
		return output.Replace(path, updated, mode)
	})
}

func writeNew(path, data string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func relative(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}

type packageJSON struct {
	Name                          string
	Dependencies, DevDependencies map[string]string
}

func (p packageJSON) has(name string) bool {
	return p.Dependencies[name] != "" || p.DevDependencies[name] != ""
}

func readPackage(root string) (packageJSON, error) {
	var pkg packageJSON
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if os.IsNotExist(err) {
		return pkg, fmt.Errorf("package.json not found. Run morph init from the root of a Next.js app")
	}
	if err != nil {
		return pkg, err
	}
	if err := json.Unmarshal(stripBOM(data), &pkg); err != nil {
		return pkg, fmt.Errorf("package.json: %w", err)
	}
	return pkg, nil
}

type goModule struct {
	Require []struct{ Path, Version string }
	Replace []struct{ Old struct{ Path string } }
	Tool    []struct{ Path string }
}

// readModule reads go.mod in root, or returns nil when there is none.
func readModule(root string) (*goModule, error) {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); os.IsNotExist(err) {
		return nil, nil
	}
	cmd := exec.Command("go", "mod", "edit", "-json")
	cmd.Dir = root
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("read go.mod: %w", err)
	}
	var mod goModule
	return &mod, json.Unmarshal(data, &mod)
}

func (m *goModule) declares(tool string) bool {
	for _, t := range m.Tool {
		if t.Path == tool {
			return true
		}
	}
	return false
}

// version is the Morph release that go.mod requires, or "" when go.mod replaces it with a local copy.
func (m *goModule) version() string {
	for _, r := range m.Replace {
		if r.Old.Path == modulePath {
			return ""
		}
	}
	for _, r := range m.Require {
		if r.Path == modulePath && isRelease(r.Version) {
			return r.Version
		}
	}
	return ""
}

var (
	release = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
	pseudo  = regexp.MustCompile(`\d{14}-[0-9a-f]{12}$`)
)

func isRelease(v string) bool {
	return release.MatchString(v) && !pseudo.MatchString(v)
}

// buildVersion is the Morph release of this binary: set by go run or go install with a version, and
// by go tool when go.mod requires a release.
func buildVersion() string {
	if m := morphModule(); m != nil && m.Replace == nil && isRelease(m.Version) {
		return m.Version
	}
	return ""
}

// morphModule is the Morph module that Go recorded in this binary, or nil.
func morphModule() *debug.Module {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
		if m.Path == modulePath {
			return m
		}
	}
	return nil
}

var invalidModule = regexp.MustCompile(`[^a-z0-9._~/-]+`)

// moduleName derives a Go module path from the npm package name or the folder name.
func moduleName(pkgName, root string) string {
	for _, name := range []string{strings.TrimPrefix(pkgName, "@"), filepath.Base(root)} {
		name = strings.Trim(invalidModule.ReplaceAllString(strings.ToLower(name), "-"), "-./")
		if name != "" {
			return name
		}
	}
	return "app"
}

// packageManager chooses the package manager from the nearest lockfile, then from the command that
// started morph, then npm.
func packageManager(root string) string {
	locks := []struct{ file, manager string }{
		{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"},
	}
	for dir := root; ; dir = filepath.Dir(dir) {
		for _, lock := range locks {
			if _, err := os.Stat(filepath.Join(dir, lock.file)); err == nil {
				return lock.manager
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	agent := os.Getenv("npm_config_user_agent")
	for _, manager := range []string{"pnpm", "yarn", "bun"} {
		if strings.HasPrefix(agent, manager+"/") {
			return manager
		}
	}
	return "npm"
}

// runCommand runs a setup command. Its output goes to standard error, so --json output stays clean.
func runCommand(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func printSetup(r setupReport, failed bool) {
	switch {
	case failed && r.DryRun:
		fmt.Printf("Dry run. morph init stopped. Before the error, it would make these changes in %s:\n", r.App)
	case failed:
		fmt.Printf("morph init stopped after these changes in %s:\n", r.App)
	case len(r.Changes) == 0:
		fmt.Printf("Morph is already set up in %s.\n", r.App)
	case r.DryRun:
		fmt.Printf("Dry run. morph init would make these changes in %s:\n", r.App)
	default:
		fmt.Printf("Set up Morph in %s:\n", r.App)
	}
	vscode := false
	for _, c := range r.Changes {
		fmt.Printf("  %s\n", c)
		vscode = vscode || strings.Contains(c, ".vscode")
	}
	if len(r.Manual) > 0 {
		fmt.Println("Do these steps by hand, then run morph init again:")
		for _, m := range r.Manual {
			fmt.Printf("  - %s\n", m)
		}
	}
	if vscode && !r.DryRun && !failed {
		fmt.Println("In VS Code, run \"Go: Restart Language Server\".")
	}
}
