package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/morphtools/morph/internal/agents"
	"github.com/morphtools/morph/internal/contract"
	"github.com/morphtools/morph/internal/editor"
	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/output"
	"github.com/morphtools/morph/internal/scan"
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
	// noAgentFiles skips AGENTS.md and CLAUDE.md.
	noAgentFiles bool
	// version is the Morph release that this binary belongs to, or "" for a development build.
	version string
	// run runs a command in the app. Tests replace it.
	run func(dir string, name string, args ...string) error
}

type setupReport struct {
	Version     int                   `json:"version"`
	App         string                `json:"app"`
	DryRun      bool                  `json:"dryRun"`
	Changes     []string              `json:"changes"`
	Removed     []string              `json:"removed,omitempty"`
	Manual      []string              `json:"manual"`
	Diagnostics []contract.Diagnostic `json:"diagnostics,omitempty"`
	// Warnings do not fail init.
	Warnings []string `json:"warnings"`
	Error    string   `json:"error,omitempty"`
	updating bool     // The app already declared both the Go tool and the npm package.
	// unproven is true when a warning says that Morph cannot tell whether Next.js receives
	// experimental: { goRoutes: true }.
	unproven bool
}

// setupApp brings a Next.js app to a working Morph setup. Every step checks the current state first,
// so a second run changes nothing. With dryRun, it only reports the changes.
func setupApp(root string, opts setupOptions) (r setupReport, err error) {
	r = setupReport{Version: 1, App: root, DryRun: opts.dryRun, Changes: []string{}, Manual: []string{}, Warnings: []string{}}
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
	// A refused link can also set the wrong layout, as a root app link without a target does in a
	// src app, so init checks the links before it writes files that depend on the layout.
	if err := output.CheckLinks(root); err != nil {
		return r, err
	}
	record := func(text string) {
		if !slices.Contains(r.Changes, text) {
			r.Changes = append(r.Changes, text)
		}
	}
	change := func(text string, apply func() error) error {
		if !opts.dryRun {
			if err := apply(); err != nil {
				return err
			}
		}
		record(text)
		return nil
	}
	cfg, err := loadConfig(root)
	if err != nil {
		return r, err
	}
	command := func(files []string, name string, args ...string) error {
		return runChange(root, opts.dryRun, opts.run, record, files, name, args...)
	}

	// The Morph version comes from go.mod when it declares the tool, else from this binary.
	mod, err := readModule(root)
	if err != nil {
		return r, err
	}
	declared := mod != nil && mod.declares(toolPath)
	r.updating = declared && pkg.has(corePkg)
	version := opts.version
	if declared {
		version = mod.version()
	} else if version == "" {
		return r, fmt.Errorf("this development build of Morph cannot choose a version. Run go get -tool %s@latest first", toolPath)
	}

	beforeCommands := len(r.Changes)
	// npm package, at the same version as the Go tool. The package manager runs before the Go
	// changes, because it is the step that fails most often (a registry, a lockfile, a dependency
	// that it cannot install). When it fails, init has not changed go.mod yet.
	if version == "" && !pkg.has(corePkg) {
		r.Manual = append(r.Manual, fmt.Sprintf("Install %s at the same version as %s in go.mod.", corePkg, modulePath))
	}
	if version != "" {
		if err := installPackages(root, pkg, pkg.morphPackages(), strings.TrimPrefix(version, "v"), nil, command); err != nil {
			return r, err
		}
	}

	// Go module and tool.
	var previewMod string
	goFiles := []string{"go.mod", "go.sum"}
	if mod == nil {
		name := opts.module
		if name == "" {
			name = moduleName(pkg.Name, root)
		}
		if opts.dryRun {
			previewMod = fmt.Sprintf("module %q\ngo %s\nrequire %s %s\n", name, goVersion, modulePath, version)
		}
		if err := command(goFiles, "go", "mod", "init", name); err != nil {
			return r, err
		}
		// go mod init writes the patch release of the local Go, such as go 1.27.5. A teammate with an
		// older patch release would then need another Go toolchain, so keep the release that Morph needs.
		if !opts.dryRun {
			if err := opts.run(root, "go", "mod", "edit", "-go="+goVersion); err != nil {
				return r, err
			}
		}
	} else if opts.dryRun && !declared {
		// Keep the app's module path, dependencies and replacements without writing go.mod.
		cmd := exec.Command("go", "mod", "edit", "-print", "-require="+modulePath+"@"+version)
		cmd.Dir = root
		data, err := cmd.Output()
		if err != nil {
			return r, fmt.Errorf("preview go.mod: %w", err)
		}
		previewMod = string(data)
	}
	if !declared {
		if err := command(goFiles, "go", "get", "-tool", toolPath+"@"+version); err != nil {
			return r, err
		}
	}

	if opts.dryRun && len(r.Changes) > beforeCommands {
		r.Warnings = append(r.Warnings, "The listed commands can also change package manifests, lockfiles and Go module files. The dry run cannot list those changes.")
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
	r.Warnings = append(r.Warnings, pkg.webpackWarnings()...)
	fix := `Make the "dev" script run "morph dev" and the "build" script run "morph check && next build".`
	if err := writeChange(root, "package.json", raw, scripts, fix, &r, change); err != nil {
		return r, err
	}

	// morph.config.json, with the base path and the trailing slash of next.config, and editor
	// support. init copies only values that it can prove. A value that it cannot read is a warning
	// on every run, as in morph check: next.config can be right, so a step by hand would fail every
	// run.
	next := setup.FindNextConfig(root)
	name, settings := cmp.Or(next.Name, "next.config"), next.Settings()
	if next.Err != nil {
		settings = setup.NextSettings{BasePathKnown: true, TrailingSlashKnown: true} // The scan warns.
	}
	r.Warnings = append(r.Warnings, unknownInitSettings(next, settings)...)
	trailingSlash := settings.TrailingSlashKnown && settings.TrailingSlash
	base, baseKnown := settings.BasePath, settings.BasePathKnown
	previous := cfg
	morphJSON, err := os.ReadFile(filepath.Join(root, configFile))
	switch {
	case os.IsNotExist(err):
		unit := setup.Indent(raw)
		if unit == "" {
			unit = "  "
		}
		basePath := ""
		switch {
		case baseKnown && basePathPattern.MatchString(base):
			basePath = base
		case baseKnown:
			r.Manual = append(r.Manual, unsupportedBasePath(name, base))
		}
		data := "{\n" + unit + "\"basePath\": \"" + basePath + "\",\n"
		if trailingSlash {
			data += unit + "\"trailingSlash\": true,\n"
		}
		data += unit + "\"adapters\": []\n}\n"
		if err := change(configFile, func() error { return writeNew(filepath.Join(root, configFile), data) }); err != nil {
			return r, err
		}
		cfg.BasePath = basePath
		cfg.TrailingSlash = trailingSlash
	case err != nil:
		return r, err
	default:
		// An existing config does not change its base path, but it must match next.config.
		switch {
		case baseKnown && !basePathPattern.MatchString(base):
			r.Manual = append(r.Manual, unsupportedBasePath(name, base))
		case baseKnown && base == "" && cfg.BasePath != "":
			r.Manual = append(r.Manual, fmt.Sprintf(`Remove "basePath" from %s, because %s sets no basePath.`, configFile, name))
		case baseKnown && base != cfg.BasePath:
			r.Manual = append(r.Manual, fmt.Sprintf(`Set "basePath": %q in %s, because %s sets basePath: %q.`, base, configFile, name, base))
		}
		if !trailingSlash || cfg.TrailingSlash {
			break
		}
		fix := fmt.Sprintf(`Set "trailingSlash": true in %s, because next.config sets trailingSlash: true.`, configFile)
		if updated, ok := setup.MorphTrailingSlash(morphJSON); !ok {
			r.Manual = append(r.Manual, fix)
		} else if err := writeChange(root, configFile, morphJSON, updated, fix, &r, change); err != nil {
			return r, err
		} else if slices.Contains(r.Changes, configFile) {
			cfg.TrailingSlash = true
		}
	}
	// Setup can stop after changing the route URLs but before refreshing the client.
	generatedClient := false
	if cfg.BasePath != previous.BasePath || cfg.TrailingSlash != previous.TrailingSlash {
		defer func() {
			if generatedClient {
				return
			}
			client := layout.Detect(root).Client
			if _, err := os.Stat(filepath.Join(root, client, "operations.ts")); err == nil {
				r.Warnings = append(r.Warnings, fmt.Sprintf("The URL settings in %s changed. The generated client in %s may be stale. Run %s to update it.", configFile, client, morphCommand(root, "generate")))
			}
		}()
	}
	var files []string
	if declared || !opts.dryRun {
		files, err = editor.Init(root, opts.workspace, !opts.dryRun)
	} else if err = editor.Check(root, opts.workspace); err == nil {
		// Without the tool in go.mod, the editor setup cannot run yet. A new app gets both files.
		for _, name := range []string{"morph-packages", "settings.json"} {
			files = append(files, filepath.Join(opts.workspace, ".vscode", name))
		}
	}
	// The other steps do not depend on the editor, so they go on.
	if other, ok := errors.AsType[*editor.OtherAppError](err); ok {
		r.Warnings = append(r.Warnings, otherAppEditor(root, other))
	} else if err != nil {
		return r, err
	}
	for _, file := range files {
		r.Changes = append(r.Changes, relative(root, file))
	}

	// Linters and formatters skip the generated folder.
	if err := ignores(root, pkg, &r, change); err != nil {
		return r, err
	}
	if !opts.noAgentFiles && !cfg.NoAgentFiles {
		if err := agentFiles(root, opts.workspace, &r, change); err != nil {
			return r, err
		}
	}

	// Generate even if setup itself changed nothing, for example after a tool upgrade, and also
	// with steps by hand: the bindings follow go.mod and morph.config.json as they are now, as
	// morph generate would write them, so morph check passes. A step that changes
	// morph.config.json ends with morph init again, which generates again.
	dir, err := lockApp(root)
	if err != nil {
		return r, err
	}
	defer dir.Close()
	args := []string{"init"}
	if opts.dryRun {
		args = append(args, "--dry-run")
	}
	var generated report
	scanned := scan.PreviewModule(root, previewMod)
	err = generated.runRoutes(root, cfg, args, nil, scanned)
	r.Warnings = append(r.Warnings, generated.Warnings...)
	r.Diagnostics = generated.Diagnostics
	if err == nil {
		generatedClient = len(scanned.Operations) > 0 && len(generated.Diagnostics) == 0
		r.Changes = append(r.Changes, generated.Changes...)
		r.Removed = generated.Removed
	}
	return r, err
}

// runChange runs a command that can change files in the app and records it with record. With
// dryRun, it only records the command. It also records each of files, relative to root, that the
// command changed: even a failed command can leave a changed manifest or lockfile.
func runChange(root string, dryRun bool, run func(dir, name string, args ...string) error, record func(string), files []string, name string, args ...string) error {
	text := strings.Join(append([]string{name}, args...), " ")
	if dryRun {
		record(text)
		return nil
	}
	before := make(map[string][sha256.Size]byte)
	for _, file := range files {
		before[file] = fileDigest(filepath.Join(root, file))
	}
	err := run(root, name, args...)
	if err == nil {
		record(text)
	}
	for _, file := range files {
		if before[file] != fileDigest(filepath.Join(root, file)) {
			record(file)
		}
	}
	return err
}

// installPackages installs each Morph package of names at exactly the version want, with the
// package manager of the app, when the app does not declare it or has another version installed.
// A package in devDependencies stays there. peers are more packages for the same command, at the
// version that the package manager chooses. command runs one command, see runChange.
func installPackages(root string, pkg packageJSON, names []string, want string, peers []string, command func(files []string, name string, args ...string) error) error {
	var packages, devPackages []string
	for _, name := range names {
		// Like check, leave listed packages alone when node_modules cannot tell
		// us their version, for example with Yarn Plug'n'Play.
		if got := installedVersion(root, name); !pkg.has(name) || got != "" && got != want {
			if pkg.DevDependencies[name] != "" {
				devPackages = append(devPackages, name+"@"+want)
			} else {
				packages = append(packages, name+"@"+want)
			}
		}
	}
	packages = append(packages, peers...)
	if len(packages)+len(devPackages) == 0 {
		return nil
	}
	manager, dir := packageManager(root)
	verb := "add"
	if manager == "npm" {
		verb = "install"
	}
	// Save the exact version, not a range such as ^0.1.8: an install without the lockfile or an
	// update must not move the npm package away from the Go tool (MORPH502).
	exact := "--save-exact"
	if manager == "yarn" || manager == "bun" {
		exact = "--exact"
	}
	files := packageFiles(root, dir, manager)
	if len(packages) > 0 {
		if err := command(files, manager, append([]string{verb, exact}, packages...)...); err != nil {
			return err
		}
	}
	if len(devPackages) > 0 {
		return command(files, manager, append([]string{verb, "-D", exact}, devPackages...)...)
	}
	return nil
}

// otherAppEditor is the warning when the editor workspace of the app already has the editor
// driver of another app, as in a monorepo with two Morph apps.
func otherAppEditor(root string, other *editor.OtherAppError) string {
	app := "another app"
	if other.App != "" {
		app = "the app in " + relative(root, other.App)
	}
	return fmt.Sprintf("%s is the Morph editor driver of %s. VS Code runs one such driver for each workspace folder, so morph init did not set up the editor for this app. For Go editor support in this app, run %s --workspace . to set up the editor in this app folder, and open this folder as its own workspace folder in VS Code.", relative(root, other.Launcher), app, initCommand(root))
}

// agentFiles writes the Morph section to AGENTS.md and makes Claude Code read AGENTS.md. It never
// replaces text that the user wrote: it changes only the text between the Morph markers, adds the
// section at the end, or adds one import line to CLAUDE.md. When it cannot do that safely, it adds a
// step to manual and changes nothing.
func agentFiles(root, workspace string, r *setupReport, change func(string, func() error) error) error {
	const copySection = "Copy the Morph section from https://morphtools.dev/docs/ai-agents.md into it yourself, or set \"agentFiles\": false in " + configFile + "."
	agentsPath, err := agents.Target(root, "AGENTS.md")
	switch {
	case errors.Is(err, agents.ErrLink):
		r.Manual = append(r.Manual, "AGENTS.md is not a regular file or is a symbolic link that does not resolve to a file in this folder. Fix the file or link, then run morph init again. "+copySection)
		return nil
	case errors.Is(err, os.ErrNotExist):
		data := agents.Block(layout.Detect(root), agentManager(root)) + "\n"
		if err := change("AGENTS.md", func() error { return writeNew(agentsPath, data) }); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		usable, err := updateAgentFile(root, agentsPath, r, change, func(raw []byte) ([]byte, error) {
			return agents.Apply(raw, agents.Block(layout.Detect(root), agentManager(root)))
		})
		if err != nil || !usable {
			return err
		}
	}

	// A new CLAUDE.md is only for apps where Claude Code is in use.
	claudePath, err := agents.Target(root, "CLAUDE.md")
	switch {
	case errors.Is(err, agents.ErrLink):
		// In a dry run, a link to the planned AGENTS.md still looks broken.
		if agents.LinksTo(root, "CLAUDE.md", "AGENTS.md") {
			return nil
		}
		target, imports, ready := sharedClaude(root, claudePath)
		switch {
		case ready:
		case imports != "":
			r.Manual = append(r.Manual, fmt.Sprintf(`CLAUDE.md links to %s, a file in another folder, so morph init does not change it. Claude Code reads an import in that file from the folder of that file, where @AGENTS.md is not the AGENTS.md of this app. Add @%s to the linked file, or set "agentFiles": false in %s.`, target, imports, configFile))
		default:
			r.Manual = append(r.Manual, `Morph cannot change CLAUDE.md through this link or special file. Fix the file or link, add @AGENTS.md to the linked file, or set "agentFiles": false in `+configFile+".")
		}
		return nil
	case errors.Is(err, os.ErrNotExist):
		if !agents.UsesClaude(root, workspace) {
			return nil
		}
		return change("CLAUDE.md", func() error { return writeNew(claudePath, agents.Import+"\n") })
	case err != nil:
		return err
	}
	if a, err := os.Stat(agentsPath); err == nil {
		if c, err := os.Stat(claudePath); err == nil && os.SameFile(a, c) {
			return nil
		}
	}
	_, err = updateAgentFile(root, claudePath, r, change, agents.ApplyClaude)
	return err
}

// sharedClaude reads the file that the CLAUDE.md link at path leads to, in another folder. That file
// is ready when it has its own Morph section, or when it imports the AGENTS.md of the app. Claude
// Code reads an import from the folder of the file that has it, so the import is imports, the path
// of AGENTS.md relative to that folder, such as ../web/AGENTS.md. An import by the absolute path of
// AGENTS.md counts too. imports is "" when the link does not lead to a regular file.
func sharedClaude(root, path string) (target, imports string, ready bool) {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", false
	}
	app, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", false
	}
	if info, err := os.Stat(target); err != nil || !info.Mode().IsRegular() {
		return "", "", false
	}
	rel, err := filepath.Rel(filepath.Dir(target), filepath.Join(app, "AGENTS.md"))
	if err != nil {
		return "", "", false
	}
	imports = filepath.ToSlash(rel)
	raw, err := os.ReadFile(target)
	if err != nil {
		return target, imports, false
	}
	imported, err := agents.Imports(raw, imports)
	// Claude Code also reads an import by the absolute path of the file, with or without the
	// symbolic links in the path, as pwd shows it.
	for _, dir := range []string{app, root} {
		if err == nil && !imported {
			imported, err = agents.Imports(raw, filepath.ToSlash(filepath.Join(dir, "AGENTS.md")))
		}
	}
	return target, imports, agents.HasBlock(raw) || err == nil && imported
}

// updateAgentFile changes the existing instruction file at path with update. When update fails or
// the file cannot be replaced safely, it adds a step to manual instead. The result says whether
// the file was updated or already contains a usable Morph section.
func updateAgentFile(root, path string, r *setupReport, change func(string, func() error) error, update func([]byte) ([]byte, error)) (bool, error) {
	name := relative(root, path)
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	updated, err := update(raw)
	if err == nil && !bytes.Equal(raw, updated) {
		err = agents.Writable(path)
	}
	switch {
	case errors.Is(err, agents.ErrBroken):
		r.Manual = append(r.Manual, fmt.Sprintf("%s has a %v. Fix or remove the markers %s and %s, then run morph init again.", name, err, agents.Begin, agents.End))
	case errors.Is(err, agents.ErrUnclosed):
		r.Manual = append(r.Manual, fmt.Sprintf("%s has an %v. Close it before adding %s, then run morph init again.", name, err, agents.Import))
	case errors.Is(err, agents.ErrEncoding):
		r.Manual = append(r.Manual, fmt.Sprintf("%s is not UTF-8 text, so morph init did not change it. Save it as UTF-8, then run morph init again.", name))
	case errors.Is(err, agents.ErrHardLink):
		r.Manual = append(r.Manual, fmt.Sprintf("%s has more than one name (a hard link), so morph init did not change it. Replace the hard link with a symbolic link, then run morph init again.", name))
	case errors.Is(err, agents.ErrReadOnly):
		r.Manual = append(r.Manual, fmt.Sprintf("%s is read-only, so morph init did not change it. Make it writable, then run morph init again.", name))
	case err != nil:
		return false, err
	default:
		return true, writeChange(root, name, raw, updated, "", r, change)
	}
	return (errors.Is(err, agents.ErrHardLink) || errors.Is(err, agents.ErrReadOnly)) && agents.HasBlock(raw), nil
}

// minNext is the first Next.js release with experimental Go routes (experimental.goRoutes).
const minNext = "16.5.0"

// checkNext stops init, before any change, in an app whose Next.js has no Go routes. The installed
// next package decides, because it is the version that runs. Without one, the lowest version that
// package.json allows decides. When this check cannot read that range, such as "latest", "*",
// "catalog:" or a git URL, init stops too and asks to install the dependencies first.
func checkNext(root string, pkg packageJSON) error {
	version := installedVersion(root, "next")
	found := "Next.js " + version + " is installed"
	installed := version != ""
	if version == "" {
		version = pkg.Dependencies["next"]
		if version == "" {
			version = pkg.DevDependencies["next"]
		}
		if _, _, ok := lowestVersion(version); !ok {
			manager, _ := packageManager(root)
			return fmt.Errorf("Next.js is not installed, and morph init cannot tell which version package.json allows with next %q. Morph needs Next.js %s or later. morph init made no changes. Run %s install to install the dependencies, then run morph init again", version, minNext, manager)
		}
		found = fmt.Sprintf("package.json allows next %q", version)
	}
	if !olderThanMinNext(version) {
		return nil
	}
	note := ""
	if numbers, prerelease, _ := lowestVersion(version); prerelease {
		if want, _, _ := lowestVersion(minNext); slices.Equal(numbers, want) {
			note = fmt.Sprintf(" Prereleases of %s, such as canary and rc versions, are older than %s.", minNext, minNext)
		}
	}
	fix := "Upgrade Next.js to " + minNext + " or later"
	if !installed && (strings.ContainsAny(version, "^~>xX*") || strings.Count(version, ".") < 2) {
		manager, _ := packageManager(root)
		fix = fmt.Sprintf("Raise the minimum version in package.json to ^%s. If the current range permits a supported version, you can also run %s install so Morph checks the installed version", minNext, manager)
	}
	return fmt.Errorf("%s, but Morph needs Next.js %s or later, the first version with experimental Go routes (experimental.goRoutes).%s morph init made no changes. %s, then run morph init again", found, minNext, note, fix)
}

// installedVersion looks in the app first, then in parent folders for hoisted packages.
func installedVersion(root, name string) string {
	for dir := root; ; dir = filepath.Dir(dir) {
		data, err := os.ReadFile(filepath.Join(dir, "node_modules", name, "package.json"))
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
// cannot read the range, so checkNext first makes sure that it can.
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

// unknownInitSettings returns warnings when Morph cannot read basePath or trailingSlash in
// next.config, so init does not copy them to morph.config.json. s are the settings of next. A
// setting that next sets as a literal is unknown only because of its Fallback, which sets it
// differently or which Morph cannot read: then the scan already warns about the two files, so this
// gives no second warning.
func unknownInitSettings(next setup.NextConfigFile, s setup.NextSettings) []string {
	config := cmp.Or(next.Name, "next.config")
	own := setup.ReadNextSettings(next.Source)
	var unknown []string
	for _, setting := range []struct {
		name         string
		known, plain bool
	}{
		{"basePath", s.BasePathKnown, own.BasePathKnown},
		{"trailingSlash", s.TrailingSlashKnown, own.TrailingSlashKnown},
	} {
		if !setting.known && (next.Fallback == nil || !setting.plain) {
			unknown = append(unknown, setting.name)
		}
	}
	switch len(unknown) {
	case 1:
		return []string{fmt.Sprintf(`Morph cannot read %s in %s, so init does not copy it to %s. If Next.js uses %s, set the same "%s" in %s by hand and run morph generate. %s`, unknown[0], config, configFile, map[string]string{"basePath": "a basePath", "trailingSlash": "trailingSlash: true"}[unknown[0]], unknown[0], configFile, setup.ReadableSettings)}
	case 2:
		return []string{fmt.Sprintf(`Morph cannot read basePath and trailingSlash in %s, so init does not copy them to %s. If Next.js uses a basePath or trailingSlash: true, set the same "basePath" and "trailingSlash" in %s by hand and run morph generate. %s`, config, configFile, configFile, setup.ReadableSettings)}
	}
	return nil
}

// unknownGoRoutes tells how to add goRoutes by hand to a config file that init cannot change.
const unknownGoRoutes = "Add it to the object that Next.js receives yourself: for withPlugin({ ... }), inside that object. After a spread, keep the spread options, as in { ...shared, experimental: { ...shared.experimental, goRoutes: true } }."

// goRoutesProblem says why init cannot change the config file name with the source src, with why
// from setup.NextConfig.
func goRoutesProblem(name string, src []byte, why string) string {
	if !setup.Readable(src) {
		return fmt.Sprintf("Morph cannot read %s: %s.", name, why)
	}
	return fmt.Sprintf("Morph cannot prove which settings Next.js receives from %s: %s.", name, why)
}

func nextConfig(root string, r *setupReport, change func(string, func() error) error) error {
	config := setup.FindNextConfig(root)
	switch {
	case config.Err != nil:
		return config.Err
	case config.Name == "":
		_, err := os.Stat(filepath.Join(root, "tsconfig.json"))
		name, data := setup.NewNextConfig(err == nil)
		r.Warnings = append(r.Warnings, ignoredConfigs(root, name, true)...)
		return change(name, func() error { return writeNew(filepath.Join(root, name), string(data)) })
	}
	r.Warnings = append(r.Warnings, ignoredConfigs(root, config.Name, false)...)
	if config.Fallback != nil {
		fallbackGoRoutes(*config.Fallback, config.Name, r)
	}
	fix := fmt.Sprintf("Add experimental: { goRoutes: true } to the configuration in %s.", config.Name)
	updated, goRoutes, why := setup.NextConfig(config.Source)
	problem := goRoutesProblem(config.Name, config.Source, why)
	switch {
	// The file can enable goRoutes in code that Morph cannot follow, so a step by hand could ask
	// to change a correct config.
	case goRoutes == setup.GoRoutesUnknown && config.NamesProperty("goRoutes"):
		r.Warnings = append(r.Warnings, problem+" So morph init cannot tell whether the file sets experimental: { goRoutes: true }, and does not change it. If it does not, add it by hand.")
		r.unproven = true
		return nil
	case goRoutes == setup.GoRoutesUnknown && setup.Readable(config.Source):
		r.Manual = append(r.Manual, fix+" "+problem+" "+unknownGoRoutes)
		return nil
	case goRoutes == setup.GoRoutesUnknown:
		r.Manual = append(r.Manual, fix+" "+problem)
		return nil
	// Other apps can share a config file in a parent folder, so init does not change it.
	case goRoutes == setup.GoRoutesOff || strings.HasPrefix(config.Name, "../") && !bytes.Equal(updated, config.Source):
		r.Manual = append(r.Manual, fix)
		return nil
	}
	return writeChange(root, config.Name, config.Source, updated, fix, r, change)
}

// fallbackGoRoutes asks for goRoutes in fallback, the parent config that Next.js reads in place of
// name, a next.config.mts, when Node.js runs without TypeScript support. init does not change it,
// because other apps can share it. It asks for nothing when the exported object of fallback sets
// goRoutes: true, and warns in place of a step when fallback names goRoutes in code that Morph
// cannot follow, see NamesProperty.
func fallbackGoRoutes(fallback setup.NextConfigFile, name string, r *setupReport) {
	updated, goRoutes, _ := setup.NextConfig(fallback.Source)
	if fallback.Err == nil && goRoutes == setup.GoRoutesOn && bytes.Equal(updated, fallback.Source) {
		return
	}
	when := fmt.Sprintf("Next.js reads it in place of %s when Node.js runs without TypeScript support, for example on Node.js 20 or with --no-strip-types.", name)
	if fallback.Err == nil && goRoutes == setup.GoRoutesUnknown && fallback.NamesProperty("goRoutes") {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Morph cannot tell whether %s sets experimental: { goRoutes: true }, and does not change it. %s If it does not set it, add it by hand.", fallback.Name, when))
		r.unproven = true
		return
	}
	r.Manual = append(r.Manual, fmt.Sprintf("Add experimental: { goRoutes: true } to the configuration in %s. %s", fallback.Name, when))
}

// ignoredConfigs warns about next.config.cjs and next.config.cts in the app folder and in the
// folder of name, the config file that Next.js reads, relative to root. Next.js reads neither, so
// their settings have no effect. created is true when init creates name.
func ignoredConfigs(root, name string, created bool) []string {
	reads := "Next.js reads " + name
	if created {
		reads = "morph init creates " + name + " for Next.js to read"
	}
	var warnings []string
	for _, dir := range slices.Compact([]string{".", path.Dir(name)}) {
		for _, ignored := range []string{"next.config.cjs", "next.config.cts"} {
			ignored = path.Join(dir, ignored)
			if info, err := os.Stat(filepath.Join(root, ignored)); err == nil && info.Mode().IsRegular() {
				warnings = append(warnings, fmt.Sprintf("Next.js does not read %s, so its settings have no effect. %s. Move your settings from %s to %s, then remove %s.", ignored, reads, ignored, name, ignored))
			}
		}
	}
	return warnings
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
		return writeChange(root, ".prettierignore", raw, setup.IgnoreFile(raw, dir), "Add /"+dir+" to .prettierignore.", r, change)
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
	Version                       json.RawMessage // Raw, so that a value that is not a string fails no command.
	Scripts                       map[string]string
	Dependencies, DevDependencies map[string]string
}

// morph dev forwards its flags to next dev. Stop at shell command separators so that
// flags on a different command do not trigger this warning.
var webpackFlag = regexp.MustCompile(`(?:^|[\s;&|])(?:next\s+(?:dev|build)|morph\s+dev)\s+(?:[^;&|\n]*\s)?--webpack(?:$|[\s;&|])`)

func (p packageJSON) webpackWarnings() []string {
	var warnings []string
	for _, name := range []string{"dev", "build"} {
		if webpackFlag.MatchString(p.Scripts[name]) {
			warnings = append(warnings, fmt.Sprintf(`Go routes require Turbopack. Remove --webpack from the %q script in package.json.`, name))
		}
	}
	return warnings
}

func (p packageJSON) has(name string) bool {
	return p.Dependencies[name] != "" || p.DevDependencies[name] != ""
}

// Morph always needs core. Only manage adapters that the app itself declares.
func (p packageJSON) morphPackages() []string {
	names := []string{corePkg}
	for _, adapter := range supportedAdapters {
		name := adapterPackage(adapter)
		if p.has(name) {
			names = append(names, name)
		}
	}
	return names
}

func readPackage(root string) (packageJSON, error) {
	var pkg packageJSON
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if os.IsNotExist(err) {
		msg := fmt.Sprintf("package.json not found in %s. Run morph init from the root of the Next.js app, the folder with package.json", root)
		// In a subfolder of the app, such as app or src, the nearest package.json above names the app.
		for dir := filepath.Dir(root); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			data, err := os.ReadFile(filepath.Join(dir, "package.json"))
			if err != nil {
				continue
			}
			var parent packageJSON
			if json.Unmarshal(stripBOM(data), &parent) == nil && parent.has("next") {
				msg += fmt.Sprintf(". The Next.js app is in %s: run morph init there", dir)
			}
			break
		}
		return pkg, errors.New(msg)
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
	Replace []struct {
		Old struct{ Path, Version string }
		New struct{ Path, Version string }
	}
	Tool []struct{ Path string }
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

// newerRelease compares published npm versions before suggesting a Go tool upgrade.
func newerRelease(got, want string) bool {
	if !isRelease("v"+got) || !isRelease("v"+want) {
		return false
	}
	a, preA, _ := lowestVersion(got)
	b, preB, _ := lowestVersion(want)
	if c := slices.Compare(a, b); c != 0 {
		return c > 0
	}
	if !preA || !preB {
		return preB
	}
	// In prereleases, numeric identifiers sort before text and compare as numbers.
	_, left, _ := strings.Cut(got, "-")
	_, right, _ := strings.Cut(want, "-")
	return slices.CompareFunc(strings.Split(left, "."), strings.Split(right, "."), func(x, y string) int {
		numericX := strings.Trim(x, "0123456789") == ""
		numericY := strings.Trim(y, "0123456789") == ""
		switch {
		case numericX && numericY && len(x) != len(y):
			return cmp.Compare(len(x), len(y))
		case numericX && !numericY:
			return -1
		case numericY && !numericX:
			return 1
		}
		return strings.Compare(x, y)
	}) > 0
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

var lockfiles = []struct{ file, manager string }{
	{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"},
}

// lockfileManager chooses the package manager from the nearest lockfile. The directory is where the
// package manager keeps its lockfile. ok is false when no folder has a lockfile.
func lockfileManager(root string) (manager, dir string, ok bool) {
	for dir := root; ; dir = filepath.Dir(dir) {
		for _, lock := range lockfiles {
			if _, err := os.Stat(filepath.Join(dir, lock.file)); err == nil {
				return lock.manager, dir, true
			}
		}
		if filepath.Dir(dir) == dir {
			return "", "", false
		}
	}
}

// packageManager chooses the package manager from the nearest lockfile, then from the command that
// started morph, then npm. The directory is where the package manager keeps its lockfile.
func packageManager(root string) (manager, dir string) {
	if manager, dir, ok := lockfileManager(root); ok {
		return manager, dir
	}
	agent := os.Getenv("npm_config_user_agent")
	for _, manager := range []string{"pnpm", "yarn", "bun"} {
		if strings.HasPrefix(agent, manager+"/") {
			return manager, root
		}
	}
	return "npm", root
}

// agentManager is the package manager that the commands in the Morph section of AGENTS.md use. It
// comes from the lockfile only, not from the command that started morph, so init and dev write the
// same section for the same app. Without a lockfile the section uses npx.
func agentManager(root string) string {
	manager, _, _ := lockfileManager(root)
	return manager
}

// initCommand uses the local Morph binary with the app's package manager.
func initCommand(root string) string {
	return morphCommand(root, "init")
}

// morphCommand runs a Morph subcommand with the app's package manager.
func morphCommand(root, sub string) string {
	manager, _ := packageManager(root)
	switch manager {
	case "pnpm":
		return "pnpm exec morph " + sub
	case "yarn":
		return "yarn morph " + sub
	case "bun":
		return "bun run morph " + sub
	default:
		return "npx --no morph " + sub
	}
}

func packageFiles(root, dir, manager string) []string {
	files := []string{"package.json"}
	for _, lock := range lockfiles {
		if lock.manager == manager {
			files = append(files, lock.file)
		}
	}
	if manager == "pnpm" {
		files = append(files, "pnpm-workspace.yaml")
	}
	if dir != root {
		for _, file := range files {
			files = append(files, relative(root, filepath.Join(dir, file)))
		}
	}
	return files
}

// Compare contents so that rewriting an unchanged lockfile does not count as a change.
// A missing file and a newly created empty file have different digests.
func fileDigest(path string) [sha256.Size]byte {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		if data, err := os.ReadFile(path); err == nil {
			return sha256.Sum256(data)
		}
	}
	return [sha256.Size]byte{}
}

// goVersion is the Go release that Morph needs, as the go line of its go.mod gives it.
const goVersion = "1.27"

// runCommand runs a setup command. Its output goes to standard error only when the command fails,
// so --json output stays clean and a tool that reads both streams still gets one JSON object. On
// success the output adds nothing to the summary: the package manager prints mostly warnings about
// the other dependencies of the app, such as peer ranges, and Go prints progress lines.
func runCommand(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		// go mod init suggests go mod tidy, which rejects route folders such as [id].
		const hint = "go: to add module requirements and sums:\n\tgo mod tidy\n"
		os.Stderr.Write(bytes.ReplaceAll(out.Bytes(), []byte(hint), nil))
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func printSetup(r setupReport, failed bool) {
	unchanged := len(r.Changes) == 0 && len(r.Removed) == 0
	switch {
	case failed && unchanged:
		fmt.Printf("morph init could not generate bindings in %s.\n", r.App)
	case failed && r.DryRun:
		fmt.Printf("Dry run. morph init stopped. Before the error, it would make these changes in %s:\n", r.App)
	case failed:
		fmt.Printf("morph init stopped after these changes in %s:\n", r.App)
	case unchanged && len(r.Manual) > 0:
		fmt.Printf("morph init cannot finish the setup of Morph in %s by itself.\n", r.App)
	case unchanged && r.unproven:
		// Not "already set up": next build fails when Next.js does not receive the setting.
		fmt.Printf("morph init changed nothing in %s, but it cannot tell whether Next.js receives experimental: { goRoutes: true }. See the warning below.\n", r.App)
	case unchanged:
		fmt.Printf("Morph is already set up in %s.\n", r.App)
	case r.DryRun:
		fmt.Printf("Dry run. morph init would make these changes in %s:\n", r.App)
	case r.updating:
		fmt.Printf("Updated Morph in %s:\n", r.App)
	default:
		fmt.Printf("Set up Morph in %s:\n", r.App)
	}
	vscode := false
	for _, c := range r.Changes {
		fmt.Printf("  %s\n", c)
		vscode = vscode || strings.Contains(c, ".vscode")
	}
	for _, path := range r.Removed {
		if r.DryRun {
			fmt.Println("  Would remove", path)
		} else {
			fmt.Println("  Removed", path)
		}
	}
	if len(r.Manual) > 0 {
		fmt.Println("Do these steps by hand, then run morph init again:")
		for _, m := range r.Manual {
			fmt.Printf("  - %s\n", m)
		}
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}
	if vscode && !r.DryRun && !failed {
		fmt.Println("In VS Code, run \"Go: Restart Language Server\".")
	}
}
