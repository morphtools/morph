package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// upgradeOptions are the checked arguments of morph upgrade.
type upgradeOptions struct {
	// version is the npm version to install, such as 0.1.3, or "" for the latest release.
	version string
	dryRun  bool
	// run runs a command in the app. Tests replace it.
	run func(dir string, name string, args ...string) error
	// selected returns the Morph release that Go uses in the app and the go.work file that chose
	// it, or "" for both outside a Go workspace. nil skips the check. Tests replace it.
	selected func(root string) (version, work string, err error)
}

// upgradeReport is the JSON report of morph upgrade.
type upgradeReport struct {
	Version int    `json:"version"`
	App     string `json:"app"`
	DryRun  bool   `json:"dryRun"`
	// From is the Morph release that go.mod required before the upgrade, such as v0.1.2.
	From string `json:"from"`
	// To is the Morph release that go.mod requires after the upgrade, or "" when the command
	// failed or a dry run cannot know it.
	To       string   `json:"to"`
	Changes  []string `json:"changes"`
	Warnings []string `json:"warnings"`
	// Init is the report of the morph init that ran with the new release.
	Init  *setupReport `json:"init,omitempty"`
	Error string       `json:"error,omitempty"`
}

// parseUpgradeArgs checks the arguments after morph upgrade: an optional version and the options,
// in any order.
func parseUpgradeArgs(args []string) (upgradeOptions, error) {
	var opts upgradeOptions
	var positional []string
	for _, arg := range args {
		switch {
		case arg == "--json" || arg == "-json":
		case arg == "--dry-run" || arg == "-dry-run":
			opts.dryRun = true
		case strings.HasPrefix(arg, "-"):
			return opts, fmt.Errorf("unknown option %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) > 1 {
		return opts, fmt.Errorf("unexpected arguments: %v", positional[1:])
	}
	if len(positional) == 1 {
		opts.version = strings.TrimPrefix(positional[0], "v")
		if !isRelease("v" + opts.version) {
			return opts, fmt.Errorf("%q is not a Morph release, use a version such as 0.1.3", positional[0])
		}
	}
	return opts, nil
}

// runUpgrade installs the Morph npm packages of the app at the latest release, or at
// opts.version, and then requires the version that the package manager installed in go.mod. The
// package manager chooses first, because it is the step that refuses a version most often, for
// example with pnpm and minimumReleaseAge. Go then follows it, so the two never disagree. The
// caller runs morph init with the new release after it.
func runUpgrade(root string, opts upgradeOptions) (r upgradeReport, err error) {
	r = upgradeReport{Version: 1, App: root, DryRun: opts.dryRun, Changes: []string{}, Warnings: []string{}}
	pkg, err := readPackage(root)
	if err != nil {
		return r, err
	}
	mod, err := readModule(root)
	if err != nil {
		return r, err
	}
	if mod == nil || !mod.declares(toolPath) || !pkg.has(corePkg) {
		return r, fmt.Errorf("morph upgrade needs an app with Morph: go.mod declares the Morph tool and package.json lists %s. Run morph init first", corePkg)
	}
	r.From = mod.version()
	if r.From == "" {
		return r, fmt.Errorf("go.mod replaces %s with a local copy or does not require a release, so morph upgrade cannot choose the versions. Update the Go tool and the Morph npm packages yourself, then run %s", modulePath, initCommand(root))
	}
	// installPackages skips a listed package that node_modules does not have, as after an install
	// without devDependencies. Go would then move without it, so stop before any change.
	names := pkg.morphPackages()
	for _, name := range names {
		if installedVersion(root, name) == "" {
			manager, _ := packageManager(root)
			return r, fmt.Errorf("morph upgrade cannot read the installed version of %s in node_modules. Run %s install first, with the devDependencies. With Yarn Plug'n'Play, which has no node_modules, upgrade Morph by hand as the installation guide shows", name, manager)
		}
	}

	record := func(text string) {
		if !slices.Contains(r.Changes, text) {
			r.Changes = append(r.Changes, text)
		}
	}
	command := func(files []string, name string, args ...string) error {
		return runChange(root, opts.dryRun, opts.run, record, files, name, args...)
	}
	if err := installPackages(root, pkg, names, cmp.Or(opts.version, "latest"), nil, command); err != nil {
		return r, fmt.Errorf("%w. go.mod did not change", err)
	}

	if opts.dryRun {
		after := "the version that the package manager installs"
		if opts.version != "" {
			r.To = "v" + opts.version
			after = r.To
			if r.To != r.From {
				record("go get -tool " + toolPath + "@" + r.To)
			}
		}
		r.Warnings = append(r.Warnings, fmt.Sprintf("The listed commands can also change package manifests, lockfiles and Go module files. The dry run cannot list those changes. After them, go.mod requires %s, and morph init of that release runs.", after))
		return r, nil
	}

	to := installedVersion(root, corePkg)
	if !isRelease("v" + to) {
		return r, fmt.Errorf("after the install, node_modules has %s %q, which is not a Morph release. go.mod did not change", corePkg, to)
	}
	from := strings.TrimPrefix(r.From, "v")
	// The latest release is older than go.mod, for example when go.mod requires a prerelease. Only
	// an explicit version can go back, so put back the packages of the release in go.mod.
	if opts.version == "" && newerRelease(from, to) {
		if err := installPackages(root, pkg, names, from, nil, command); err != nil {
			return r, err
		}
		r.To = r.From
		r.Warnings = append(r.Warnings, fmt.Sprintf("The latest release of %s is %s, which is older than Morph %s in go.mod, so morph upgrade kept %s. To change to %s, run %s.", corePkg, to, r.From, r.From, to, morphCommand(root, "upgrade "+to)))
		return r, nil
	}
	// Each listed adapter follows core, also when the package manager chose another version for it.
	if pkg, err = readPackage(root); err != nil {
		return r, err
	}
	if err := installPackages(root, pkg, pkg.morphPackages(), to, nil, command); err != nil {
		return r, fmt.Errorf("%w. go.mod did not change", err)
	}
	target := "v" + to
	if target != r.From {
		if err := command([]string{"go.mod", "go.sum"}, "go", "get", "-tool", toolPath+"@"+target); err != nil {
			return r, fmt.Errorf("%w. The Morph npm packages are at %s, but go.mod still requires Morph %s. Run go get -tool %s@%s, then run %s", err, to, r.From, toolPath, target, initCommand(root))
		}
	}
	r.To = target
	// In a Go workspace, Go uses the highest release that a module of the workspace requires, so
	// go tool morph init could run another release than go.mod requires.
	if opts.selected != nil {
		got, work, err := opts.selected(root)
		if err != nil {
			return r, err
		}
		if work != "" && got != target {
			return r, fmt.Errorf("go.mod and the Morph npm packages are at %s, but the Go workspace %s makes Go use Morph %s, so morph init did not run. Require %s in the other modules of the workspace, or set GOWORK=off for Morph, then run %s", target, work, got, target, initCommand(root))
		}
	}
	return r, nil
}

// selectedMorph returns the Morph release that Go uses in root and the go.work file that chose it,
// or "" for both when Go does not use a workspace there. A replacement in go.work shows as the
// version and its target.
func selectedMorph(root string) (version, work string, err error) {
	output := func(args ...string) ([]byte, error) {
		cmd := exec.Command("go", args...)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			// Go explains the problem and its fix on standard error, such as go work vendor.
			if exit, ok := errors.AsType[*exec.ExitError](err); ok && len(bytes.TrimSpace(exit.Stderr)) > 0 {
				return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, bytes.TrimSpace(exit.Stderr))
			}
			return nil, fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
		}
		return out, nil
	}
	out, err := output("env", "GOWORK")
	if err != nil {
		return "", "", err
	}
	work = strings.TrimSpace(string(out))
	if work == "" || work == "off" {
		return "", "", nil
	}
	if out, err = output("list", "-m", "-json", modulePath); err != nil {
		return "", "", err
	}
	var m struct {
		Version string
		Replace *struct{ Path, Version string }
	}
	if err := json.Unmarshal(out, &m); err != nil {
		return "", "", fmt.Errorf("go list -m %s: %w", modulePath, err)
	}
	if m.Replace != nil {
		return m.Version + " => " + strings.TrimSpace(m.Replace.Path+" "+m.Replace.Version), work, nil
	}
	return m.Version, work, nil
}

// runNewInit runs morph init with the Go tool that go.mod now requires. The running binary is the
// old release, so it cannot write the setup and the bindings of the new one. With jsonOut, it
// returns the report of init. code is the exit code of init.
func runNewInit(root string, jsonOut bool) (report *setupReport, code int, err error) {
	args := []string{"tool", "morph", "init"}
	if jsonOut {
		args = append(args, "--json")
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	var out bytes.Buffer
	if jsonOut {
		cmd.Stdout = &out
	}
	if err := cmd.Run(); err != nil {
		exit, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			return nil, 1, fmt.Errorf("run morph init: %w", err)
		}
		// A signal gives -1.
		code = max(exit.ExitCode(), 1)
	}
	if !jsonOut {
		return nil, code, nil
	}
	var r setupReport
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		os.Stderr.Write(out.Bytes())
		return nil, max(code, 1), fmt.Errorf("morph init printed no JSON report: %w", err)
	}
	return &r, code, nil
}

// printUpgrade prints the text output of morph upgrade, before the output of morph init. failed
// is true when upgrade stopped with an error after some changes.
func printUpgrade(r upgradeReport, failed bool) {
	// A command such as pnpm add @morphtools/core@latest runs on every upgrade. Only a changed file
	// shows that it did something.
	changedFiles := slices.ContainsFunc(r.Changes, func(c string) bool { return !strings.Contains(c, " ") })
	switch {
	case failed && r.DryRun:
		fmt.Printf("Dry run. morph upgrade stopped. Before the error, it would run these commands in %s:\n", r.App)
	case failed:
		fmt.Printf("morph upgrade stopped after these changes in %s:\n", r.App)
	case r.DryRun && r.To == "":
		fmt.Printf("Dry run. morph upgrade would run these commands in %s:\n", r.App)
	case r.DryRun:
		fmt.Printf("Dry run. morph upgrade would change Morph from %s to %s in %s:\n", r.From, r.To, r.App)
	case r.To == r.From && !changedFiles:
		fmt.Printf("Morph is already at %s in %s.\n", r.From, r.App)
		r.Changes = nil
	case r.To == r.From:
		fmt.Printf("Morph stays at %s in %s:\n", r.From, r.App)
	default:
		fmt.Printf("Upgraded Morph from %s to %s in %s:\n", r.From, r.To, r.App)
	}
	for _, c := range r.Changes {
		fmt.Printf("  %s\n", c)
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}
}
