package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/morphtools/morph/internal/output"
)

// Poll module sources so newly created routes and imported models need no registration.
func snapshot(root string) ([]byte, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		config := filepath.Dir(path) == root && (name == "package.json" || name == "morph.json")
		if !d.Type().IsRegular() || (!config && !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if (name == "route.go" || name == "params.go") && strings.HasPrefix(string(b), output.Marker) {
			return nil
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(b))
		h.Write(b)
		return nil
	})
	return h.Sum(nil), err
}

func watch(ctx context.Context, root string, args []string) error {
	prev, err := snapshot(root)
	if err != nil {
		return err
	}
	ok := execute(root, []string{"generate"}, nil)
	var done chan error
	if args[0] == "dev" {
		if !ok {
			return fmt.Errorf("generation failed before next dev")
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
			execute(root, []string{"generate"}, now)
			prev = now
			pending = nil
		}
	}
}
