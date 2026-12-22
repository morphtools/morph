package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morphtools/morph/internal/contract"
	"github.com/morphtools/morph/internal/output"
	"github.com/morphtools/morph/internal/scan"
	"github.com/morphtools/morph/internal/setup"
)

// adapterPeers is the library that each adapter wraps. The generated adapter files import it.
var adapterPeers = map[string]string{"tanstack": "@tanstack/react-query", "swr": "swr"}

// adapterPackage is the npm package of an adapter.
func adapterPackage(name string) string {
	return "@morphtools/" + name
}

// adapterStatus is one entry of adapters in the JSON report of morph adapter list.
type adapterStatus struct {
	Name string `json:"name"`
	// Enabled is true when "adapters" in morph.config.json lists the adapter.
	Enabled bool   `json:"enabled"`
	Package string `json:"package"`
	// Declared is true when the package.json of the app lists Package.
	Declared bool `json:"declared"`
	// Version is the installed version of Package, or "" when node_modules does not have it.
	Version     string `json:"version"`
	Peer        string `json:"peer"`
	PeerVersion string `json:"peerVersion"`
}

// adapterArgs are the checked arguments of morph adapter.
type adapterArgs struct {
	sub    string // list, add or remove
	names  []string
	dryRun bool
}

// parseAdapterArgs checks the arguments after morph adapter. Options can come before or after the
// names. Without a subcommand, the command is list.
func parseAdapterArgs(args []string) (adapterArgs, error) {
	a := adapterArgs{sub: "list"}
	var positional []string
	for _, arg := range args {
		switch {
		case arg == "--json" || arg == "-json":
		case arg == "--dry-run" || arg == "-dry-run":
			a.dryRun = true
		case strings.HasPrefix(arg, "-"):
			return a, fmt.Errorf("unknown option %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) > 0 {
		a.sub, positional = positional[0], positional[1:]
	}
	switch a.sub {
	case "list":
		if len(positional) > 0 {
			return a, fmt.Errorf("unexpected arguments: %v", positional)
		}
		if a.dryRun {
			return a, errors.New("--dry-run works only with add and remove")
		}
		return a, nil
	case "add", "remove":
	default:
		return a, fmt.Errorf("unknown subcommand %q, use list, add or remove", a.sub)
	}
	if len(positional) == 0 {
		return a, fmt.Errorf("%s needs an adapter name: tanstack or swr", a.sub)
	}
	for _, name := range positional {
		if !slices.Contains(supportedAdapters, name) {
			return a, fmt.Errorf("unknown adapter %q, choose tanstack or swr", name)
		}
		if !slices.Contains(a.names, name) {
			a.names = append(a.names, name)
		}
	}
	return a, nil
}

// adapterState is what morph adapter reads before it changes anything.
type adapterState struct {
	pkg     packageJSON
	cfg     appConfig
	raw     []byte // morph.config.json, or nil when the app has none.
	version string // The npm version of the Morph release in go.mod, or "" for a local copy.
}

// readAdapterState reads package.json, morph.config.json and, for add and remove, go.mod.
func readAdapterState(root string, needTool bool) (adapterState, error) {
	var s adapterState
	pkg, err := readPackage(root)
	if err != nil {
		return s, err
	}
	s.pkg = pkg
	if s.cfg, err = readConfig(root); err != nil {
		return s, err
	}
	s.raw, err = os.ReadFile(filepath.Join(root, configFile))
	if err != nil && !os.IsNotExist(err) {
		return s, err
	}
	if !needTool {
		return s, nil
	}
	mod, err := readModule(root)
	if err != nil {
		return s, err
	}
	if mod == nil || !mod.declares(toolPath) {
		return s, fmt.Errorf("go.mod in %s does not declare the Morph tool. Run morph init first", root)
	}
	s.version = strings.TrimPrefix(mod.version(), "v")
	return s, nil
}

// runAdapter runs morph adapter. Its report has the fields of the other commands, and adapters for
// list. notes are the lines that the text output prints after the changes. run runs a package
// manager command, tests replace it.
func runAdapter(root string, a adapterArgs, run func(dir, name string, args ...string) error) (r report, notes []string, err error) {
	r = report{Version: 1, Operations: []contract.Operation{}}
	if a.sub == "list" {
		s, err := readAdapterState(root, false)
		if err != nil {
			return r, nil, err
		}
		for _, name := range supportedAdapters {
			status := adapterStatus{
				Name:        name,
				Enabled:     slices.Contains(s.cfg.Adapters, name),
				Package:     adapterPackage(name),
				Declared:    s.pkg.has(adapterPackage(name)),
				Version:     installedVersion(root, adapterPackage(name)),
				Peer:        adapterPeers[name],
				PeerVersion: installedVersion(root, adapterPeers[name]),
			}
			if status.Enabled && !status.Declared {
				r.Warnings = append(r.Warnings, fmt.Sprintf("%s lists %s, but package.json does not declare %s. Run %s %s.", configFile, name, status.Package, morphCommand(root, "adapter add"), name))
			}
			r.Adapters = append(r.Adapters, status)
		}
		return r, nil, nil
	}

	s, err := readAdapterState(root, true)
	if err != nil {
		return r, nil, err
	}
	record := func(text string) {
		if !slices.Contains(r.Changes, text) {
			r.Changes = append(r.Changes, text)
		}
	}
	command := func(files []string, name string, args ...string) error {
		return runChange(root, a.dryRun, run, record, files, name, args...)
	}
	if a.sub == "add" {
		var install, peers []string
		for _, name := range a.names {
			dep := adapterPackage(name)
			got := installedVersion(root, dep)
			// Like init, reinstall a package whose installed version differs from the Go tool.
			if !s.pkg.has(dep) || s.version != "" && got != "" && got != s.version {
				install = append(install, dep)
			}
			// The peer library comes from the app or a parent folder, such as the root of a
			// monorepo. A second copy in the app would give React two caches.
			if peer := adapterPeers[name]; !s.pkg.has(peer) && installedVersion(root, peer) == "" {
				peers = append(peers, peer)
			}
			if !slices.Contains(install, dep) && slices.Contains(s.cfg.Adapters, name) {
				notes = append(notes, fmt.Sprintf("Adapter %s is already enabled.", name))
			} else {
				notes = append(notes, fmt.Sprintf("Enabled adapter %s.", name))
			}
		}
		if s.version == "" && len(install) > 0 {
			return r, nil, fmt.Errorf("go.mod replaces %s with a local copy or does not require a release, so morph adapter cannot choose the version of %s. Install it at the version of your Morph copy, then run morph adapter add again", modulePath, strings.Join(install, " and "))
		}
		// The package manager runs first, because it fails most often. When it fails,
		// morph.config.json does not list an adapter without its package, so check still passes.
		if err := installPackages(root, s.pkg, install, s.version, peers, command); err != nil {
			return r, nil, fmt.Errorf("%w. %s did not change", err, configFile)
		}
		// Generation runs also when nothing else changed, so a retry after a failed generation
		// finishes the work. With current files, it changes nothing.
		if err := applyAdapters(root, a, nil, record, &r); err != nil || len(r.Diagnostics) > 0 {
			return r, nil, err
		}
	} else {
		var uninstall []string
		for _, name := range a.names {
			if s.pkg.has(adapterPackage(name)) {
				uninstall = append(uninstall, adapterPackage(name))
			}
			if !slices.Contains(s.cfg.Adapters, name) && !s.pkg.has(adapterPackage(name)) {
				notes = append(notes, fmt.Sprintf("Adapter %s is not enabled.", name))
			} else {
				notes = append(notes, fmt.Sprintf("Disabled adapter %s.", name))
			}
		}
		if len(uninstall) == 0 && !slices.ContainsFunc(a.names, func(name string) bool { return slices.Contains(s.cfg.Adapters, name) }) {
			return r, notes, nil
		}
		// The config changes first, and generation removes the adapter files. Only then is the
		// package not needed: a failure before that leaves a setup that check accepts.
		if err := applyAdapters(root, a, uninstall, record, &r); err != nil || len(r.Diagnostics) > 0 {
			return r, nil, err
		}
		if len(uninstall) > 0 {
			manager, dir := packageManager(root)
			verb := "remove"
			if manager == "npm" {
				verb = "uninstall"
			}
			if err := command(packageFiles(root, dir, manager), manager, append([]string{verb}, uninstall...)...); err != nil {
				return r, nil, err
			}
		}
		for _, name := range a.names {
			if peer := adapterPeers[name]; s.pkg.has(peer) {
				r.Warnings = append(r.Warnings, fmt.Sprintf("morph adapter remove does not uninstall %s, because the app can use it directly. If nothing else uses it, uninstall it yourself.", peer))
			}
		}
	}
	if a.dryRun {
		if slices.ContainsFunc(r.Changes, func(c string) bool { return strings.Contains(c, " ") }) {
			r.Warnings = append(r.Warnings, "The listed commands can also change package manifests and lockfiles. The dry run cannot list those changes.")
		}
		notes = []string{"Dry run. No files written."}
	}
	return r, notes, nil
}

// adapterConfig returns morph.config.json with adapters. raw is nil when the app has no
// morph.config.json.
func adapterConfig(raw []byte, adapters []string) ([]byte, error) {
	if raw == nil {
		raw = []byte("{\n  \"adapters\": []\n}\n")
	}
	updated, ok := setup.MorphAdapters(raw, adapters)
	if !ok {
		return nil, fmt.Errorf("%s: expected a JSON object", configFile)
	}
	return updated, nil
}

// applyAdapters adds the adapters of a to "adapters" in morph.config.json, or removes them, and
// updates the generated files as morph generate does. It holds the app lock and reads the config
// again, so a command that changed the config meanwhile, such as a second morph adapter, keeps its
// change. It writes the config only when the list changes, so the layout of the file stays. skip
// are the packages that remove uninstalls next: their version does not stop generation. With
// dryRun, it only plans the changes, because the packages of new adapters are not installed yet.
func applyAdapters(root string, a adapterArgs, skip []string, record func(string), r *report) error {
	dir, err := lockApp(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	cfg, err := readConfig(root)
	if err != nil {
		return err
	}
	path := filepath.Join(root, configFile)
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	adapters := slices.Clone(cfg.Adapters)
	for _, name := range a.names {
		if a.sub == "remove" {
			adapters = slices.DeleteFunc(adapters, func(n string) bool { return n == name })
		} else if !slices.Contains(adapters, name) {
			adapters = append(adapters, name)
		}
	}
	if !slices.Equal(adapters, cfg.Adapters) {
		updated, err := adapterConfig(raw, adapters)
		if err != nil {
			return err
		}
		// Like init, do not replace a symbolic link or another special file, because the change
		// would reach a shared target.
		mode := os.FileMode(0644)
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("%s is a symbolic link or another special file, so morph adapter does not change it. Set \"adapters\" in the file yourself and run morph generate", configFile)
			}
			mode = info.Mode().Perm()
		}
		if !a.dryRun {
			if err := output.Replace(path, updated, mode); err != nil {
				return err
			}
		}
		record(configFile)
		cfg.Adapters = adapters
	}
	// Generation is one step of the command, as in init, so an error asks for the same command again.
	args := []string{"init"}
	if a.dryRun {
		args = append(args, "--dry-run")
	} else {
		if err := cfg.checkAdapters(); err != nil {
			return err
		}
		mod, err := readModule(root)
		if err != nil {
			return err
		}
		if mod != nil && mod.declares(toolPath) {
			pkg := cfg.pkg
			pkg.Dependencies = maps.Clone(pkg.Dependencies)
			pkg.DevDependencies = maps.Clone(pkg.DevDependencies)
			for _, name := range skip {
				delete(pkg.Dependencies, name)
				delete(pkg.DevDependencies, name)
			}
			if ds := pkg.versionDiagnostics(root, mod.version()); len(ds) > 0 {
				r.Diagnostics = append(r.Diagnostics, ds...)
				return nil
			}
		}
	}
	// Like generate, warn when the URL settings of next.config and morph.config.json differ,
	// because the generated adapter calls then fail.
	var gen report
	for _, s := range urlSettings(root, cfg) {
		gen.Warnings = append(gen.Warnings, s.warning())
	}
	err = gen.runRoutes(root, cfg, args, nil, scan.Analyze(root, "", nil))
	r.Changes = append(r.Changes, gen.Changes...)
	r.Removed = append(r.Removed, gen.Removed...)
	r.Warnings = append(r.Warnings, gen.Warnings...)
	r.Diagnostics = append(r.Diagnostics, gen.Diagnostics...)
	return err
}

// printAdapters prints the text output of morph adapter list.
func printAdapters(statuses []adapterStatus) {
	for _, s := range statuses {
		state := "disabled"
		if s.Enabled {
			state = "enabled"
		}
		fmt.Printf("%-9s %-9s %s  %s\n", s.Name, state, packageState(s.Package, s.Version), packageState(s.Peer, s.PeerVersion))
	}
}

func packageState(name, version string) string {
	if version == "" {
		return name + " not installed"
	}
	return name + " " + version
}
