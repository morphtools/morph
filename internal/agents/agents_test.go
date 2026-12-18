package agents

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/morphtools/morph/internal/layout"
)

var root = layout.Layout{App: "app", API: "app/api", Client: "morph", Unserved: "src/app/api"}
var src = layout.Layout{App: "src/app", API: "src/app/api", Client: "src/morph"}

const nextBlock = "<!-- BEGIN:nextjs-agent-rules -->\n\n## This is NOT the Next.js you know\n\n<!-- END:nextjs-agent-rules -->\n"

func TestBlock(t *testing.T) {
	b := Block(root, "npm")
	if !strings.HasPrefix(b, Begin+"\n") || !strings.HasSuffix(b, "\n"+End) || strings.Count(b, Begin) != 1 {
		t.Fatal(b)
	}
	if !strings.Contains(b, "`app/api` are Go functions") || !strings.Contains(b, "Never put Go routes in `src/app/api`") {
		t.Fatal(b)
	}
	s := Block(src, "npm")
	if !strings.Contains(s, "`src/app/api` are Go functions") || strings.Contains(s, "Never put Go routes") || !strings.Contains(s, "files in `src/morph`") {
		t.Fatal(s)
	}
	if strings.ContainsRune(b, '\u2014') {
		t.Fatal("em dash in the block")
	}
}

func TestApply(t *testing.T) {
	block := Block(src, "npm")
	for _, tc := range []struct{ name, in, want string }{
		{"empty", "", block + "\n"},
		{"blank", "\n\n", "\n\n" + block + "\n"},
		{"append after the Next.js section", nextBlock, nextBlock + "\n" + block + "\n"},
		{"append without a final line break", "# Notes", "# Notes\n\n" + block + "\n"},
		{"replace and keep the rest", "# Mine\n\n" + Begin + "\nold\n" + End + "\n\nMore of mine\n", "# Mine\n\n" + block + "\n\nMore of mine\n"},
		{"CRLF", "# Mine\r\n", "# Mine\r\n\r\n" + strings.ReplaceAll(block, "\n", "\r\n") + "\r\n"},
		{"keep trailing blank lines", "# Notes\n\n\n", "# Notes\n\n\n" + block + "\n"},
		{"keep a final blank line", "# Notes\n\n", "# Notes\n\n" + block + "\n"},
		{"keep trailing spaces", "# Notes  \n \n", "# Notes  \n \n" + block + "\n"},
		{"CRLF blank line", "# Mine\r\n\r\n", "# Mine\r\n\r\n" + strings.ReplaceAll(block, "\n", "\r\n") + "\r\n"},
	} {
		got, err := Apply([]byte(tc.in), block)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %v\n%q\nwant\n%q", tc.name, err, got, tc.want)
		}
		// A second run changes nothing.
		if again, err := Apply(got, block); err != nil || string(again) != string(got) {
			t.Errorf("%s: second run changed the file", tc.name)
		}
	}
	for _, broken := range []string{
		Begin + "\nno end\n",
		"no begin\n" + End + "\n",
		End + "\n" + Begin + "\n",
		Begin + "\n" + End + "\n" + Begin + "\n" + End + "\n",
		// Markers inside a sentence are text, not a section.
		"Morph owns the text between `" + Begin + "` and `" + End + "`.\n",
		"See " + Begin + "\nold\n" + End + "\n",
	} {
		if got, err := Apply([]byte(broken), block); !errors.Is(err, ErrBroken) || string(got) != broken {
			t.Errorf("broken markers %q: %v %q", broken, err, got)
		}
		if HasBlock([]byte(broken)) {
			t.Errorf("HasBlock(%q)", broken)
		}
		if got, err := ApplyClaude([]byte(broken)); !errors.Is(err, ErrBroken) || string(got) != broken {
			t.Errorf("broken CLAUDE.md markers %q: %v %q", broken, err, got)
		}
	}
}

func TestBrokenMarkerDetails(t *testing.T) {
	for _, tc := range []struct{ in, line, reason string }{
		{"# Notes\r\n" + Begin, "line 2", "missing END"},
		{End, "line 1", "missing BEGIN"},
		{"# Notes\n\nSee " + Begin, "line 3", "own line"},
		{Begin + "\n" + End + "\n" + Begin, "line 3", "duplicate BEGIN"},
		{Begin + "\n" + End + "\n" + End, "line 3", "duplicate END"},
		{End + "\n" + Begin, "line 1", "END before BEGIN"},
	} {
		got, err := Apply([]byte(tc.in), "new")
		if string(got) != tc.in || !errors.Is(err, ErrBroken) || !strings.Contains(err.Error(), tc.line) || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%q: got %q, %v", tc.in, got, err)
		}
	}
}

func TestBlankFiles(t *testing.T) {
	for _, in := range []string{"\ufeff", "\n\n\n", " \t\n\n", "\ufeff\r\n\r\n", " \t"} {
		nl := "\n"
		if strings.Contains(in, "\r\n") {
			nl = "\r\n"
		}
		prefix := in
		if in == " \t" {
			prefix += nl
		}
		block := Begin + nl + End
		got, err := Apply([]byte(in), Begin+"\n"+End)
		if err != nil || string(got) != prefix+block+nl || !HasBlock(got) {
			t.Errorf("Apply(%q) = %q, %v", in, got, err)
		}
		got, err = ApplyClaude([]byte(in))
		if err != nil || string(got) != prefix+Import+nl {
			t.Errorf("ApplyClaude(%q) = %q, %v", in, got, err)
		}
		if again, err := ApplyClaude(got); err != nil || string(again) != string(got) {
			t.Errorf("second run after %q: %q, %v", in, again, err)
		}
	}
}

func TestBOMSection(t *testing.T) {
	dir := t.TempDir()
	old := "\ufeff" + Begin + "\r\nold\r\n" + End + "\r\n# Mine"
	if !HasBlock([]byte(old)) {
		t.Error("BOM hides the first marker")
	}
	if got, err := ApplyClaude([]byte(old)); err != nil || string(got) != old {
		t.Errorf("init changed a private section: %q, %v", got, err)
	}
	write(t, dir, "CLAUDE.md", old)
	if changed, err := Refresh(dir, src, "npm"); err != nil || !slices.Equal(changed, []string{"CLAUDE.md"}) {
		t.Fatal(changed, err)
	}
	want := "\ufeff" + strings.ReplaceAll(Block(src, "npm"), "\n", "\r\n") + "\r\n# Mine"
	if got := read(t, dir, "CLAUDE.md"); got != want {
		t.Fatalf("refreshed CLAUDE.md = %q", got)
	}
}

func TestApplyEncoding(t *testing.T) {
	for _, in := range []string{"\xFF\xFE#\x00 \x00M\x00", "# a\x00b\n"} {
		if got, err := Apply([]byte(in), Block(src, "npm")); err != ErrEncoding || string(got) != in {
			t.Errorf("%q: %v", in, err)
		}
	}
	// A UTF-8 byte order mark stays in front.
	if got, err := Apply([]byte("\xEF\xBB\xBF# Mine\n"), "B"); err != nil || string(got) != "\xEF\xBB\xBF# Mine\n\nB\n" {
		t.Errorf("%q %v", got, err)
	}
}

func TestWritable(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "AGENTS.md", "")
	if err := Writable(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, "AGENTS.md"), filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if err := Writable(filepath.Join(dir, "AGENTS.md")); err != ErrHardLink {
		t.Fatal(err)
	}
	write(t, dir, "README.md", "")
	if err := os.Chmod(filepath.Join(dir, "README.md"), 0444); err != nil {
		t.Fatal(err)
	}
	if err := Writable(filepath.Join(dir, "README.md")); err != ErrReadOnly {
		t.Fatal(err)
	}
}

func TestApplyClaude(t *testing.T) {
	for in, want := range map[string]string{
		"":                         "@AGENTS.md\n",
		"# Claude\n":               "# Claude\n\n@AGENTS.md\n",
		"# Claude":                 "# Claude\n\n@AGENTS.md\n",
		"# Claude\r\n":             "# Claude\r\n\r\n@AGENTS.md\r\n",
		"@AGENTS.md\n":             "@AGENTS.md\n",
		"# Claude\n @./AGENTS.md":  "# Claude\n @./AGENTS.md",
		"\xEF\xBB\xBF@AGENTS.md\n": "\xEF\xBB\xBF@AGENTS.md\n",
		"# Claude\n\n\n":           "# Claude\n\n\n@AGENTS.md\n",
		"See @AGENTS.md for rules": "See @AGENTS.md for rules",
		"- @./AGENTS.md\n":         "- @./AGENTS.md\n",
		"Not @AGENTS.mdx\n":        "Not @AGENTS.mdx\n\n@AGENTS.md\n",
	} {
		if got, err := ApplyClaude([]byte(in)); err != nil || string(got) != want {
			t.Errorf("%q: %q, %v, want %q", in, got, err, want)
		}
	}
}

func TestTarget(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	write(t, dir, "CLAUDE.md", "")
	write(t, other, "AGENTS.md", "")
	if path, err := Target(dir, "AGENTS.md"); !os.IsNotExist(err) || path != filepath.Join(dir, "AGENTS.md") {
		t.Fatal(path, err)
	}
	if path, err := Target(dir, "CLAUDE.md"); err != nil || path != filepath.Join(dir, "CLAUDE.md") {
		t.Fatal(path, err)
	}
	// A link in the same folder leads to its target.
	if err := os.Symlink("CLAUDE.md", filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if path, err := Target(dir, "AGENTS.md"); err != nil || path != filepath.Join(dir, "CLAUDE.md") {
		t.Fatal(path, err)
	}
	// A link to another folder, or a broken link, is not changed.
	link := t.TempDir()
	if err := os.Symlink(filepath.Join(other, "AGENTS.md"), filepath.Join(link, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing.md", filepath.Join(link, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	for _, name := range Names {
		if _, err := Target(link, name); err != ErrLink {
			t.Fatal(name, err)
		}
	}
}

func TestLinksToMissingFile(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "CLAUDE.md")
	for target, want := range map[string]bool{
		"AGENTS.md":                             true,
		"./AGENTS.md":                           true,
		filepath.Join(dir, "AGENTS.md"):         true,
		filepath.Join(t.TempDir(), "AGENTS.md"): false,
		"other.md":                              false,
		"missing/../AGENTS.md":                  false,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if got := LinksTo(dir, "CLAUDE.md", "AGENTS.md"); got != want {
			t.Errorf("link to %q: got %v, want %v", target, got, want)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// On a volume that ignores letter case, a link to agents.md reaches AGENTS.md once the real run
// creates it, so the dry run must accept it too.
func TestLinksToOtherCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("agents.md", filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	_, err := os.Lstat(filepath.Join(dir, "claude.md"))
	fold := err == nil
	if got := LinksTo(dir, "CLAUDE.md", "AGENTS.md"); got != fold {
		t.Errorf("dry run: got %v, want %v", got, fold)
	}
	write(t, dir, "AGENTS.md", Block(root, "npm")+"\n")
	if _, err := Target(dir, "CLAUDE.md"); (err == nil) != fold {
		t.Errorf("real run: %v", err)
	}
}

func TestImports(t *testing.T) {
	for _, tc := range []struct {
		src, path string
		want      bool
	}{
		{"@../web/AGENTS.md\n", "../web/AGENTS.md", true},
		{"See @./../web/AGENTS.md.\n", "../web/AGENTS.md", true},
		{"@AGENTS.md\n", "../web/AGENTS.md", false},
		{"```\n@../web/AGENTS.md\n```\n", "../web/AGENTS.md", false},
	} {
		if got, err := Imports([]byte(tc.src), tc.path); err != nil || got != tc.want {
			t.Errorf("Imports(%q, %q) = %v, %v", tc.src, tc.path, got, err)
		}
	}
}

func TestClaudeLinkChain(t *testing.T) {
	dir := t.TempDir()
	link := func(name, target string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	link("CLAUDE.md", "rules.md")
	link("rules.md", "AGENTS.md")
	link("absolute.md", filepath.Join(dir, "CLAUDE.md"))
	link("outside.md", filepath.Join(t.TempDir(), "AGENTS.md"))
	link("broken.md", "outside.md")
	link("loop.md", "cycle.md")
	link("cycle.md", "loop.md")
	for _, name := range []string{"broken.md", "loop.md"} {
		if LinksTo(dir, name, "AGENTS.md") {
			t.Errorf("%s would bypass the manual step", name)
		}
	}
	for _, name := range []string{"CLAUDE.md", "absolute.md"} {
		if !LinksTo(dir, name, "AGENTS.md") {
			t.Errorf("dry run missed the link from %s", name)
		}
	}
	write(t, dir, "AGENTS.md", Block(root, "npm")+"\n")
	for _, name := range []string{"CLAUDE.md", "absolute.md"} {
		path, err := Target(dir, name)
		if err != nil || path != filepath.Join(dir, "AGENTS.md") {
			t.Fatalf("real run for %s: %s, %v", name, path, err)
		}
	}
}

// TestBlockManagers checks that every command in the section uses the package manager of the app,
// and that an unknown manager keeps the npx text.
func TestBlockManagers(t *testing.T) {
	npm := Block(root, "npm")
	if Block(root, "") != npm {
		t.Fatal("no manager must give the npm section")
	}
	for _, c := range []struct{ manager, morph, tsc, next string }{
		{"pnpm", "pnpm exec morph", "pnpm exec tsc", "pnpm exec next"},
		{"yarn", "yarn morph", "yarn tsc", "yarn next"},
		{"bun", "bun run morph", "bun run tsc", "bun run next"},
	} {
		b := Block(root, c.manager)
		if strings.Contains(b, "npx") {
			t.Errorf("%s section has npx:\n%s", c.manager, b)
		}
		for _, command := range []string{
			"`" + c.morph + " routes --json`", "`" + c.morph + " add METHOD", "`" + c.morph + " generate --json`",
			"`" + c.tsc + " --noEmit`", "`" + c.next + " typegen`", "then run `" + c.morph + " generate`.",
		} {
			if !strings.Contains(b, command) {
				t.Errorf("%s section is missing %s", c.manager, command)
			}
		}
		// Only the commands differ from the npm section.
		npx := strings.NewReplacer(c.morph, "npx --no morph", c.tsc, "npx --no -- tsc", c.next, "npx --no next")
		if npx.Replace(b) != npm {
			t.Errorf("%s section differs from the npm section in more than the commands", c.manager)
		}
	}
}

func TestRefresh(t *testing.T) {
	dir := t.TempDir()
	// No section: Refresh adds nothing, and creates no file.
	write(t, dir, "CLAUDE.md", "# Mine\n")
	if changed, err := Refresh(dir, src, "npm"); err != nil || len(changed) > 0 {
		t.Fatal(changed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) || read(t, dir, "CLAUDE.md") != "# Mine\n" {
		t.Fatal("Refresh added a section")
	}
	// An old section is replaced, and the text around it stays.
	write(t, dir, "AGENTS.md", nextBlock+"\n"+Begin+"\nold\n"+End+"\n\n# Mine\n")
	if changed, err := Refresh(dir, src, "npm"); err != nil || !slices.Equal(changed, []string{"AGENTS.md"}) {
		t.Fatal(changed, err)
	}
	got := read(t, dir, "AGENTS.md")
	if got != nextBlock+"\n"+Block(src, "npm")+"\n\n# Mine\n" {
		t.Fatalf("%q", got)
	}
	for _, rule := range []string{
		"move the file aside, check it for your own code, then run `npx --no morph generate`",
		"`go test` also fails inside a catch-all folder", "only Next.js builds provide `ParamValues`",
		"counts, sizes and limits, including in path and query fields", "safe integers only",
		"`json:\"id,string\" morph:\"bigint\"`", "For such an ID in a path or query field, use `morph:\"bigint\"` (TypeScript `bigint`) or a Go `string`",
		"each route folder has its own copy of in-memory Go data",
		"If the items of a catch-all are user data, such as file names, put other routes in a different folder",
	} {
		if !strings.Contains(got, rule) {
			t.Errorf("refreshed section is missing %q", rule)
		}
	}
	if changed, err := Refresh(dir, src, "npm"); err != nil || len(changed) > 0 {
		t.Fatal("second refresh", changed, err)
	}
	// Through a link in the same folder, the target changes once.
	os.Remove(filepath.Join(dir, "AGENTS.md"))
	write(t, dir, "CLAUDE.md", Begin+"\nold\n"+End+"\n")
	if err := os.Symlink("CLAUDE.md", filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if changed, err := Refresh(dir, src, "npm"); err != nil || !slices.Equal(changed, []string{"CLAUDE.md"}) {
		t.Fatal(changed, err)
	}
	if info, err := os.Lstat(filepath.Join(dir, "AGENTS.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced", err)
	}
	// A pnpm section stays pnpm, and a change of manager replaces the commands.
	pnpm := Block(src, "pnpm")
	write(t, dir, "CLAUDE.md", pnpm+"\n")
	if changed, err := Refresh(dir, src, "pnpm"); err != nil || len(changed) > 0 || read(t, dir, "CLAUDE.md") != pnpm+"\n" {
		t.Fatal("pnpm refresh", changed, err)
	}
	if changed, err := Refresh(dir, src, "npm"); err != nil || !slices.Equal(changed, []string{"CLAUDE.md"}) || read(t, dir, "CLAUDE.md") != Block(src, "npm")+"\n" {
		t.Fatal("npm refresh", changed, err)
	}
}

// TestPages keeps Pages in step with the docs site, which the npm package bundles.
func TestPages(t *testing.T) {
	data, err := os.ReadFile("../../apps/docs/content/docs/meta.json")
	if err != nil {
		t.Fatal(err)
	}
	var meta struct{ Pages []string }
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, page := range meta.Pages {
		if !strings.HasPrefix(page, "---") && page != "benchmarks" {
			want = append(want, page)
		}
	}
	for _, page := range Pages {
		got = append(got, page.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Pages %q\ndocs  %q", got, want)
	}
}

// TestDocsPage checks that the AI agents page shows the section that init writes for the root layout.
func TestDocsPage(t *testing.T) {
	data, err := os.ReadFile("../../apps/docs/content/docs/ai-agents.mdx")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n"+Block(root, "npm")+"\n") {
		t.Fatal("apps/docs/content/docs/ai-agents.mdx does not show the current Block for the root layout")
	}
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestUsesClaude(t *testing.T) {
	t.Setenv("CLAUDECODE", "")
	t.Setenv("AI_AGENT", "")
	for _, inApp := range []bool{true, false} {
		dir, workspace := t.TempDir(), t.TempDir()
		base := workspace
		if inApp {
			base = dir
		}
		write(t, base, ".claude", "")
		if UsesClaude(dir, workspace) {
			t.Error("regular .claude file counted as a folder")
		}
		path := filepath.Join(base, ".claude")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
		if !UsesClaude(dir, workspace) {
			t.Error("missed .claude folder")
		}
	}
	dir, workspace := t.TempDir(), t.TempDir()
	write(t, workspace, "CLAUDE.md", "")
	if !UsesClaude(dir, workspace) {
		t.Error("missed workspace CLAUDE.md")
	}
}

func TestClaudeImports(t *testing.T) {
	for _, in := range []string{
		"(@AGENTS.md)", "`@AGENTS.md`", "See ` @AGENTS.md ` here",
		"Use `` a ` @./AGENTS.md b `` here",
		"Use `this\n@AGENTS.md\nexample`",
		"<!-- @AGENTS.md -->", "Example <!--\n @./AGENTS.md \n--> done",
		"```\n@AGENTS.md\n```", "  ~~~md\n@./AGENTS.md\n  ~~~~",
		"````md\n```\n@AGENTS.md\n```\n````",
		"\ufeff```md\r\n@AGENTS.md\r\n```",
		"@AGENTS.md.bak", "name@AGENTS.md", "@AGENTS.md/other", "@AGENTS.md.,",
		"<!-- example\n    -->", "    @AGENTS.md", "See\n\n    @AGENTS.md",
		"# See\n    @AGENTS.md", "See\n---\n    @AGENTS.md", "See\n```\n```\n    @AGENTS.md",
		"See @AGENTS.md?", "See @AGENTS.md!!", "See @AGENTS.md:",
		"<instructions>\n@AGENTS.md\n</instructions>",
		"<rules>\nRead the project rules in @AGENTS.md before you work.\n</rules>",
		"<details>\n@AGENTS.md\n</details>", "<div>\n@AGENTS.md\n</div>", "   <div>\n@AGENTS.md\n</div>",
		"> ~~~\n> @AGENTS.md\n> ~~~", "- ~~~\n  @AGENTS.md\n  ~~~",
		"> ```\n> @AGENTS.md\n> ```", "- ```\n  @AGENTS.md\n  ```",
		"* ~~~md\n  @AGENTS.md\n  ~~~", "+ ~~~\n  @AGENTS.md\n  ~~~",
		"> 1. ~~~\n>    @AGENTS.md\n>    ~~~",
		"10. ~~~\n    @AGENTS.md\n    ~~~", "-     @AGENTS.md",
		"~~~\n> ~~~\n@AGENTS.md\n~~~", "```\n- ```\n@AGENTS.md\n```",
	} {
		nl := newline([]byte(in))
		got, err := ApplyClaude([]byte(in))
		if err != nil || string(got) != in+nl+nl+Import+nl {
			t.Errorf("missing active import after %q: %q, %v", in, got, err)
		}
		if again, err := ApplyClaude(got); err != nil || string(again) != string(got) {
			t.Errorf("second run after %q: %q, %v", in, again, err)
		}
	}
	for _, in := range []string{
		"See @AGENTS.md.", "See @AGENTS.md, please", "- @./AGENTS.md",
		"See @AGENTS.md;", "See @AGENTS.md!", "See\n    @AGENTS.md", "See\r\n    @AGENTS.md\r\n",
		"<!-- @AGENTS.md --> See @AGENTS.md", "Use ` @AGENTS.md ` or @./AGENTS.md.",
		"```\n<!--\n```\n@AGENTS.md", "`<!--` See @AGENTS.md",
		"See @AGENTS.md for rules", "@AGENTS.md", "See @./AGENTS.md.",
		"<!-- note --> See @AGENTS.md", "<!--\nnote\n--> @AGENTS.md", "<!-- a -->\n@AGENTS.md",
		"<details>\n\n@AGENTS.md\n\n</details>",
		"<div>\n\n@AGENTS.md\n\n</div>", "<prefix>\n\n@AGENTS.md",
	} {
		if got, err := ApplyClaude([]byte(in)); err != nil || string(got) != in {
			t.Errorf("redundant import after %q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"```md\n@AGENTS.md", "<!-- @AGENTS.md"} {
		if got, err := ApplyClaude([]byte(in)); err == nil || string(got) != in {
			t.Errorf("cannot safely append to %q: %q, %v", in, got, err)
		}
	}
}

func TestClaudeRawHTML(t *testing.T) {
	for _, block := range []struct{ start, end string }{
		{"<pre>", "</pre>"}, {"   <PrE class=\"sample\">", "</PRE>"},
		{"<script type=\"text/plain\">", "text</script>"}, {"<style>", "</style>"},
		{"<textarea>", "</textarea>"}, {"<![CDATA[", "]]>"}, {"<?xml", "?>"},
		{"<!DOCTYPE foo", ">"}, {"<!X", ">"}, {"<!--", "-->"},
	} {
		open := block.start + "\n\n@AGENTS.md\n\n"
		if got, err := ApplyClaude([]byte(open)); !errors.Is(err, ErrUnclosed) || string(got) != open {
			t.Errorf("open block %q: got %q, %v", open, got, err)
		}
		closed := open + block.end
		got, err := ApplyClaude([]byte(closed))
		if err != nil || string(got) != closed+"\n\n"+Import+"\n" {
			t.Errorf("closed block %q: got %q, %v", closed, got, err)
		}
		for _, in := range []string{closed + "\n" + Import, block.start + block.end + "\n" + Import} {
			if got, err := ApplyClaude([]byte(in)); err != nil || string(got) != in {
				t.Errorf("active import after %q: got %q, %v", in, got, err)
			}
		}
	}
}

func TestClaudeRawHTMLInContainers(t *testing.T) {
	for _, in := range []string{
		"- <style> tags are ignored here\n- other item\n",
		"> <pre>\n> sample\n",
		"> <pre>\n>@AGENTS.md",
		"- <style>\n\n  @AGENTS.md",
		"> 1. <pre>\n>    @AGENTS.md",
		"- > <!DOCTYPE foo\n  > hidden\n  > @AGENTS.md",
		// A block that starts on a later line of a list item belongs to the item.
		"Rules\n\n- item\n    <pre>\n\n  @AGENTS.md\n\n    </pre>\n",
		"Rules\n\n- item\n    ~~~\n  @AGENTS.md\n    ~~~\n",
		"- item\n\n  - nested\n      ~~~\n    @AGENTS.md\n      ~~~\n",
		// A list item in a quote continues on the quoted lines, and a tab counts as
		// four columns.
		"GCONTROL471\n\n> - item\n>     ~~~\n>   @AGENTS.md\n>     ~~~\n",
		"> - item\n>     <pre>\n>\n>   @AGENTS.md\n>\n>     </pre>\n",
		"> 1. item\n>     ~~~\n>    @AGENTS.md\n>     ~~~\n",
		"- item\n\t~~~\n  @AGENTS.md\n\t~~~\n",
		"-\titem\n\t  ~~~\n\t@AGENTS.md\n\t  ~~~\n",
		">\t- item\n>\t    ~~~\n>\t  @AGENTS.md\n>\t    ~~~\n",
		// An HTML block ends at a blank line or with its container. Until then a
		// quote or list marker is part of the block.
		"  </pre>\n+ item\n\n    @AGENTS.md\n",
		"1) item\n    </pre>\n<style>\n\n  @AGENTS.md\n</style>\n",
		"</style>\n>\n> @AGENTS.md\n",
		"</div>\n- item\n  @AGENTS.md\n",
		// It ends with the item, so the appended import is active.
		"Rules\n\n- item\n  <pre>\n  sample\n",
		"Rules\n\n1. item\n   <style>\n   sample\n",
		"Rules\n\n- item\n  ~~~\n  sample\n",
		"> ~~~\n> sample\n",
		// Claude Code keeps a line with less indent in the list item, as a lazy continuation, until
		// a blank line or a new block. An open fence or HTML block in the item hides it.
		"# N\n\n- Start the app:\n  ```sh\n  npm run dev\n@AGENTS.md\n",
		"- item\n  <pre>\n  x\n@AGENTS.md\n",
		"- item\n  <div>\n@AGENTS.md\n",
		"- item\n  <div>\n  x\n@AGENTS.md\n",
		"1. Install:\n   ~~~\n   npm i\nThen read the rules: @AGENTS.md\n",
		"1. a\n   ```\n   x\n  @AGENTS.md\n",
		"- item\n  ```sh\n  x\nfoo\n@AGENTS.md\n",
		"- item\n  ```sh\n  x\n> @AGENTS.md\n",
		"> - item\n>   ```\n>   x\n> @AGENTS.md\n",
		"- a\n  - b\n    ```\n    x\n@AGENTS.md\n",
	} {
		got, err := ApplyClaude([]byte(in))
		if err != nil || string(got) != strings.TrimSuffix(in, "\n")+"\n\n"+Import+"\n" {
			t.Errorf("missing active import after %q: %q, %v", in, got, err)
		}
		if again, err := ApplyClaude(got); err != nil || string(again) != string(got) {
			t.Errorf("second run after %q: %q, %v", in, again, err)
		}
	}
	for _, in := range []string{
		"- <style>\n- @AGENTS.md",
		"> <pre>\n@AGENTS.md",
		"> 1. <pre>\n> 2. @AGENTS.md",
		"- > <textarea>\n  @AGENTS.md",
		// A fence or raw block ends with the quote or list item that contains it.
		"Rules\n\n> ~~~\n> sample\n\n@AGENTS.md\n",
		"Rules\n\n- ~~~\n  sample\n\n@AGENTS.md\n",
		"Rules\n\n- item\n  <pre>\n  sample\n\n@AGENTS.md\n",
		"Rules\n\n- item\n    ~~~\n  sample\n\n@AGENTS.md\n",
		"- ~~~\n- @AGENTS.md",
		"> - item\n>   @AGENTS.md",
		"> - item\n>\n>   @AGENTS.md",
		"- item\n\t@AGENTS.md",
		"- <div>\n- @AGENTS.md",
		"> <div>\nSee @AGENTS.md",
		"- <div>\n  text\n\n  @AGENTS.md",
		"> <div>\n>\n> @AGENTS.md",
		// A lazy continuation ends after a blank line in the item, before a new block, and after a
		// line that starts a fence, a heading or a rule or has four columns of indent.
		"- item\n  ```sh\n  x\n\n@AGENTS.md\n",
		"- item\n\n  ```sh\n  x\n@AGENTS.md\n",
		"- item\n  ```sh\n\n  x\n@AGENTS.md\n",
		"- a\n\n  - b\n    ```\n    x\n@AGENTS.md\n",
		"- Start the app:\n  ```sh\n@AGENTS.md\n",
		"- a\n  ```sh\n  # install\n@AGENTS.md\n",
		"- a\n  ```sh\n      x\n@AGENTS.md\n",
		"- item\n  ```sh\n  x\n# H\n@AGENTS.md\n",
		"- item\n  ```sh\n  x\n---\n@AGENTS.md\n",
		"- a\n  <div>\n  x\n---\n@AGENTS.md\n",
		"- item\n  ```sh\n  x\n- @AGENTS.md\n",
		"- item\n  ```sh\n  x\n<div>\n\n@AGENTS.md\n",
		"- item\n  <pre>\n  x\nend </pre>\n@AGENTS.md\n",
	} {
		if got, err := ApplyClaude([]byte(in)); err != nil || string(got) != in {
			t.Errorf("redundant import after %q: %q, %v", in, got, err)
		}
	}
}
