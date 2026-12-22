package main

import (
	"bytes"
	"cmp"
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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/morphtools/morph/internal/agents"
	"github.com/morphtools/morph/internal/layout"
	"github.com/morphtools/morph/internal/output"
	"github.com/morphtools/morph/internal/setup"
)

// snapshot polls module sources so newly created routes and imported models need no registration.
// The first half hashes the sources. The second half hashes only the paths of generated files, so
// a deleted route.go or client folder is generated again, but the watcher's own writes do not
// count as a source change. It also hashes the content of the OpenAPI document, so that the watcher
// sees when the user edits the document, and when the user fixes it after MORPH303. The sources
// include the Next.js config and the paths of the page and route files in the app folder, such as
// page.tsx: these routes can take URLs of an operation.
//
// The walk skips node_modules, vendor and dot folders, such as .git or a copy of the app in
// .claude/worktrees, except in the route trees and the client folder: they can be large, and a
// change there is rarely a change of the routes. In the app folder it enters them only for the page
// and route files, because Next.js serves these, see nextRoute. packages adds the folders of
// imported packages that the walk skips, from skippedDirs, without their subfolders.
func snapshot(root string, packages []string) ([]byte, error) {
	sources, generated := sha256.New(), sha256.New()
	l := layout.Detect(root)
	fmt.Fprintf(sources, "%s\x00", l.Client)
	morphDir := filepath.Join(root, filepath.FromSlash(l.Client))
	app := filepath.Join(root, filepath.FromSlash(l.App))
	trees := routeTrees(root, l)
	// The Next.js config counts by the content that Next.js reads, also through a link, such as
	// next.config.js -> config.cjs. Next.js reads the config file of the nearest parent folder when
	// the app has none, and the fallback of next.config.mts when Node.js does not support
	// TypeScript. The names of the files that Next.js ignores count too: the scan warns about them.
	next := setup.FindNextConfig(root)
	for config := &next; config != nil; config = config.Fallback {
		fmt.Fprintf(sources, "%s\x00%q\x00%t\x00%d\x00", config.Name, config.Ignored, config.Err != nil, len(config.Source))
		sources.Write(config.Source)
	}
	file := func(path, name string) error {
		if strings.HasPrefix(path, morphDir+string(filepath.Separator)) && strings.HasSuffix(name, ".ts") {
			fmt.Fprintf(generated, "%s\x00", path)
			return nil
		}
		config := filepath.Dir(path) == root && (name == "package.json" || name == configFile)
		if !config && !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum" {
			return nil
		}
		h, err := hashes.lookup(path, name == "route.go" || name == "params.go")
		// A file can disappear after the walk found it, as in a folder deletion. The next snapshot
		// sees the deletion.
		if errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.generated {
			fmt.Fprintf(generated, "%s\x00", path)
			return nil
		}
		fmt.Fprintf(sources, "%s\x00%d\x00", path, h.size)
		sources.Write(h.sum[:])
		return nil
	}
	hashes.mu.Lock()
	defer hashes.mu.Unlock()
	hashes.next = make(map[string]fileHash, len(hashes.last))
	defer func() { hashes.last, hashes.next = hashes.next, nil }()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// Skip what the user cannot read, such as the data folder of a database container, and
			// what disappeared after the walk found it.
			if path != root && (errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist)) {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return err
		}
		if d.IsDir() {
			if path != root && skipName(d.Name()) && !inTree(trees, path) && !inTree([]string{app}, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") && nextRoute(app, path, d.Name()) {
			// The path of a page or route file is a source while it counts as one, also as a
			// link, see layout.RouteFile.
			if layout.RouteFile(path, d) {
				fmt.Fprintf(sources, "%s\x00", path)
			}
			return nil
		}
		if !d.Type().IsRegular() || routesOnly(root, path, trees) && !nextRoute(app, path, d.Name()) {
			return nil
		}
		return file(path, d.Name())
	})
	if err != nil {
		return nil, err
	}
	// A config with an error is a source, so its fix starts a run.
	if cfg, err := readConfig(root); err == nil && cfg.OpenAPI != "" {
		// The error tells a missing document from a folder or another file that Morph cannot read. A
		// refused link counts by its error, because the document behind it can be the same as the one
		// that replaces the link.
		var h fileHash
		err := output.RefuseLink(root, cfg.OpenAPI)
		if err == nil {
			h, err = hashes.lookup(filepath.Join(root, filepath.FromSlash(cfg.OpenAPI)), false)
		}
		fmt.Fprintf(generated, "%s\x00%v\x00%v\x00%x\x00", cfg.OpenAPI, err, h.mode.Type(), h.sum)
	}
	for _, dir := range packages {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, err
		}
		for _, e := range entries {
			if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			if err := file(filepath.Join(dir, e.Name()), e.Name()); err != nil {
				return nil, err
			}
		}
	}
	return generated.Sum(sources.Sum(nil)), nil
}

// racyWindow is how long after its last change a file stays racy: a later change can keep the
// same size and modification time, because a file system can store the time with a precision as
// low as one or two seconds. The cache reads a racy file again on each snapshot.
const racyWindow = 2 * time.Second

// fileHash is what a snapshot takes from a source file: its size, the SHA-256 of its content and
// whether it is a generated route.go or params.go, with the stat fields that tell when the
// content can have changed.
type fileHash struct {
	size      int64
	sum       [sha256.Size]byte
	generated bool
	modTime   time.Time
	mode      fs.FileMode
	ino       uint64
	readAt    time.Time
}

// hashCache keeps the hashes of the files of the last snapshot, so that an idle watcher stats
// each file instead of reading it. A snapshot reads a file again when its size, modification
// time, mode or inode changed, or when it was racy at the last read. Like the build cache of the
// go command, it misses a change that keeps the size, the mode, the inode and a modification time
// older than racyWindow, as when a tool writes the file in place and then sets its old time back.
//
// next collects the entries that the current snapshot uses, and becomes last at its end, so the
// cache holds only files that still exist.
type hashCache struct {
	mu   sync.Mutex
	last map[string]fileHash
	next map[string]fileHash
}

var hashes hashCache

// lookup returns the hash of the file at path. A file that can be generated, a route.go or a
// params.go, counts as generated when its content starts with the marker of Morph.
func (c *hashCache) lookup(path string, canBeGenerated bool) (fileHash, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return fileHash{}, err
	}
	var ino uint64
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		ino = uint64(st.Ino)
	}
	h, ok := c.last[path]
	if !ok || h.size != info.Size() || !h.modTime.Equal(info.ModTime()) ||
		h.mode != info.Mode() || h.ino != ino ||
		h.readAt.Sub(h.modTime) < racyWindow {
		// The stat comes before the read: a change during the read gives a new stat next time.
		readAt := time.Now()
		b, err := os.ReadFile(path)
		if err != nil {
			return fileHash{}, err
		}
		h = fileHash{
			size:      int64(len(b)),
			sum:       sha256.Sum256(b),
			generated: canBeGenerated && strings.HasPrefix(string(b), output.Marker),
			modTime:   info.ModTime(),
			mode:      info.Mode(),
			ino:       ino,
			readAt:    readAt,
		}
	}
	c.next[path] = h
	return h, nil
}

// skipName reports whether the snapshot walk skips a folder with this name.
func skipName(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor"
}

// nextRoute reports whether Next.js can serve the file at path as a page or a route, such as
// page.tsx or route.go, by its name and its folder: a folder of the app folder that is not private,
// see layout.Private. The scan finds the routes with the same rule.
func nextRoute(app, path, name string) bool {
	if !strings.HasPrefix(name, "page.") && !strings.HasPrefix(name, "route.") || !inTree([]string{app}, path) {
		return false
	}
	rel, _ := filepath.Rel(app, filepath.Dir(path))
	return !slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)), layout.Private)
}

// routesOnly reports whether the walk enters the folder of the file at path only for the page and
// route files: a folder that skipName skips outside the app folder, or one of its subfolders.
func routesOnly(root, path string, trees []string) bool {
	if inTree(trees, path) {
		return false
	}
	rel, _ := filepath.Rel(root, filepath.Dir(path))
	return rel != "." && slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)), skipName)
}

// routeTrees returns the folders where the walk skips nothing: generate reads every folder of the
// route trees, so a route in a folder such as app/api/.hidden counts too.
func routeTrees(root string, l layout.Layout) []string {
	var trees []string
	for _, tree := range []string{l.API, l.Unserved, l.Client} {
		if tree != "" {
			trees = append(trees, filepath.Join(root, filepath.FromSlash(tree)))
		}
	}
	return trees
}

func inTree(trees []string, path string) bool {
	return slices.ContainsFunc(trees, func(tree string) bool { return strings.HasPrefix(path, tree+string(filepath.Separator)) })
}

// skippedDirs returns the package folders in dirs that the snapshot walk skips, such as
// vendor/example.com/x or a module in a dot folder that go.mod replaces.
func skippedDirs(root string, dirs []string) []string {
	trees := routeTrees(root, layout.Detect(root))
	var skipped []string
	for _, dir := range dirs {
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || inTree(trees, dir) {
			continue
		}
		if slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)), skipName) {
			skipped = append(skipped, dir)
		}
	}
	return skipped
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

// settle returns the snapshot that the watcher compares the next ones with, after a generation
// run that started from now, a snapshot with the packages in old. It also reports whether the
// sources stayed the same during the run: then the snapshot takes in the generated files that the
// run wrote, and it uses the packages that the run loaded, so that a new import does not count as
// a change. Otherwise it is now, and the watcher generates again.
//
// outputs are the generated files that the run left on disk. A user or a script can remove one
// after the run wrote it and before the snapshot sees it. The snapshot would then take in the
// removal as output of the run, and the watcher would not generate the file again. So a missing
// output gives nil, which no snapshot equals, and the watcher generates again. The check comes
// after the snapshot, so a removal after the check is a change in the next snapshot.
func settle(root string, now []byte, old, packages, outputs []string) ([]byte, bool) {
	after, err := snapshot(root, old)
	if err != nil || !sameSources(now, after) {
		return now, false
	}
	if !slices.Equal(old, packages) {
		if after, err = snapshot(root, packages); err != nil {
			return now, false
		}
	}
	for _, name := range outputs {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			return nil, false
		}
	}
	return after, true
}

// launcherEnv names the variable in which the npm launcher passes to morph dev and morph watch the
// number of a file descriptor: one end of a pipe whose other end only the launcher holds. go tool
// runs between the launcher and this process, and it stays alive when the launcher gets SIGKILL.
// The pipe reaches EOF when the launcher ends, also when it stays a zombie: a zombie has closed its
// files. A user who runs morph watch in a terminal has no launcher.
const launcherEnv = "MORPH_LAUNCHER_FD"

// launcherGone is closed when the pipe of the launcher reaches EOF. Without a launcher it is nil,
// and a receive from it blocks forever. takeLauncher sets it.
var launcherGone chan struct{}

// takeLauncher reads launcherEnv and removes it from the environment before this process starts
// others. The pipe is closed on exec, so that next dev, the processes of the routes and a morph
// command that they run neither get it nor keep it open. A value that does not name a pipe or a
// socket is ignored.
func takeLauncher() {
	value, ok := os.LookupEnv(launcherEnv)
	os.Unsetenv(launcherEnv)
	fd, err := strconv.Atoi(value)
	if !ok || err != nil || fd < 3 {
		return
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return
	}
	if kind := stat.Mode & syscall.S_IFMT; kind != syscall.S_IFIFO && kind != syscall.S_IFSOCK {
		return
	}
	syscall.CloseOnExec(fd)
	gone := make(chan struct{})
	launcherGone = gone
	go func() {
		_, _ = io.Copy(io.Discard, os.NewFile(uintptr(fd), "launcher"))
		close(gone)
	}()
}

// orphaned reports whether the watcher must stop as on SIGTERM because the processes that started
// it died without stopping it, as on SIGKILL: its parent died, so that it now has a parent other
// than ppid, or the launcher died. The launcher can be dead already: it can die while go tool
// builds this program.
func orphaned(ppid int) bool {
	select {
	case <-launcherGone:
		return true
	default:
		return os.Getppid() != ppid
	}
}

// morphRequirement describes the Morph that go.mod in root requires: a version such as v0.1.12,
// or the local copy that replaces it. As in Go, a replacement of the required version wins over
// one without a version, and a replacement of another version does not apply. It returns "" when
// go.mod does not require Morph or cannot be read, as while a tool writes it.
func morphRequirement(root string) string {
	mod, err := readModule(root)
	if err != nil || mod == nil {
		return ""
	}
	required := ""
	for _, r := range mod.Require {
		if r.Path == modulePath {
			required = r.Version
		}
	}
	if required == "" {
		return ""
	}
	replacement := ""
	for _, r := range mod.Replace {
		if r.Old.Path != modulePath {
			continue
		}
		local := strings.TrimSpace("the local copy " + r.New.Path + " " + r.New.Version)
		if r.Old.Version == required {
			return local
		}
		if r.Old.Version == "" {
			replacement = local
		}
	}
	return cmp.Or(replacement, required)
}

// requirementWatch notices when go.mod starts to require another Morph, as after morph upgrade or
// go get -tool. The watcher runs the release that go.mod required when it started, so after such a
// change each run would write the generated files of the old release over the files of the new one.
type requirementWatch struct {
	root    string
	started string // The requirement when the watcher started, or "" to watch nothing.
	mod     []byte // The content of go.mod at the last check.
}

func newRequirementWatch(root string) *requirementWatch {
	mod, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	return &requirementWatch{root: root, started: morphRequirement(root), mod: mod}
}

// changed returns the new requirement when go.mod requires another Morph than at the start, or "".
// It reads go.mod and parses it only when the content changed.
func (w *requirementWatch) changed() string {
	if w.started == "" {
		return ""
	}
	mod, err := os.ReadFile(filepath.Join(w.root, "go.mod"))
	if err != nil || bytes.Equal(mod, w.mod) {
		return ""
	}
	w.mod = mod
	if now := morphRequirement(w.root); now != "" && now != w.started {
		return now
	}
	return ""
}

// stopForRequirement returns the error that stops morph dev or morph watch, named by command,
// after go.mod changed the Morph that it requires.
func (w *requirementWatch) stopForRequirement(command, now string) error {
	return fmt.Errorf("go.mod changed Morph from %s to %s. morph %s stopped, because it still runs the old release and would generate the files with it. Start it again, for example with %s.", w.started, now, command, morphCommand(w.root, command))
}

func watch(ctx context.Context, root string, args []string) error {
	ppid := os.Getppid()
	if orphaned(ppid) {
		return nil
	}
	requirement := newRequirementWatch(root)
	// Before the first run, the imports of the routes are unknown, so the snapshot only walks.
	before, err := snapshot(root, nil)
	if err != nil {
		return err
	}
	// The watcher stops when its first run fails, so that run has the output of morph generate.
	state := &watchState{final: true}
	if !execute(root, []string{"generate"}, state) {
		if args[0] == "dev" {
			return errors.New("morph dev did not start next dev because of the errors above. Fix them and start it again.")
		}
		return errors.New("morph watch stopped because of the errors above. Fix them and start it again.")
	}
	state.final = false
	// The first run can take a while, and next dev must not start without the launcher.
	if orphaned(ppid) {
		return nil
	}
	var failed bool
	prev, _ := settle(root, before, nil, state.packages, state.outputs)
	var done chan error
	if args[0] == "dev" {
		// Like next dev with its own section, keep the Morph section of AGENTS.md in step with the
		// installed version. A failure here must not stop the dev server.
		if cfg, err := loadConfig(root); err == nil && !cfg.NoAgentFiles {
			changed, err := agents.Refresh(root, layout.Detect(root), agentManager(root))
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
		case <-launcherGone:
			return nil
		case err := <-done:
			close(done)
			return err
		case <-tick.C:
			if os.Getppid() != ppid {
				return nil
			}
			if changed := requirement.changed(); changed != "" {
				return requirement.stopForRequirement(args[0], changed)
			}
			now, err := snapshot(root, state.packages)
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
			old := state.packages
			ok := execute(root, []string{"generate"}, state)
			var same bool
			prev, same = settle(root, now, old, state.packages, state.outputs)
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
	cmd := exec.Command(nextPath(), args...)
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
			// When morph dev stops the group, or has died, it expects next to end this way. next can
			// end before this process sees the signal, so the signal that ended next counts too.
			select {
			case <-orphaned:
			default:
				if len(stop) == 0 && !stopSignal(err) {
					fmt.Fprintln(os.Stderr, err)
				}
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

// nextPath returns the executable node_modules/.bin/next in the app folder or in the nearest
// parent folder that has one, as npm run finds it, so that morph dev works without npm too.
// Otherwise it returns next, which exec looks up in PATH.
func nextPath() string {
	dir, err := os.Getwd()
	for err == nil {
		path := filepath.Join(dir, "node_modules", ".bin", "next")
		if _, err := exec.LookPath(path); err == nil {
			return path
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "next"
}

// stopSignal reports whether a process ended by err was stopped by SIGTERM, SIGINT or SIGHUP, the
// signals that stop morph dev.
func stopSignal(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		return false
	}
	switch status.Signal() {
	case syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP:
		return true
	}
	return false
}
