package clitests10

import (
	"errors"
	"flag"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// skillCommandSpan matches a code span in the skill that runs kiln, such as `kiln check -budget`.
var skillCommandSpan = regexp.MustCompile("`kiln ([^`]+)`")

// skillFlagSpan matches a code span in the skill that is a flag alone, such as `-json`.
var skillFlagSpan = regexp.MustCompile("`-([a-z][a-z0-9-]*)`")

// skillKeySpan matches a code span in the skill that is a YAML key, alone or with a value, such as `detail:` or `sharp: true`.
var skillKeySpan = regexp.MustCompile("`([a-z][A-Za-z]*):(?: ([^`]+))?`")

// flagsOf returns c's flags.
func flagsOf(c *cliassemble2.Command) *flag.FlagSet {
	fs := cliassemble2.NewFlagSet(c, io.Discard)
	c.Define(&cliassemble2.App{}, fs)
	return fs
}

func TestSkillPrintsSkill(t *testing.T) {
	want, err := clirestored.SkillText()
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "skill")
	if code != clicore.ExitOK || stdout != string(want) {
		t.Fatalf("kiln skill: exit %d, %d bytes of %d\nstderr: %s", code, len(stdout), len(want), stderr)
	}
	if !strings.HasPrefix(stdout, "---\nname: kiln\ndescription: ") {
		t.Errorf("the skill lacks its name and description front matter:\n%.200s", stdout)
	}
	if code, _, _ := clitest1.RunCapture(t, "skill", "extra"); code != clicore.ExitUsage {
		t.Errorf("kiln skill extra: exit %d, want %d", code, clicore.ExitUsage)
	}
}

// installedSkill reads the files under dir as slash-separated paths relative to it.
func installedSkill(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestSkillInstall holds kiln skill -install to writing exactly the files kiln skill ships, SKILL.md the same bytes kiln skill prints, for Claude Code and Codex in one command, and to refreshing an earlier copy without touching anything that is not one.
func TestSkillInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")

	want := map[string]string{}
	err := fs.WalkDir(skills.Kiln(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(skills.Kiln(), p)
		want[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, printed, _ := clitest1.RunCapture(t, "skill")
	if want["SKILL.md"] != printed {
		t.Fatalf("the embedded SKILL.md differs from what kiln skill prints")
	}

	claude := filepath.Join(home, ".claude", "skills", "kiln")
	codex := filepath.Join(home, ".codex", "skills", "kiln")
	code, stdout, stderr := clitest1.RunCapture(t, "skill", "-install", "claude,codex,claude")
	if code != clicore.ExitOK {
		t.Fatalf("kiln skill -install claude,codex: exit %d\nstderr: %s", code, stderr)
	}
	var wantOut []string
	for _, dir := range []string{claude, codex} {
		if got := installedSkill(t, dir); !maps.Equal(got, want) {
			t.Errorf("%s holds %v, want the files kiln skill ships, %v", dir, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
		for _, p := range slices.Sorted(maps.Keys(want)) {
			wantOut = append(wantOut, filepath.Join(dir, filepath.FromSlash(p)))
		}
	}
	if got := strings.Fields(stdout); !slices.Equal(got, wantOut) {
		t.Errorf("kiln skill -install printed %q, want the files it wrote, %q", got, wantOut)
	}

	// A refresh replaces the whole directory, so a file an earlier version shipped goes too.
	stale := filepath.Join(claude, "references", "old.md")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claude, "SKILL.md"), []byte("---\r\nname: kiln\r\ndescription: an older kiln\r\n---\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := clitest1.RunCapture(t, "skill", "-install", "claude"); code != clicore.ExitOK {
		t.Fatalf("refreshing the Claude Code copy: exit %d\nstderr: %s", code, stderr)
	}
	if got := installedSkill(t, claude); !maps.Equal(got, want) {
		t.Errorf("after a refresh %s holds %v, want only the files kiln skill ships", claude, slices.Sorted(maps.Keys(got)))
	}
	// The refresh stages the new copy and moves the old one aside in the skills directory, and leaves neither behind.
	entries, err := os.ReadDir(filepath.Dir(claude))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "kiln" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("after a refresh %s holds %q, want only kiln", filepath.Dir(claude), names)
	}

	// The agents' environment variables move their skills directories, and a path installs where it says.
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude-config"))
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex-home"))
	custom := filepath.Join(home, "custom")
	if code, _, stderr := clitest1.RunCapture(t, "skill", "-install", "claude,codex,agents,"+custom); code != clicore.ExitOK {
		t.Fatalf("kiln skill -install claude,codex,agents,<dir>: exit %d\nstderr: %s", code, stderr)
	}
	for _, dir := range []string{filepath.Join(home, "claude-config", "skills", "kiln"), filepath.Join(home, "codex-home", "skills", "kiln"), filepath.Join(home, ".agents", "skills", "kiln"), filepath.Join(custom, "kiln")} {
		if got := installedSkill(t, dir); !maps.Equal(got, want) {
			t.Errorf("%s holds %v, want the files kiln skill ships", dir, slices.Sorted(maps.Keys(got)))
		}
	}

	// A kiln entry that is not a kiln skill, such as a clone of Kiln itself, is never replaced.
	for name, setup := range map[string]func(dst string) error{
		"directory": func(dst string) error {
			return os.WriteFile(filepath.Join(dst, "go.mod"), []byte("module kiln\n"), 0o644)
		},
		"other skill": func(dst string) error {
			return os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("---\nname: kiln-notes\n---\n"), 0o644)
		},
	} {
		parent := filepath.Join(home, strings.ReplaceAll(name, " ", "-"))
		dst := filepath.Join(parent, "kiln")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := setup(dst); err != nil {
			t.Fatal(err)
		}
		before := installedSkill(t, dst)
		code, _, stderr := clitest1.RunCapture(t, "skill", "-install", parent)
		if code != clicore.ExitFailed || !strings.Contains(stderr, "is not a kiln skill") {
			t.Errorf("installing over a %s: exit %d, stderr %q; want a refusal", name, code, stderr)
		}
		if got := installedSkill(t, dst); !maps.Equal(got, before) {
			t.Errorf("installing over a %s changed it to %v", name, slices.Sorted(maps.Keys(got)))
		}
	}

	// A symbolic link to an earlier copy is replaced itself; what it points to is left alone.
	if runtime.GOOS != "windows" {
		linked := filepath.Join(home, "linked")
		target := filepath.Join(home, "checkout", "kiln")
		if err := os.MkdirAll(linked, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		old := "---\nname: kiln\n---\nmy edits\n"
		if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(linked, "kiln")); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := clitest1.RunCapture(t, "skill", "-install", linked); code != clicore.ExitOK {
			t.Fatalf("installing over a symbolic link: exit %d\nstderr: %s", code, stderr)
		}
		if got := installedSkill(t, target); !maps.Equal(got, map[string]string{"SKILL.md": old}) {
			t.Errorf("installing over a symbolic link changed what it points to: %v", slices.Sorted(maps.Keys(got)))
		}
		if got := installedSkill(t, filepath.Join(linked, "kiln")); !maps.Equal(got, want) {
			t.Errorf("installing over a symbolic link left %v", slices.Sorted(maps.Keys(got)))
		}
	}

	// A ~ the shell left alone, as it does after the first entry of the list, means the home directory, never a directory named ~ under the current one.
	cwd := t.TempDir()
	t.Chdir(cwd)
	if code, stdout, stderr := clitest1.RunCapture(t, "skill", "-install", "claude,~/tilde"); code != clicore.ExitOK {
		t.Fatalf("kiln skill -install claude,~/tilde: exit %d\nstderr: %s", code, stderr)
	} else if path := filepath.Join(home, "tilde", "kiln", "SKILL.md"); !strings.Contains(stdout, path) {
		t.Errorf("kiln skill -install claude,~/tilde printed %q, want %s among the files", stdout, path)
	}
	if got := installedSkill(t, filepath.Join(home, "tilde", "kiln")); !maps.Equal(got, want) {
		t.Errorf("~/tilde/kiln holds %v, want the files kiln skill ships", slices.Sorted(maps.Keys(got)))
	}
	if _, err := os.Lstat(filepath.Join(cwd, "~")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("kiln skill -install claude,~/tilde created a ~ directory under the current one (err %v)", err)
	}

	for _, list := range []string{"claude,", ",", "claude,~someone/skills"} {
		if code, _, _ := clitest1.RunCapture(t, "skill", "-install", list); code != clicore.ExitUsage {
			t.Errorf("kiln skill -install %q: exit %d, want %d", list, code, clicore.ExitUsage)
		}
	}
}

// TestSkillCommands holds the skill to the command table: every kiln command and flag it names exists, and it names every step of the workflow it teaches.
func TestSkillCommands(t *testing.T) {
	text, err := clirestored.SkillText()
	if err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, m := range skillCommandSpan.FindAllStringSubmatch(string(text), -1) {
		words := strings.Fields(m[1])
		name := words[0]
		named = append(named, name)
		if name == "help" || strings.HasPrefix(name, "<") {
			continue
		}
		c := cliassetgraph.Lookup(name)
		if name == "gen" && len(words) > 1 && cligen.IsFamily(words[1]) {
			// kiln gen <family> <kind> names a generator, whose flags follow its kind.
			if len(words) < 3 || strings.HasPrefix(words[2], "<") {
				continue
			}
			g, _, err := cligen.Resolve(words[1:])
			if err != nil {
				t.Errorf("the skill names `kiln %s`: %v", m[1], err)
				continue
			}
			c, words = g.Named(), append([]string{g.Name()}, words[3:]...)
		}
		if c == nil {
			t.Errorf("the skill names `kiln %s`, which is no command", m[1])
			continue
		}
		if name == "spec" && len(words) > 1 && !strings.HasPrefix(words[1], "<") {
			if _, err := clibakemaps.FormatSpec(words[1]); err != nil {
				t.Errorf("the skill names `kiln %s`, but %s is no format: %v", m[1], words[1], err)
			}
		}
		fs := flagsOf(c)
		for i, w := range words[1:] {
			flagName, ok := strings.CutPrefix(w, "-")
			if !ok {
				continue
			}
			f := fs.Lookup(flagName)
			if f == nil {
				t.Errorf("the skill names `kiln %s`, but kiln %s has no flag %s", m[1], name, w)
				continue
			}
			// A flag taking a value must be shown with one, or the flag package takes the next argument, such as the file, as its value.
			if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
				continue
			}
			if rest := words[2+i:]; len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
				t.Errorf("the skill names `kiln %s`, but its flag %s takes a value it does not show", m[1], w)
			}
		}
	}
	// A flag named on its own, such as `-json`, must belong to some command.
	for _, m := range skillFlagSpan.FindAllStringSubmatch(string(text), -1) {
		if !slices.ContainsFunc(cliassetgraph.Commands, func(c *cliassemble2.Command) bool { return flagsOf(c).Lookup(m[1]) != nil }) &&
			!slices.ContainsFunc(cligen.Catalog, func(g cligen.Generator) bool { return flagsOf(g.Named()).Lookup(m[1]) != nil }) {
			t.Errorf("the skill names `-%s`, which no command has", m[1])
		}
	}
	steps := []string{"help", "spec", "init", "sculpt", "cad", "assemble", "import", "check", "inspect", "views", "reference", "compare", "fit", "bakemaps", "project", "rig", "clip", "retarget", "frames", "export", "turntable", "sprite"}
	for _, s := range steps {
		if !slices.Contains(named, s) {
			t.Errorf("the skill never names `kiln %s`", s)
		}
	}
}

// TestSkillSculptKeys holds the skill's Sculpt quality section to the *.sculpt.yaml format kiln spec sculpt describes: every key it names, such as `surface: separate`, is a key of some object of the format, and a value it shows is one that key takes. TestSkillCommands checks the section's commands and flags.
func TestSkillSculptKeys(t *testing.T) {
	text, err := clirestored.SkillText()
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(text), "\n## Sculpt quality\n")
	if !ok {
		t.Fatal("the skill has no Sculpt quality section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	format, err := clibakemaps.KilnFormat("sculpt")
	if err != nil {
		t.Fatal(err)
	}
	objects := format.Objects()
	spans := skillKeySpan.FindAllStringSubmatch(section, -1)
	if len(spans) == 0 {
		t.Fatal("the skill's Sculpt quality section names no sculpt key")
	}
	for _, m := range spans {
		key, value := m[1], m[2]
		var fields []*formspec.Field
		for _, o := range objects {
			if f, ok := o.Field(key); ok {
				fields = append(fields, f)
			}
		}
		if len(fields) == 0 {
			t.Errorf("the skill names `%s`, but no object of kiln spec sculpt has the key %s", strings.Trim(m[0], "`"), key)
			continue
		}
		if value != "" && !slices.ContainsFunc(fields, func(f *formspec.Field) bool { return takesValue(f.Type, value) }) {
			t.Errorf("the skill names `%s`, but %s takes no %s", strings.Trim(m[0], "`"), key, value)
		}
	}
}

// takesValue reports whether a key of type typ takes the scalar v as the skill writes it.
func takesValue(typ *formspec.Type, v string) bool {
	switch typ.Kind {
	case formspec.KString:
		return len(typ.Enum) == 0 || slices.Contains(typ.Enum, v)
	case formspec.KBool:
		return v == "true" || v == "false"
	case formspec.KInteger:
		_, err := strconv.Atoi(v)
		return err == nil
	case formspec.KNumber, formspec.KExpr:
		_, err := strconv.ParseFloat(v, 64)
		return err == nil
	case formspec.KAnyOf:
		return slices.ContainsFunc(typ.Alts, func(a *formspec.Type) bool { return takesValue(a, v) })
	}
	return false
}
