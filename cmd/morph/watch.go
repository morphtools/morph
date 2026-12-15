package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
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
			// A route can import a Go package from any folder, such as internal/dist or
			// lib/.shared, so the watcher skips only the folders of Git, Next and npm.
			if path != root && (name == ".git" || name == ".next" || name == "node_modules") {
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
	state := &watchState{}
	ok := execute(root, []string{"generate"}, state)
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
		// next dev runs in a process group of its own, which a helper from this binary leads. The
		// helper holds the read end of a pipe and stops the group at EOF, when this process dies
		// without the cleanup below, as on SIGKILL.
		self, err := os.Executable()
		if err != nil {
			return err
		}
		alive, parent, err := os.Pipe()
		if err != nil {
			return err
		}
		defer parent.Close()
		cmd := exec.Command(self, append([]string{nextCommand, "dev"}, flags...)...)
		cmd.Dir = root
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		cmd.ExtraFiles = []*os.File{alive}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		err = cmd.Start()
		alive.Close()
		if err != nil {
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
			state.before = now
			ok := execute(root, []string{"generate"}, state)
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

// nextCommand is the hidden command that morph dev runs to start next dev.
const nextCommand = "__next"

// runNext runs next with args in the process group that this process leads. It ends like next,
// with its exit code. When the pipe on file descriptor 3 reaches EOF, morph dev has died, so it
// stops the group: first with SIGTERM, and after a grace period with SIGKILL.
func runNext(args []string) {
	// Signals to the group would stop the wrong processes if morph dev did not start this one.
	if syscall.Getpgrp() != os.Getpid() {
		fmt.Fprintf(os.Stderr, "morph: %s is internal to morph dev\n", nextCommand)
		os.Exit(2)
	}
	syscall.CloseOnExec(3)
	alive := os.NewFile(3, "morph dev")
	// morph dev stops the group, and this process must outlive next to report its exit code. A
	// handled signal, unlike an ignored one, has its default action again in next.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	cmd := exec.Command("next", args...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		done <- err
	} else {
		go func() { done <- cmd.Wait() }()
	}
	orphaned := make(chan struct{})
	go func() {
		if _, err := io.Copy(io.Discard, alive); err == nil {
			close(orphaned)
		}
	}()
	select {
	case err := <-done:
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		if err != nil {
			// morph dev stopped the group, so it expects next to end this way.
			if len(stop) == 0 {
				fmt.Fprintln(os.Stderr, err)
			}
			os.Exit(1)
		}
		os.Exit(0)
	case <-orphaned:
		_ = syscall.Kill(0, syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		// Processes that next started can still be alive. This also ends this process.
		_ = syscall.Kill(0, syscall.SIGKILL)
		os.Exit(1)
	}
}
