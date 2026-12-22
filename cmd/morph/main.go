// Command morph manages Go routes from a Next application root.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/morphtools/morph/internal/contract"
	"github.com/morphtools/morph/internal/editor"
	"github.com/morphtools/morph/internal/generate"
	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/output"
	"github.com/morphtools/morph/internal/scaffold"
	"github.com/morphtools/morph/internal/scan"
	"github.com/morphtools/morph/internal/setup"
)

// command is one CLI command for the usage text.
type command struct{ name, args, help string }

var commands = []command{
	{"init", "[--workspace DIR] [--module PATH] [--no-agent-files] [--dry-run] [--json]", "Set up Morph in a Next.js app: go.mod, packages, next.config, scripts, morph.config.json, editor, AGENTS.md, bindings for existing routes"},
	{"upgrade", "[VERSION] [--dry-run] [--json]", "Install the latest Morph npm packages, or VERSION, update the Go tool to the same version and run morph init with it"},
	{"packages", "[--workspace DIR] [--cwd DIR] [patterns...]", "Serve a go/packages driver request on stdin"},
	{"add", "METHOD PATH [--name NAME] [--context] [--query 'key?:type'] [--body key:type] [--dry-run] [--json]", "Create a Go operation and update the bindings"},
	{"adapter", "[list | add NAME... | remove NAME...] [--dry-run] [--json]", "List, enable or disable the TanStack Query and SWR adapters: packages, morph.config.json and generated files"},
	{"generate", "[--json]", "Update owned bindings and HTTP handlers"},
	{"routes", "[--json]", "List operations from source"},
	{"openapi", "[--json]", "Write the OpenAPI document of the Go routes: to \"openapi\" in morph.config.json, or to openapi.json"},
	{"check", "[--json]", "Fail if generated files are stale"},
	{"watch", "", "Regenerate when sources or configuration change"},
	{"dev", "[--] [next dev options]", "Watch and run next dev with the options"},
	{"version", "", "Print the Morph version"},
}

func usage() string {
	var b strings.Builder
	b.WriteString("Usage: morph <command> [options]\n")
	for _, c := range commands {
		line := strings.TrimSpace(c.name + " " + c.args)
		if len(line) <= 14 {
			fmt.Fprintf(&b, "  %-16s%s\n", line, c.help)
		} else {
			fmt.Fprintf(&b, "  %s\n%18s%s\n", line, "", c.help)
		}
	}
	b.WriteString("\nUse --json with init, upgrade, add, adapter, generate, routes, openapi or check. Run morph <command> --help for one command.\nRun from the Next app root.")
	return b.String()
}

// details explains the arguments of a command in its own help, after the usage line. cli.md has
// the same explanations.
var details = map[string]string{
	"add": `

METHOD is GET, POST, PUT, PATCH or DELETE. PATH starts after /api, so '/posts/[id]' means
/api/posts/[id]. Put PATH in quotes, because the shell gives [ and ? a special meaning.

  --name NAME          The function name. Without it, Morph uses a default name such as list or byId.
  --query 'KEY:TYPE'   Add a query field. Use 'KEY?:TYPE' for an optional field. Repeat for more fields.
  --body KEY:TYPE      Add a JSON body field. Not for GET. Repeat for more fields.
  --context            Use *morph.Context in place of *http.Request, to set the status, headers or cookies.
  --dry-run            Show what would happen and write nothing.
  --json               Print JSON.

TYPE is string, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32
or float64. Body fields can also be time.Time.

Example: morph add POST /posts --name createPost --body title:string --body draft:bool`,
	"upgrade": `

VERSION is a Morph release such as 0.1.3. Without it, morph upgrade installs the latest release.

  1. Install @morphtools/core and each listed adapter at VERSION or at the latest release, with the
     package manager of the app and the exact version.
  2. Update the Go tool in go.mod to the version that the package manager installed. If the latest
     release is older than go.mod, as after a prerelease, put the packages back and change nothing.
  3. Run morph init with the new Go tool: it updates the setup, AGENTS.md and the bindings.

  --dry-run   Show the commands of steps 1 and 2 and change nothing. morph init does not run.
  --json      Print JSON. The report of morph init is in "init".

Example: morph upgrade`,
	"adapter": `

NAME is tanstack (TanStack Query) or swr (SWR). Without a subcommand, morph adapter lists the adapters.

  list            Show each adapter: enabled or not, and the installed versions of its packages.
  add NAME...     Install @morphtools/NAME at the version of the Go tool, and the library that it
                  wraps when the app cannot resolve it. Then add NAME to "adapters" in
                  morph.config.json and generate.
  remove NAME...  Remove NAME from "adapters", generate, and uninstall @morphtools/NAME. The library
                  that it wraps stays installed.
  --dry-run       Show what would happen and change nothing. Only with add and remove.
  --json          Print JSON.

Example: morph adapter add tanstack`,
}

func (c command) usage() string {
	return strings.TrimSpace("Usage: morph "+c.name+" "+c.args) + "\n" + c.help
}

// fullUsage is the text of --help: the usage and the details. An argument error shows only the usage.
func (c command) fullUsage() string {
	return c.usage() + details[c.name]
}

func findCommand(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

// wantsHelp reports whether args ask for help. Arguments after -- belong to another program.
func wantsHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "-h", "-help", "--help":
			return true
		}
	}
	return false
}

func wantsJSON(args []string) bool {
	return slices.Contains(args, "--json") || slices.Contains(args, "-json")
}

func writeJSON(value any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(value)
}

// usageError reports wrong arguments and exits with code 2. With --json, the report is the
// command's normal JSON object, so scripts can always parse standard output.
func usageError(c command, err error, jsonReport any) {
	if jsonReport != nil {
		writeJSON(jsonReport)
	} else {
		fmt.Fprintf(os.Stderr, "morph %s: %v\n%s\n", c.name, err, c.usage())
	}
	os.Exit(2)
}

// commandReport is the JSON report of add, generate, routes, openapi and check with a single
// diagnostic.
func commandReport(code string, err error, fix string) report {
	return report{Version: 1, Operations: []contract.Operation{}, Diagnostics: []contract.Diagnostic{{Code: code, Message: err.Error(), Fix: fix}}}
}

func main() {
	takeLauncher()
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		if len(args) == 2 {
			if c, ok := findCommand(args[1]); ok {
				fmt.Println(c.fullUsage())
				return
			}
		}
		fmt.Println(usage())
		return
	}
	if args[0] == nextCommand {
		runNext(args[1:])
	}
	if args[0] == "--version" {
		args[0] = "version"
	}
	c, ok := findCommand(args[0])
	if !ok {
		fmt.Fprintf(os.Stderr, "morph: unknown command %q\n%s\n", args[0], usage())
		os.Exit(2)
	}
	if wantsHelp(args[1:]) {
		fmt.Println(c.fullUsage())
		return
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch c.name {
	case "version":
		if len(args) > 1 {
			usageError(c, fmt.Errorf("unexpected arguments: %v", args[1:]), nil)
		}
		fmt.Println("morph", versionString())
	case "init":
		flags := flag.NewFlagSet("init", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		opts := setupOptions{version: buildVersion(), run: runCommand}
		flags.StringVar(&opts.workspace, "workspace", "", "editor workspace root")
		flags.StringVar(&opts.module, "module", "", "Go module path for a new go.mod")
		flags.BoolVar(&opts.dryRun, "dry-run", false, "report the changes without making them")
		flags.BoolVar(&opts.noAgentFiles, "no-agent-files", false, "do not change AGENTS.md or CLAUDE.md")
		jsonOut := flags.Bool("json", false, "print a JSON report")
		err := flags.Parse(args[1:])
		if err == nil && flags.NArg() != 0 {
			err = fmt.Errorf("unexpected arguments: %v", flags.Args())
		}
		if err != nil {
			var r any
			if wantsJSON(args[1:]) {
				r = setupReport{Version: 1, App: root, Changes: []string{}, Manual: []string{}, Warnings: []string{}, Error: err.Error()}
			}
			usageError(c, err, r)
		}
		if opts.workspace == "" {
			opts.workspace = editor.Workspace(root)
		}
		opts.workspace, err = filepath.Abs(opts.workspace)
		var r setupReport
		if err == nil {
			r, err = setupApp(root, opts)
		}
		// A refused link is a MORPH500 diagnostic with its own fix, as in the other commands.
		if link, ok := errors.AsType[*output.LinkError](err); ok {
			r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Code: "MORPH500", Message: err.Error(), Fix: link.Fix + " Then run morph init again."})
			err = nil
		}
		if *jsonOut {
			if err != nil {
				r.Error = err.Error()
			}
			writeJSON(r)
		} else {
			if err == nil || len(r.Changes) > 0 {
				printSetup(r, err != nil || len(r.Diagnostics) > 0)
			}
			printDiagnostics(r.Diagnostics)
			// With --json, the error is in the report only.
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
		if err != nil || len(r.Manual) > 0 || len(r.Diagnostics) > 0 {
			os.Exit(1)
		}
	case "upgrade":
		jsonOut := wantsJSON(args[1:])
		opts, err := parseUpgradeArgs(args[1:])
		if err != nil {
			var r any
			if jsonOut {
				r = upgradeReport{Version: 1, App: root, Changes: []string{}, Warnings: []string{}, Error: err.Error()}
			}
			usageError(c, err, r)
		}
		opts.run, opts.selected = runCommand, selectedMorph
		r, err := runUpgrade(root, opts)
		code := 0
		if err != nil {
			// to names the release that go.mod requires only after a complete upgrade. A failed init
			// keeps it: go.mod has the new release, and the init report has the error.
			r.To, r.Error, code = "", err.Error(), 1
		}
		if !jsonOut {
			if err == nil || len(r.Changes) > 0 {
				printUpgrade(r, err != nil)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
		// The new release finishes the work, also when the versions did not change: a retry after
		// a failed init then completes it.
		if err == nil && !opts.dryRun {
			r.Init, code, err = runNewInit(root, jsonOut)
			if err != nil {
				r.Error = err.Error()
				if !jsonOut {
					fmt.Fprintln(os.Stderr, err)
				}
			}
		}
		if jsonOut {
			writeJSON(r)
		}
		os.Exit(code)
	case "packages":
		flags := flag.NewFlagSet("packages", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		workspace := flags.String("workspace", "", "editor workspace root")
		cwd := flags.String("cwd", root, "original driver directory")
		if err := flags.Parse(args[1:]); err != nil {
			usageError(c, err, nil)
		}
		if *workspace == "" {
			*workspace = editor.Workspace(root)
		}
		dir, err := filepath.Abs(*workspace)
		if err == nil {
			err = editor.Packages(root, dir, *cwd, flags.Args(), os.Stdin, os.Stdout)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "watch", "dev":
		if c.name == "watch" && len(args) > 1 {
			usageError(c, fmt.Errorf("unexpected arguments: %v", args[1:]), nil)
		}
		// The process catches the stop signals until it exits, and it never gives them their default
		// action again: more copies can come while it shuts down, because a terminal sends Ctrl-C to
		// the whole process group, and go tool and the npm launcher forward their copies. A late copy
		// with the default action would kill the process, which go tool reports as "signal:
		// interrupt" with exit code 1. signal.Ignore has a short window with the default action too.
		ctx, _ := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		err = watch(ctx, root, args)
		// morph dev ends with the exit code of next dev.
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "add":
		if err := scaffold.Check(args[1:]); err != nil {
			var r any
			if wantsJSON(args[1:]) {
				// The report gives the fix of a known problem, such as a reserved parameter name.
				problem, fix := scaffold.Explain(err)
				r = commandReport("MORPH401", errors.New(problem), cmp.Or(fix, "Run morph add --help."))
			}
			usageError(c, err, r)
		}
		if !execute(root, args, nil) {
			os.Exit(1)
		}
	case "adapter":
		a, err := parseAdapterArgs(args[1:])
		if err != nil {
			var r any
			if wantsJSON(args[1:]) {
				r = commandReport("MORPH402", err, "Run morph adapter --help.")
			}
			usageError(c, err, r)
		}
		r, notes, err := runAdapter(root, a, runCommand)
		if err != nil {
			r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Code: "MORPH500", Message: err.Error(), Fix: "Correct the issue and run " + strings.Join(append([]string{"morph adapter", a.sub}, a.names...), " ") + " again."})
		}
		if r.Diagnostics == nil {
			r.Diagnostics = []contract.Diagnostic{}
		}
		if wantsJSON(args[1:]) {
			writeJSON(r)
		} else {
			printAdapters(r.Adapters)
			for _, path := range r.Changes {
				fmt.Println(path)
			}
			for _, path := range r.Removed {
				if a.dryRun {
					fmt.Println("Would remove", path)
				} else {
					fmt.Println("Removed", path)
				}
			}
			if len(r.Diagnostics) == 0 {
				for _, note := range notes {
					fmt.Println(note)
				}
			}
			printDiagnostics(r.Diagnostics)
			for _, warning := range r.Warnings {
				fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
			}
		}
		if len(r.Diagnostics) > 0 {
			os.Exit(1)
		}
	case "generate", "routes", "openapi", "check":
		if len(args) > 2 || len(args) == 2 && !wantsJSON(args[1:]) {
			err := fmt.Errorf("unexpected arguments: %v", args[1:])
			var r any
			if wantsJSON(args[1:]) {
				r = commandReport("MORPH500", err, "Run morph "+c.name+" --help.")
			}
			usageError(c, err, r)
		}
		if !execute(root, args, nil) {
			os.Exit(1)
		}
	}
}

// versionString is the Morph version of this binary, as Go recorded it in the build.
func versionString() string {
	m := morphModule()
	switch {
	case m == nil:
		return "unknown"
	case m.Replace != nil:
		return m.Version + " => " + m.Replace.Path
	}
	return m.Version
}

type report struct {
	Version     int                   `json:"version"`
	Operations  []contract.Operation  `json:"operations"`
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
	Changes     []string              `json:"changes,omitempty"`
	Removed     []string              `json:"removed,omitempty"`
	Add         *scaffold.Result      `json:"add,omitempty"`
	Adapters    []adapterStatus       `json:"adapters,omitempty"` // Only for morph adapter list.
	Warnings    []string              `json:"warnings,omitempty"`
	packages    []string              // See scan.Result.Packages.
	outputs     []string              // The generated files that the run left on disk, after Apply.
	written     bool                  // The run changed Go sources, so after an error only generation is left.
}

// apiURL matches a URL of a route in a message: /api at the start of the text or after a space,
// a quote or a parenthesis. A file path such as app/api/posts does not match.
var apiURL = regexp.MustCompile(`(^|[\s"'(])/api\b`)

// addBasePath adds the base path to the route URLs in the messages of the report, so that they
// show the URLs that Next.js serves, as the path of each operation does. It runs once per report:
// a URL with the base path no longer matches apiURL.
func (r *report) addBasePath(base string) {
	if base == "" {
		return
	}
	with := func(text string) string { return apiURL.ReplaceAllString(text, "${1}"+base+"/api") }
	for i := range r.Diagnostics {
		r.Diagnostics[i].Message, r.Diagnostics[i].Fix = with(r.Diagnostics[i].Message), with(r.Diagnostics[i].Fix)
	}
	for i := range r.Warnings {
		r.Warnings[i] = with(r.Warnings[i])
	}
}

// watchState is what the watcher keeps between generation runs. The watcher generates again
// after each change, so its output does not ask the user to run morph generate.
type watchState struct {
	before      []byte                // The snapshot before this run, or nil for the first run.
	warnings    []string              // The warnings of the last run without errors and of the failed runs after it.
	diagnostics []contract.Diagnostic // The errors of the last run.
	// outputs are the generated files that the last run left on disk, relative to the root, or
	// nil when it did not write. settle checks that they still exist.
	outputs []string
	// packages are the folders of the packages that the routes imported in the last run that
	// loaded them, which the snapshot walk skips. The snapshots watch them too.
	packages []string
	// final is true when the command stops if this run fails, as on the first run of morph dev.
	// The output then has the wording of a command that runs once.
	final bool
}

// retries reports whether the watcher runs again after the next change when this run fails.
func (w *watchState) retries() bool {
	return w != nil && !w.final
}

// rerun is the command that finishes the work of args after the user fixed an error. morph generate
// creates no route for add and finishes no step of init or adapter, which generates as init.
func rerun(args []string) string {
	switch args[0] {
	case "openapi":
		return "morph openapi"
	case "add", "init":
		return "the same command again"
	}
	return "morph generate"
}

// execute runs a command and prints its report. w is nil outside the watcher.
func execute(root string, args []string, w *watchState) bool {
	r := report{Version: 1, Operations: []contract.Operation{}}
	if err := run(root, args, w, &r); err != nil {
		next := rerun(args)
		if r.written {
			next = "morph generate"
		}
		fix := "Correct the issue and run " + next + "."
		if w.retries() {
			fix = "Correct the issue. The watcher generates again after the next change."
		}
		// A refused link has its own fix, such as replacing the link with a regular folder.
		if link, ok := errors.AsType[*output.LinkError](err); ok {
			fix = link.Fix + " Then run " + next + "."
			if w.retries() {
				fix = link.Fix + " The watcher generates again after the next change."
			}
		}
		r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Code: "MORPH500", Message: err.Error(), Fix: fix})
	}
	if r.Diagnostics == nil {
		r.Diagnostics = []contract.Diagnostic{}
	}
	if wantsJSON(args) {
		if err := writeJSON(r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return false
		}
	} else {
		if a := r.Add; a != nil {
			fmt.Printf("%s %s api.%s  %s\n", a.Method, a.Path, a.Name, a.Source)
			if a.Example != "" {
				fmt.Println(a.Example)
			}
			if a.Existing {
				fmt.Println("Operation already exists.")
			}
			if a.DryRun {
				fmt.Println("Dry run. No files written.")
			}
		}
		for _, op := range r.Operations {
			fmt.Printf("%-6s %s  api.%s  %s:%d\n", op.Method, op.Path, op.Name, op.Source, op.Line)
		}
		// check lists each stale file in its MORPH301 or MORPH302 diagnostic, so it prints no
		// unlabeled path. The other commands print the files that they write.
		if args[0] != "check" {
			for _, path := range r.Changes {
				fmt.Println(path)
			}
		}
		for _, path := range r.Removed {
			fmt.Println("Removed", path)
		}
		// The watcher prints the same errors once, not again after each save that keeps them.
		errs := r.Diagnostics
		if w.retries() && slices.Equal(errs, w.diagnostics) {
			errs = nil
		}
		printDiagnostics(errs)
		for _, warning := range r.Warnings {
			// The watcher prints a warning once, not again after each change.
			if w == nil || !slices.Contains(w.warnings, warning) {
				fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
			}
		}
		// Only check and generate need a reminder. A version mismatch (MORPH502) has its own fix.
		// The watcher prints the line only with errors that it prints.
		if w.retries() && len(errs) > 0 {
			fmt.Fprintln(os.Stderr, "Bindings may be stale. Fix the errors and save to update them.")
		} else if (args[0] == "generate" || args[0] == "check") && slices.ContainsFunc(errs, func(d contract.Diagnostic) bool {
			return d.Code != "MORPH502"
		}) {
			fmt.Fprintln(os.Stderr, "Bindings may be stale. Fix errors and run morph generate.")
		}
	}
	if w != nil {
		// A failed run can stop before it has all warnings, so it only adds to them.
		if len(r.Diagnostics) == 0 {
			w.warnings = nil
		}
		for _, warning := range r.Warnings {
			if !slices.Contains(w.warnings, warning) {
				w.warnings = append(w.warnings, warning)
			}
		}
		w.diagnostics = r.Diagnostics
		w.outputs = r.outputs
		if r.packages != nil {
			w.packages = skippedDirs(root, r.packages)
		}
	}
	return len(r.Diagnostics) == 0
}

func printDiagnostics(diagnostics []contract.Diagnostic) {
	for _, d := range diagnostics {
		if d.Source != "" {
			fmt.Fprintf(os.Stderr, "%s:%d:%d ", d.Source, d.Line, d.Column)
		}
		fmt.Fprintf(os.Stderr, "%s %s\n%s\n", d.Code, d.Message, d.Fix)
	}
}

// lockApp serializes generation across commands, including the final step of init.
func lockApp(root string) (*os.File, error) {
	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

// run expects arguments that main already checked.
func run(root string, args []string, w *watchState, r *report) error {
	dir, err := lockApp(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := os.Stat(root + "/go.mod"); err != nil {
		return fmt.Errorf("expected go.mod at the app root: %w", err)
	}
	cfg, err := loadConfig(root)
	if err != nil {
		return err
	}
	if args[0] == "check" {
		r.Warnings = append(r.Warnings, cfg.pkg.webpackWarnings()...)
	}
	// The first run of morph watch and morph dev stops on a version mismatch, as generate does.
	if args[0] == "check" || args[0] == "generate" && (w == nil || w.final) {
		mod, err := readModule(root)
		if err != nil {
			return err
		}
		if mod != nil && mod.declares(toolPath) {
			r.Diagnostics = cfg.pkg.versionDiagnostics(root, mod.version())
			if args[0] == "generate" && len(r.Diagnostics) > 0 {
				return nil
			}
		}
	}
	if args[0] != "routes" {
		for _, s := range urlSettings(root, cfg) {
			// morph check fails on a mismatch that is certain, so that next build does not ship a
			// client whose calls fail. The other commands only warn: dev must not stop, and
			// generate is part of the fix.
			if args[0] == "check" && s.fix != "" {
				r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Code: "MORPH500", Message: s.message, Fix: s.fix})
			} else {
				r.Warnings = append(r.Warnings, s.warning())
			}
		}
	}
	return r.runRoutes(root, cfg, args, w, scan.Analyze(root, "", nil))
}

// runRoutes uses the effective config and scan, including those planned by init --dry-run.
func (r *report) runRoutes(root string, cfg appConfig, args []string, w *watchState, scanned scan.Result) error {
	var documentWarnings []string
	defer func() {
		r.addBasePath(cfg.BasePath)
		// Their URLs come from the operations and have the base path already.
		r.Warnings = append(r.Warnings, documentWarnings...)
	}()
	// A refused link comes first: the scan does not read linked Go files, and a planned removal of
	// the output of their operations must not run.
	if err := output.CheckLinks(root); err != nil {
		return err
	}
	ops, edits, ds := scanned.Operations, scanned.Edits, scanned.Diagnostics
	configWarnings := r.Warnings
	r.Warnings = append(configWarnings, scanned.Warnings...)
	r.packages = scanned.Packages
	if len(ds) > 0 {
		r.Diagnostics = append(r.Diagnostics, ds...)
		return nil
	}
	// init without operations still plans the output, so that it removes the output of deleted
	// routes, as generate does.
	switch args[0] {
	case "add":
		result, ds := scaffold.Plan(root, args[1:], ops, scanned.NextRoutes)
		if len(ds) > 0 {
			r.Diagnostics = append(r.Diagnostics, ds...)
			return nil
		}
		result.Path = cfg.routePath(result.Path)
		r.Add = &result
		if result.Existing {
			break
		}
		// The new route can change the warnings, for example a Middleware that now has a route.
		scanned = scan.Analyze(root, result.Source, result.Code)
		ops, edits, ds = scanned.Operations, scanned.Edits, scanned.Diagnostics
		r.Warnings = append(append(configWarnings, scanned.Warnings...), result.Warnings...)
		r.packages = scanned.Packages
		if len(ds) > 0 {
			r.Diagnostics = append(r.Diagnostics, ds...)
			return nil
		}
	}
	for i := range ops {
		ops[i].Path = cfg.routePath(ops[i].Path)
		for j, competitor := range ops[i].Competitors {
			ops[i].Competitors[j] = cfg.routePath(competitor)
		}
	}
	if args[0] == "routes" {
		r.Operations = append(r.Operations, ops...)
		return nil
	}
	var changes []output.Change
	var outputs []string
	document := cfg.OpenAPI
	if args[0] == "openapi" {
		// The command writes only the document.
		document, edits = cmp.Or(document, defaultDocument), nil
	} else {
		client := layout.Detect(root).Client
		files, ds := generate.Render(ops, client)
		if len(ds) > 0 {
			r.Diagnostics = append(r.Diagnostics, ds...)
			return nil
		}
		cfg.filterAdapters(files, client)
		var err error
		if changes, err = output.Plan(root, files); err != nil {
			return err
		}
		outputs = slices.Sorted(maps.Keys(files))
	}
	if document != "" {
		var version string
		_ = json.Unmarshal(cfg.pkg.Version, &version) // Without a version string, the document has a fallback.
		body, warnings, ds := generate.OpenAPI(ops, generate.APIInfo{Title: cfg.pkg.Name, Version: version, BasePath: cfg.BasePath})
		if len(ds) > 0 {
			r.Diagnostics = append(r.Diagnostics, ds...)
			return nil
		}
		documentWarnings = warnings
		change, err := output.PlanDocument(root, document, body)
		if errors.Is(err, output.ErrForeignDocument) {
			next := "Then run " + rerun(args) + "."
			if w.retries() {
				next = "The watcher then generates again."
			}
			r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{
				Location: contract.Location{Source: document, Line: 1, Column: 1},
				Code:     "MORPH303",
				Message:  err.Error(),
				Fix:      fmt.Sprintf(`Move or delete the file, or set another path in "openapi" in %s. %s`, configFile, next),
			})
			return nil
		}
		if err != nil {
			return err
		}
		if change != nil {
			changes = append(changes, *change)
		}
		outputs = append(outputs, document)
	}
	// The watcher passes its snapshot: when a source changed since, it stops and runs again. A
	// change of generated files only, such as a deleted client file, does not stop it.
	if w != nil && w.before != nil {
		after, err := snapshot(root, w.packages)
		if err != nil {
			return err
		}
		if !sameSources(w.before, after) {
			return nil
		}
	}
	for _, edit := range edits {
		r.Changes = append(r.Changes, edit.Path)
		if args[0] == "check" {
			r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Location: contract.Location{Source: edit.Path, Line: 1, Column: 1}, Code: "MORPH302", Message: "Go identifiers do not match the operation filename.", Fix: "Run morph generate."})
		}
	}
	for _, c := range changes {
		if (args[0] == "generate" || args[0] == "init") && c.Data == nil {
			r.Removed = append(r.Removed, c.Path)
		} else {
			r.Changes = append(r.Changes, c.Path)
		}
	}
	if args[0] == "check" {
		for _, c := range changes {
			r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Location: contract.Location{Source: c.Path, Line: 1, Column: 1}, Code: "MORPH301", Message: "Generated output is stale.", Fix: "Run morph generate."})
		}
		return nil
	}
	if args[0] == "init" && slices.Contains(args, "--dry-run") {
		return nil
	}
	if r.Add != nil {
		if !r.Add.Existing {
			r.Changes = append([]string{r.Add.Source}, r.Changes...)
		}
		if r.Add.DryRun {
			return nil
		}
		if err := r.Add.Write(root); err != nil {
			return err
		}
		r.written = !r.Add.Existing
	}
	// Sources change first: EditSources checks every file before it writes one, so the common
	// failure leaves everything as it was. A later failure needs one more generation.
	regenerate := func(err error) error {
		// The watcher sees the changed sources and generates again by itself.
		if err != nil && r.written && !w.retries() {
			return fmt.Errorf("%w. The Go sources are already updated, so run morph generate again", err)
		}
		return err
	}
	if err := output.EditSources(root, edits); err != nil {
		return regenerate(err)
	}
	r.written = r.written || len(edits) > 0
	if err := output.Apply(root, changes); err != nil {
		return regenerate(err)
	}
	r.outputs = outputs
	return nil
}

func (pkg packageJSON) versionDiagnostics(root, version string) []contract.Diagnostic {
	if version == "" {
		return nil // No published version to compare for a local Go replacement.
	}
	want := strings.TrimPrefix(version, "v")
	var ds []contract.Diagnostic
	for _, name := range pkg.morphPackages() {
		if got := installedVersion(root, name); got != "" && got != want {
			fix := fmt.Sprintf("Run %s to install %s@%s.", initCommand(root), name, want)
			if newerRelease(got, want) {
				fix += fmt.Sprintf(" Or run go get -tool %s@v%s to update the Go tool.", toolPath, got)
			}
			ds = append(ds, contract.Diagnostic{
				Code:    "MORPH502",
				Message: fmt.Sprintf("%s %s is installed, but go.mod requires Morph %s.", name, got, version),
				Fix:     fix,
			})
		}
	}
	return ds
}

// urlSetting is a problem with the basePath or trailingSlash of next.config and of
// morph.config.json. Only a mismatch that Morph is certain about, and that morph.config.json can
// fix, has a fix.
type urlSetting struct {
	message, fix string
}

// warning is the text of the problem as a warning.
func (s urlSetting) warning() string {
	if s.fix == "" {
		return s.message
	}
	return s.message + " " + s.fix
}

// urlSettings returns the problems when the basePath or trailingSlash of next.config and of
// morph.config.json can differ. A value that Morph cannot read gives a problem only when the config
// mentions it or morph.config.json sets it: many apps wrap their config in a plugin that sets
// neither, and morph check runs on every build. The scan warns about a config file that Morph
// cannot read.
func urlSettings(root string, cfg appConfig) []urlSetting {
	config := setup.FindNextConfig(root)
	if config.Err != nil {
		return nil
	}
	name := cmp.Or(config.Name, "next.config")
	next := config.Settings()
	// When the file sets a literal that only its fallback can change, the scan already gives the
	// real reason: Next.js reads next.config.mts only when Node.js supports TypeScript.
	own := setup.ReadNextSettings(config.Source)
	fallback := config.Fallback != nil
	var settings []urlSetting
	switch {
	case next.TrailingSlashKnown && next.TrailingSlash && !cfg.TrailingSlash:
		settings = append(settings, urlSetting{
			message: name + " sets trailingSlash: true, but " + configFile + " does not. Next.js redirects client requests without a trailing slash and the calls fail.",
			fix:     "Set \"trailingSlash\": true in " + configFile + " and run morph generate.",
		})
	case !next.TrailingSlashKnown && !(fallback && own.TrailingSlashKnown) && config.Mentions("trailingSlash"):
		settings = append(settings, urlSetting{message: unknownURLSetting(name, "trailingSlash")})
	}
	switch base := next.BasePath; {
	case next.BasePathKnown && !basePathPattern.MatchString(base):
		settings = append(settings, urlSetting{message: unsupportedBasePath(name, base)})
	case next.BasePathKnown && base == "" && cfg.BasePath != "":
		settings = append(settings, noBasePath(name, cfg.BasePath))
	case next.BasePathKnown && base != cfg.BasePath:
		settings = append(settings, urlSetting{
			message: fmt.Sprintf("%s sets basePath: %q, but %s sets \"basePath\": %q. The generated client calls the wrong URLs and they fail with 404.", name, base, configFile, cfg.BasePath),
			fix:     fmt.Sprintf("Set \"basePath\": %q in %s and run morph generate.", base, configFile),
		})
	case !next.BasePathKnown && !(fallback && own.BasePathKnown) && (cfg.BasePath != "" || config.Mentions("basePath")):
		settings = append(settings, urlSetting{message: unknownURLSetting(name, "basePath")})
	}
	return settings
}

func (cfg appConfig) filterAdapters(files map[string][]byte, client string) {
	for _, name := range supportedAdapters {
		if slices.Contains(cfg.Adapters, name) {
			continue
		}
		for path := range files {
			prefix := client + "/" + name
			if path == prefix+".ts" || strings.HasPrefix(path, prefix+"/") {
				delete(files, path)
			}
		}
	}
}
