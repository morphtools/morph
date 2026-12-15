package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/morphtools/morph/internal/agents"
	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/output"
)

// snapshot polls module sources so newly created routes and imported models need no registration.
// The first half hashes the sources. The second half hashes only the paths of generated files, so
// a deleted route.go or client folder is generated again, but the watcher's own writes do not
// count as a source change.
func snapshot(root string) ([]byte, error) {
	sources, generated := sha256.New(), sha256.New()
	l := layout.Detect(root)
	fmt.Fprintf(sources, "%s\x00", l.Client)
	morphDir := filepath.Join(root, filepath.FromSlash(l.Client))
	// generate reads every folder in these trees, so the watcher must not skip a route in a
	// folder such as app/api/dist.
	var trees []string
	for _, tree := range []string{l.API, l.Unserved, l.Client} {
		if tree != "" {
			trees = append(trees, filepath.Join(root, filepath.FromSlash(tree)))
		}
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// Skip what the user cannot read, such as the data folder of a database container.
			if path != root && errors.Is(err, fs.ErrPermission) {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return err
		}
		name := d.Name()
		if d.IsDir() {
			skip := strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "dist"
			if path != root && skip && !slices.ContainsFunc(trees, func(tree string) bool { return strings.HasPrefix(path, tree+string(filepath.Separator)) }) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if strings.HasPrefix(path, morphDir+string(filepath.Separator)) && strings.HasSuffix(name, ".ts") {
			fmt.Fprintf(generated, "%s\x00", path)
			return nil
		}
		config := filepath.Dir(path) == root && (name == "package.json" || name == configFile || name == legacyConfigFile)
		if !config && !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum" {
			return nil
		}
		b, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if err != nil {
			return err
		}
		if (name == "route.go" || name == "params.go") && strings.HasPrefix(string(b), output.Marker) {
			fmt.Fprintf(generated, "%s\x00", path)
			return nil
		}
		fmt.Fprintf(sources, "%s\x00%d\x00", path, len(b))
		sources.Write(b)
		return nil
	})
	return generated.Sum(sources.Sum(nil)), err
}

// sameSources reports whether two snapshots have the same sources.
func sameSources(a, b []byte) bool {
	return len(a) == 2*sha256.Size && len(b) == 2*sha256.Size && bytes.Equal(a[:sha256.Size], b[:sha256.Size])
}

// recovered records the result of a generation run in failed and reports whether the run fixed
// the errors of an earlier run. A run that saw a source change may have stopped before it
// generated, so it fixes nothing yet: the next run decides.
func recovered(failed *bool, ok, sourcesSame bool) bool {
	if !ok {
		*failed = true
		return false
	}
	if !*failed || !sourcesSame {
		return false
	}
	*failed = false
	return true
}

func watch(ctx context.Context, root string, args []string) error {
	before, err := snapshot(root)
	if err != nil {
		return err
	}
	ok := execute(root, []string{"generate"}, nil)
	failed := !ok
	prev := before
	if after, err := snapshot(root); err == nil && sameSources(before, after) {
		prev = after
	}
	var done chan error
	if args[0] == "dev" {
		if !ok {
			return fmt.Errorf("generation failed before next dev")
		}
		// Like next dev with its own section, keep the Morph section of AGENTS.md in step with the
		// installed version. A failure here must not stop the dev server.
		if cfg, err := loadConfig(root); err == nil && !cfg.NoAgentFiles {
			changed, err := agents.Refresh(root, layout.Detect(root))
			for _, name := range changed {
				fmt.Fprintf(os.Stderr, "morph: updated the Morph section in %s\n", name)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "morph: did not update the Morph section of the agent files: %v\n", err)
			}
		}
		flags := args[1:]
		if len(flags) > 0 && flags[0] == "--" {
			flags = flags[1:]
		}
		cmd := exec.Command("next", append([]string{"dev"}, flags...)...)
		cmd.Dir = root
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		done = make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		defer func() {
			group := -cmd.Process.Pid
			_ = syscall.Kill(group, syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				_ = syscall.Kill(group, syscall.SIGKILL)
				<-done
			}
		}()
	}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	var pending []byte
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-done:
			close(done)
			return err
		case <-tick.C:
			now, err := snapshot(root)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
			if slices.Equal(prev, now) {
				pending = nil
				continue
			}
			if !slices.Equal(pending, now) {
				pending = now
				continue
			}
			ok := execute(root, []string{"generate"}, now)
			// Take in the generated files that this run wrote, unless a source changed meanwhile.
			after, err := snapshot(root)
			same := err == nil && sameSources(now, after)
			prev = now
			if same {
				prev = after
			}
			if recovered(&failed, ok, same) {
				fmt.Println("Errors fixed. Bindings are up to date.")
			}
			pending = nil
		}
	}
}
