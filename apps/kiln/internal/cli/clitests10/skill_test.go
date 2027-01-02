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
}

// TestSkillPrintsRecipes holds kiln skill <name> to the files of the skill directory: a recipe by its name, an example file by its path under recipes/, either by its path in the skill directory too, and an error that lists what there is for any other name.
func TestSkillPrintsRecipes(t *testing.T) {
	for arg, file := range map[string]string{
		"character":                           "recipes/character.md",
		"character.md":                        "recipes/character.md",
		"recipes/character.md":                "recipes/character.md",
		"character/hero.sculpt.yaml":          "recipes/character/hero.sculpt.yaml",
		"recipes/hard-surface/radio.cad.yaml": "recipes/hard-surface/radio.cad.yaml",
		"character/hero":                      "recipes/character/hero.sculpt.yaml",
		"SKILL.md":                            "SKILL.md",
	} {
		want, err := fs.ReadFile(skills.Kiln(), file)
		if err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, "skill", arg); code != clicore.ExitOK || stdout != string(want) {
			t.Errorf("kiln skill %s: exit %d, %d bytes, want %s, %d bytes\nstderr: %s", arg, code, len(stdout), file, len(want), stderr)
		}
	}
	for arg, want := range map[string]string{"extra": "hard-surface", "character/heroine.sculpt.yaml": "character/hero.sculpt.yaml", "../skills.go": "hard-surface"} {
		if code, stdout, stderr := clitest1.RunCapture(t, "skill", arg); code != clicore.ExitUsage || stdout != "" || !strings.Contains(stderr, want) {
			t.Errorf("kiln skill %s: exit %d, stdout %q, stderr %q; want exit %d and a list with %s", arg, code, stdout, stderr, clicore.ExitUsage, want)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "skill", "character", "-install", t.TempDir()); code != clicore.ExitUsage {
		t.Errorf("kiln skill character -install: exit %d, want %d", code, clicore.ExitUsage)
	}
	// A recipe and its example come in one call, each under the file it is, and nothing comes when one of them does not exist.
	code, stdout, stderr := clitest1.RunCapture(t, "skill", "character", "character/hero")
	recipe, _ := fs.ReadFile(skills.Kiln(), "recipes/character.md")
	hero, _ := fs.ReadFile(skills.Kiln(), "recipes/character/hero.sculpt.yaml")
	if want := "==> recipes/character.md <==\n" + string(recipe) + "\n==> recipes/character/hero.sculpt.yaml <==\n" + string(hero); code != clicore.ExitOK || stdout != want {
		t.Errorf("kiln skill character character/hero: exit %d, %d bytes, want %d\nstderr: %s", code, len(stdout), len(want), stderr)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "skill", "character", "character/nobody"); code != clicore.ExitUsage || stdout != "" {
		t.Errorf("kiln skill character character/nobody: exit %d, %d bytes", code, len(stdout))
	}
}

// TestSkillStart prints what a first model needs in one call: the recipe, the example and the whole reference of its format, or the brief one of a format whose reference is long.
func TestSkillStart(t *testing.T) {
	_, cad, _ := clitest1.RunCapture(t, "spec", "cad", "-full")
	_, scene, _ := clitest1.RunCapture(t, "spec", "scene")
	recipe, _ := fs.ReadFile(skills.Kiln(), "recipes/hard-surface.md")
	lamp, _ := fs.ReadFile(skills.Kiln(), "recipes/hard-surface/lamp.cad.yaml")
	want := "==> recipes/hard-surface.md <==\n" + string(recipe) + "\n==> recipes/hard-surface/lamp.cad.yaml <==\n" + string(lamp) + "\n==> kiln spec cad <==\n" + cad
	if code, stdout, stderr := clitest1.RunCapture(t, "skill", "-start", "hard-surface/lamp"); code != clicore.ExitOK || stdout != want {
		t.Errorf("kiln skill -start hard-surface/lamp: exit %d, %d bytes, want %d\nstderr: %s", code, len(stdout), len(want), stderr)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "skill", "-start", "hard-surface/lamp", "hard-surface/radio", "scene/camp")
	if code != clicore.ExitOK || strings.Count(stdout, "==> recipes/hard-surface.md <==") != 1 || strings.Count(stdout, "==> kiln spec ") != 2 || !strings.HasSuffix(stdout, "\n==> kiln spec scene <==\n"+scene) {
		t.Errorf("kiln skill -start of three examples: exit %d, %d bytes\nstderr: %s", code, len(stdout), stderr)
	}
	// A recipe alone comes with the keys of what its examples are.
	if code, stdout, _ := clitest1.RunCapture(t, "skill", "-start", "creature"); code != clicore.ExitOK || strings.Count(stdout, "==> ") != 3 || !strings.Contains(stdout, "==> kiln spec sculpt <==") {
		t.Errorf("kiln skill -start creature: exit %d, %d bytes", code, len(stdout))
	}
	// What moves comes with the keys of a clip's poses, and every start stays within what an agent's tool hands on of one call.
	for recipe, moves := range map[string]bool{"character": true, "creature": true, "hard-surface": false} {
		files, _ := fs.Glob(skills.Kiln(), "recipes/"+recipe+"/*.sculpt.yaml")
		more, _ := fs.Glob(skills.Kiln(), "recipes/"+recipe+"/*.cad.yaml")
		for _, f := range append(files, more...) {
			code, stdout, _ := clitest1.RunCapture(t, "skill", "-start", strings.TrimPrefix(f, "recipes/"))
			if code != clicore.ExitOK || strings.Contains(stdout, "==> kiln spec tween <==") != moves || len(stdout) > 30000 {
				t.Errorf("kiln skill -start %s: exit %d, %d bytes, keys of a clip's poses wanted: %v", f, code, len(stdout), moves)
			}
		}
	}
	for _, args := range [][]string{{"-start"}, {"-start", "hard-surface/nothing"}, {"-start", "-install", "agents"}} {
		if code, stdout, _ := clitest1.RunCapture(t, append([]string{"skill"}, args...)...); code != clicore.ExitUsage || stdout != "" {
			t.Errorf("kiln skill %q: exit %d, %d bytes", args, code, len(stdout))
		}
	}
}

// TestSkillNamesExamples holds the examples in the skill's table to those there are.
func TestSkillNamesExamples(t *testing.T) {
	text, err := clirestored.SkillText()
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile("(?m)^\\| [^|]+ \\| `([a-z0-9-]+)`[^|]* \\| ([^|]+) \\|$").FindAllStringSubmatch(string(text), -1)
	if len(rows) == 0 {
		t.Fatal("the skill's table names no examples")
	}
	for _, row := range rows {
		for _, name := range strings.Split(row[2], ", ") {
			if _, err := clirestored.SkillFile(row[1] + "/" + name); err != nil {
				t.Errorf("the skill offers %s of the recipe %s: %v", name, row[1], err)
			}
		}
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
	slices.Sort(wantOut)
	if got := slices.Sorted(strings.FieldsSeq(stdout)); !slices.Equal(got, wantOut) {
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

// skillDocs reads SKILL.md and the recipes, by their path in the skill directory.
func skillDocs(t *testing.T) map[string]string {
	t.Helper()
	recipes, err := fs.Glob(skills.Kiln(), "recipes/*.md")
	if err != nil || len(recipes) == 0 {
		t.Fatalf("the skill has no recipes: %v", err)
	}
	docs := map[string]string{}
	for _, p := range append(recipes, "SKILL.md") {
		data, err := fs.ReadFile(skills.Kiln(), p)
		if err != nil {
			t.Fatal(err)
		}
		docs[p] = string(data)
	}
	return docs
}

// fencedBlock matches a fenced code block, its language and its body.
var fencedBlock = regexp.MustCompile("(?ms)^```(\\w*)\n(.*?)^```$")

// TestSkillCommands holds the prose of the skill and its recipes to the command table: every kiln command and flag in a code span exists, and together they name every step of the workflow. TestSkillRecipeCommands checks their code blocks.
func TestSkillCommands(t *testing.T) {
	var named []string
	for doc, text := range skillDocs(t) {
		prose := fencedBlock.ReplaceAllString(text, "")
		for _, m := range skillCommandSpan.FindAllStringSubmatch(prose, -1) {
			for _, args := range shellCommands(t, "kiln "+m[1]) {
				named = append(named, args[0])
				checkSkillCommand(t, doc, args, true)
			}
		}
		// A flag named on its own, such as `-json`, must belong to some command.
		for _, m := range skillFlagSpan.FindAllStringSubmatch(prose, -1) {
			if !slices.ContainsFunc(cliassetgraph.Commands, func(c *cliassemble2.Command) bool { return flagsOf(c).Lookup(m[1]) != nil }) &&
				!slices.ContainsFunc(cligen.Catalog, func(g cligen.Generator) bool { return flagsOf(g.Named()).Lookup(m[1]) != nil }) {
				t.Errorf("%s names `-%s`, which no command has", doc, m[1])
			}
		}
	}
	for doc, text := range skillDocs(t) {
		for _, m := range fencedBlock.FindAllStringSubmatch(text, -1) {
			if m[1] != "sh" {
				t.Errorf("%s has a %q code block; keep YAML and scripts as example files, which an agent copies without retyping them", doc, m[1])
				continue
			}
			for _, args := range shellCommands(t, m[2]) {
				named = append(named, args[0])
			}
		}
	}
	steps := []string{"help", "spec", "sculpt", "cad", "check", "inspect", "views", "render", "reference", "compare", "fit", "bakemaps", "project", "rig", "clip", "retarget", "frames", "export", "convert", "texture", "turntable", "sprite"}
	for _, s := range steps {
		if !slices.Contains(named, s) {
			t.Errorf("the skill never names `kiln %s`", s)
		}
	}
}

// skillKeyFormats is the authoring format whose keys each document of the skill names in its code spans.
var skillKeyFormats = map[string]string{
	"SKILL.md":                "sculpt",
	"recipes/character.md":    "sculpt",
	"recipes/creature.md":     "sculpt",
	"recipes/hard-surface.md": "cad",
	"recipes/texture-2d.md":   "texture",
}

// plainValue matches a value of a YAML key that is a single word or number.
var plainValue = regexp.MustCompile(`^[\w.+-]+$`)

// TestSkillKeys holds the YAML keys the skill names in code spans, such as `surface: separate`, to the format they are for: each is a key of some object of that format, and a value it shows is one that key takes.
func TestSkillKeys(t *testing.T) {
	docs := skillDocs(t)
	for doc, name := range skillKeyFormats {
		format, err := clibakemaps.KilnFormat(name)
		if err != nil {
			t.Fatal(err)
		}
		objects := format.Objects()
		spans := skillKeySpan.FindAllStringSubmatch(fencedBlock.ReplaceAllString(docs[doc], ""), -1)
		if len(spans) == 0 {
			t.Errorf("%s names no key of kiln spec %s", doc, name)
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
				t.Errorf("%s names %s, but no object of kiln spec %s has the key %s", doc, m[0], name, key)
				continue
			}
			if plainValue.MatchString(value) && !slices.ContainsFunc(fields, func(f *formspec.Field) bool { return takesValue(f.Type, value) }) {
				t.Errorf("%s names %s, but %s takes no %s", doc, m[0], key, value)
			}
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
