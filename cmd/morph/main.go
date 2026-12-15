// Command morph manages Go routes from a Next application root.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/morphtools/morph/internal/contract"
	"github.com/morphtools/morph/internal/editor"
	"github.com/morphtools/morph/internal/generate"
	"github.com/morphtools/morph/internal/output"
	"github.com/morphtools/morph/internal/scaffold"
	"github.com/morphtools/morph/internal/scan"
)

const usage = `Usage: morph <command> [options]
  init [--workspace DIR] [--module PATH] [--dry-run] [--json]
                  Set up Morph in a Next.js app: go.mod, packages, next.config, scripts, morph.json, editor
  packages        Serve a go/packages driver request on stdin
  add METHOD PATH [--name NAME] [--context] [--query 'key?:type'] [--body key:type] [--dry-run]
  generate        Update owned bindings and HTTP handlers
  routes          List operations from source
  check           Fail if generated files are stale
  watch           Regenerate when sources or configuration change
  dev [args...]   Watch and run next dev

Use --json with init, add, generate, routes or check. Run from the Next app root.`

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage)
		return
	}
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch args[0] {
	case "init":
		flags := flag.NewFlagSet("init", flag.ExitOnError)
		opts := setupOptions{version: buildVersion(), run: runCommand}
		flags.StringVar(&opts.workspace, "workspace", editor.Workspace(root), "editor workspace root")
		flags.StringVar(&opts.module, "module", "", "Go module path for a new go.mod")
		flags.BoolVar(&opts.dryRun, "dry-run", false, "report the changes without making them")
		jsonOut := flags.Bool("json", false, "print a JSON report")
		flags.Parse(args[1:])
		if flags.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "usage: morph init [--workspace DIR] [--module PATH] [--dry-run] [--json]")
			os.Exit(2)
		}
		opts.workspace, err = filepath.Abs(opts.workspace)
		var r setupReport
		if err == nil {
			r, err = setupApp(root, opts)
		}
		if *jsonOut {
			if err != nil {
				r.Error = err.Error()
			}
			json.NewEncoder(os.Stdout).Encode(r)
		} else if err == nil || len(r.Changes) > 0 {
			printSetup(r, err != nil)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if err != nil || len(r.Manual) > 0 {
			os.Exit(1)
		}
	case "packages":
		flags := flag.NewFlagSet("packages", flag.ExitOnError)
		workspace := flags.String("workspace", editor.Workspace(root), "editor workspace root")
		cwd := flags.String("cwd", root, "original driver directory")
		flags.Parse(args[1:])
		dir, err := filepath.Abs(*workspace)
		if err == nil {
			err = editor.Packages(root, dir, *cwd, flags.Args(), os.Stdin, os.Stdout)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "watch", "dev":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		err = watch(ctx, root, args)
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "generate", "routes", "check", "add":
		if !execute(root, args, nil) {
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}

type report struct {
	Version     int                   `json:"version"`
	Operations  []contract.Operation  `json:"operations"`
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
	Changes     []string              `json:"changes,omitempty"`
	Add         *scaffold.Result      `json:"add,omitempty"`
}

func (r *report) fail(code string, err error) {
	r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Code: code, Message: err.Error(), Fix: "Correct the issue and run morph generate."})
}

func execute(root string, args []string, before []byte) bool {
	r := report{Version: 1, Operations: []contract.Operation{}}
	if err := run(root, args, before, &r); err != nil {
		r.fail("MORPH500", err)
	}
	if r.Diagnostics == nil {
		r.Diagnostics = []contract.Diagnostic{}
	}
	if slices.Contains(args, "--json") {
		if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return false
		}
	} else {
		if a := r.Add; a != nil {
			fmt.Printf("%s api.%s  %s\n%s\n", a.Path, a.Name, a.Source, a.Example)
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
		for _, path := range r.Changes {
			fmt.Println(path)
		}
		for _, d := range r.Diagnostics {
			if d.Source != "" {
				fmt.Fprintf(os.Stderr, "%s:%d:%d ", d.Source, d.Line, d.Column)
			}
			fmt.Fprintf(os.Stderr, "%s %s\n%s\n", d.Code, d.Message, d.Fix)
		}
		if len(r.Diagnostics) > 0 {
			fmt.Fprintln(os.Stderr, "Bindings may be stale. Fix errors and run morph generate.")
		}
	}
	return len(r.Diagnostics) == 0
}

func run(root string, args []string, before []byte, r *report) error {
	if args[0] != "add" && (len(args) > 2 || len(args) == 2 && args[1] != "--json") {
		return fmt.Errorf("unexpected arguments: %v", args[1:])
	}
	dir, err := os.Open(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	if _, err := os.Stat(root + "/go.mod"); err != nil {
		return fmt.Errorf("expected go.mod at the app root: %w", err)
	}
	cfg, err := loadConfig(root)
	if err != nil {
		return err
	}
	ops, edits, ds := scan.Plan(root, "", nil)
	if len(ds) > 0 {
		r.Diagnostics = ds
		return nil
	}
	switch args[0] {
	case "add":
		result, ds := scaffold.Plan(root, args[1:], ops)
		if len(ds) > 0 {
			r.Diagnostics = ds
			return nil
		}
		r.Add = &result
		if result.Existing {
			break
		}
		ops, edits, ds = scan.Plan(root, result.Source, result.Code)
		if len(ds) > 0 {
			r.Diagnostics = ds
			return nil
		}
	}
	for i := range ops {
		ops[i].Path = cfg.BasePath + ops[i].Path
	}
	if args[0] == "routes" {
		r.Operations = append(r.Operations, ops...)
		return nil
	}
	files, ds := generate.Render(ops)
	if len(ds) > 0 {
		r.Diagnostics = ds
		return nil
	}
	cfg.filterAdapters(files)
	changes, err := output.Plan(root, files)
	if err != nil {
		return err
	}
	if before != nil {
		after, err := snapshot(root)
		if err != nil {
			return err
		}
		if !slices.Equal(before, after) {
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
		r.Changes = append(r.Changes, c.Path)
	}
	if args[0] == "check" {
		for _, c := range changes {
			r.Diagnostics = append(r.Diagnostics, contract.Diagnostic{Location: contract.Location{Source: c.Path, Line: 1, Column: 1}, Code: "MORPH301", Message: "Generated output is stale.", Fix: "Run morph generate."})
		}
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
	}
	if err := output.EditSources(root, edits); err != nil {
		return err
	}
	return output.Apply(root, changes)
}

func (cfg appConfig) filterAdapters(files map[string][]byte) {
	for _, name := range supportedAdapters {
		if slices.Contains(cfg.Adapters, name) {
			continue
		}
		for path := range files {
			prefix := "src/morph/" + name
			if path == prefix+".ts" || strings.HasPrefix(path, prefix+"/") {
				delete(files, path)
			}
		}
	}
}
