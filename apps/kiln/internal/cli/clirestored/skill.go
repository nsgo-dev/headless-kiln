package clirestored

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// SkillCommand prints the agent skill Kiln ships, so an agent that has only the kiln command can learn its workflow, or installs it where agents load skills from.
var SkillCommand = &cliassemble2.Command{
	Name:    "skill",
	Args:    "[recipe | recipe/file]...",
	Summary: "Print the agent skill that teaches the Kiln workflow: SKILL.md, which names a recipe for each kind of task, or with an argument such as character that recipe, or with character/hero.sculpt.yaml one of its example files, to redirect into a file and change, or several of them in one go, each under its name; -start hard-surface/lamp prints all that a first model needs, the recipe, that example and the keys of its format; -install writes the whole skill where Claude Code, Codex and other agents load skills from",
	Define:  defineSkill,
}

// skillName is the name of the kiln skill's directory in a skills directory, as its SKILL.md front matter names it.
const skillName = "kiln"

func defineSkill(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	install := fs.String("install", "", "install the skill as a directory named kiln in each of the comma-separated skills `dirs`, replacing the copy an earlier kiln installed, and print the files it wrote: claude (Claude Code, $CLAUDE_CONFIG_DIR/skills or ~/.claude/skills), codex (Codex, $CODEX_HOME/skills or ~/.codex/skills), agents (~/.agents/skills) or a directory path (./claude for a directory named like a target); re-run it after upgrading kiln")
	start := fs.Bool("start", false, "print all that a first model needs in one go, for each recipe/example: the recipe, the example and the keys of the example's file format, with those of a clip's poses for what moves; for a recipe alone, the recipe and the keys of the format its examples have")
	return func(args []string) error {
		if *install != "" && len(args) != 0 {
			return clicore.Usagef("-install installs the whole skill; leave out %s", args[0])
		}
		if *start {
			if *install != "" {
				return clicore.Usagef("-start and -install cannot be used together")
			}
			if len(args) == 0 {
				return clicore.Usagef("-start needs a recipe and its example, such as kiln skill -start hard-surface/lamp; kiln skill lists them")
			}
			text, err := skillStart(args)
			if err != nil {
				return err
			}
			_, err = a.Stdout.Write(text)
			return err
		}
		if *install == "" {
			if len(args) == 0 {
				args = []string{""}
			}
			var out bytes.Buffer
			for i, name := range args {
				data, err := SkillFile(name)
				if err != nil {
					return err
				}
				if len(args) > 1 {
					name, _ = skillPath(name)
					if i > 0 {
						out.WriteByte('\n')
					}
					fmt.Fprintf(&out, "==> %s <==\n", name)
				}
				out.Write(data)
			}
			_, err := a.Stdout.Write(out.Bytes())
			return err
		}
		dirs, err := SkillDirs(*install)
		if err != nil {
			return err
		}
		for _, dir := range dirs {
			written, err := InstallSkill(dir)
			if err != nil {
				return err
			}
			for _, p := range written {
				fmt.Fprintln(a.Stdout, p)
			}
		}
		return nil
	}
}

// startSpec is how long the whole reference of a format may be for skillStart to print it; of a longer one it prints the summary that kiln spec does.
const startSpec = 12000

// skillStart is the recipe of each of names, the example it names and the keys of that example's format, each once and under its name.
func skillStart(names []string) ([]byte, error) {
	var out bytes.Buffer
	seen := map[string]bool{}
	section := func(name string, text []byte) {
		if seen[name] {
			return
		}
		if seen[name] = true; out.Len() > 0 {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "==> %s <==\n", name)
		out.Write(text)
	}
	var formats []string
	moves := false
	for _, name := range names {
		p, err := skillPath(name)
		if err != nil {
			return nil, err
		}
		recipe, example := p, p
		if dir := path.Dir(strings.TrimPrefix(p, "recipes/")); dir != "." {
			recipe = "recipes/" + dir + ".md"
		} else if files, _ := fs.Glob(skills.Kiln(), strings.TrimSuffix(p, ".md")+"/*.yaml"); len(files) > 0 {
			example = files[0]
		}
		for _, f := range []string{recipe, p} {
			text, err := fs.ReadFile(skills.Kiln(), f)
			if err != nil {
				return nil, err
			}
			section(f, text)
			// A recipe that has clips made of poses needs the keys of those too.
			if f == recipe && bytes.Contains(text, []byte(".tween.yaml")) {
				moves = true
			}
		}
		for _, format := range clibakemaps.FormatNames {
			if strings.HasSuffix(example, "."+format+".yaml") && !slices.Contains(formats, format) {
				formats = append(formats, format)
			}
		}
	}
	if moves && !slices.Contains(formats, "tween") {
		formats = append(formats, "tween")
	}
	for _, format := range formats {
		text, err := clibakemaps.FormatSpec(format)
		if err == nil && len(text) > startSpec {
			text, err = clibakemaps.FormatSections(format, nil)
		}
		if err != nil {
			return nil, err
		}
		section("kiln spec "+format, []byte(text))
	}
	return out.Bytes(), nil
}

// SkillText is the kiln skill's SKILL.md.
func SkillText() ([]byte, error) {
	return SkillFile("")
}

// SkillFile is the file of the kiln skill that kiln skill prints for name: SKILL.md for none, the recipe recipes/<name>.md, or an example file by its path under recipes/, with or without its extensions. The path in the skill directory works as well.
func SkillFile(name string) ([]byte, error) {
	p, err := skillPath(name)
	if err != nil {
		return nil, err
	}
	return fs.ReadFile(skills.Kiln(), p)
}

// skillPath is the path in the skill directory of the file SkillFile returns.
func skillPath(name string) (string, error) {
	if name == "" {
		name = "SKILL.md"
	}
	skill := skills.Kiln()
	clean := path.Clean(filepath.ToSlash(name))
	for _, p := range []string{path.Join("recipes", clean+".md"), path.Join("recipes", clean), clean} {
		if info, err := fs.Stat(skill, p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	hits, _ := fs.Glob(skill, "recipes/"+clean+".*")
	if len(hits) > 1 {
		// Beside the script that makes its parts and the clip that moves it, the file of the thing itself is meant.
		hits = slices.DeleteFunc(hits, func(p string) bool { return path.Ext(p) != ".yaml" || strings.HasSuffix(p, ".tween.yaml") })
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	recipes, err := fs.Glob(skill, "recipes/*.md")
	if err != nil {
		return "", err
	}
	// A name in a known recipe is most likely a mistyped example file, so list that recipe's files.
	dir, _, _ := strings.Cut(strings.TrimPrefix(clean, "recipes/"), "/")
	if files, _ := fs.Glob(skill, "recipes/"+dir+"/*"); len(files) > 0 {
		return "", clicore.Usagef("skill %s: no such file; the recipe %s has %s", name, dir, strings.ReplaceAll(strings.Join(files, ", "), "recipes/", ""))
	}
	for i, r := range recipes {
		recipes[i] = strings.TrimSuffix(path.Base(r), ".md")
	}
	return "", clicore.Usagef("skill %s: no such recipe; want one of %s", name, strings.Join(recipes, ", "))
}

// SkillDirs resolves the -install list to skills directories, without duplicates: a well-known target to the directory its agent loads personal skills from, anything else to itself as a path.
func SkillDirs(list string) ([]string, error) {
	var dirs []string
	seen := map[string]bool{}
	for _, t := range strings.Split(list, ",") {
		t = strings.TrimSpace(t)
		if t == "" {
			return nil, clicore.Usagef("-install %q: empty skills directory in the list", list)
		}
		dir, err := skillDir(t)
		if err != nil {
			return nil, err
		}
		if dir = filepath.Clean(dir); !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	return dirs, nil
}

// skillDir is the skills directory target names. Claude Code and Codex move their configuration, skills included, to $CLAUDE_CONFIG_DIR and $CODEX_HOME when those are set.
func skillDir(target string) (string, error) {
	var env, home string
	switch target {
	case "claude":
		env, home = "CLAUDE_CONFIG_DIR", ".claude"
	case "codex":
		env, home = "CODEX_HOME", ".codex"
	case "agents":
		home = ".agents"
	default:
		return expandHome(target)
	}
	if env != "" {
		if d := os.Getenv(env); d != "" {
			return filepath.Join(d, "skills"), nil
		}
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("-install %s: %w", target, err)
	}
	return filepath.Join(h, home, "skills"), nil
}

// expandHome expands a leading ~ in a skills directory path against the home directory. The shell leaves ~ alone after the first entry of a comma-separated list and in -install=~/dir, so without this a path the user meant in their home directory would land in a literal ~ directory under the current one. A ~user path is refused, since only the current user's home directory is known.
func expandHome(target string) (string, error) {
	if !strings.HasPrefix(target, "~") {
		return target, nil
	}
	rest := target[1:]
	if rest != "" && rest[0] != '/' && rest[0] != filepath.Separator {
		return "", clicore.Usagef("-install %q: only ~ for your own home directory is expanded; write the full path", target)
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("-install %s: %w", target, err)
	}
	return filepath.Join(h, rest), nil
}

// InstallSkill writes the kiln skill as the directory kiln in the skills directory dir, creating dir if it is missing, and returns the paths of the files it wrote. An existing kiln entry is replaced as a whole, so files an earlier version shipped do not linger, but only when it is a kiln skill, so a mistyped directory never loses an unrelated kiln directory; a symbolic link is replaced itself, never what it points to.
func InstallSkill(dir string) ([]string, error) {
	dst := filepath.Join(dir, skillName)
	if err := checkReplaceable(dst); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// Stage the new copy one level down in a hidden directory beside the old one, on the same volume so both moves are renames, and never as a skills/<name>/SKILL.md an agent would load as a second kiln skill. The old copy moves into the staging directory before the new one moves into place, and moves back if that fails, so a failed install never leaves the kiln entry half deleted, and the old copy is only deleted, with the staging directory, once the new one is in place or the old one is back.
	tmp, err := os.MkdirTemp(dir, ".kiln-skill-")
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmp)
		}
	}()
	staged, old := filepath.Join(tmp, "new"), filepath.Join(tmp, "old")
	if err := os.Mkdir(staged, 0o755); err != nil {
		return nil, err
	}
	src := skills.Kiln()
	if err := os.CopyFS(staged, src); err != nil {
		return nil, fmt.Errorf("install the kiln skill in %s: %w", dir, err)
	}
	_, err = os.Lstat(dst)
	replace := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if replace {
		if err := os.Rename(dst, old); err != nil {
			return nil, fmt.Errorf("install the kiln skill in %s: move the earlier copy aside: %w", dir, err)
		}
	}
	if err := os.Rename(staged, dst); err != nil {
		if replace {
			if rerr := os.Rename(old, dst); rerr != nil {
				keep = true
				return nil, fmt.Errorf("install the kiln skill in %s: %w; the earlier copy is left in %s: %w", dir, err, old, rerr)
			}
		}
		return nil, fmt.Errorf("install the kiln skill in %s: %w", dir, err)
	}
	var written []string
	err = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			written = append(written, filepath.Join(dst, filepath.FromSlash(p)))
		}
		return err
	})
	return written, err
}

// checkReplaceable reports why dst, the kiln entry of a skills directory, may not be replaced: anything there but a directory whose SKILL.md front matter names the kiln skill.
func checkReplaceable(dst string) error {
	if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	refuse := fmt.Errorf("%s exists and is not a kiln skill; move it away or install in another skills directory", dst)
	data, err := os.ReadFile(filepath.Join(dst, "SKILL.md"))
	if err != nil {
		return refuse
	}
	var front struct {
		Name string `yaml:"name"`
	}
	head, ok := bytes.CutPrefix(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("---\n"))
	if !ok {
		return refuse
	}
	if end := bytes.Index(head, []byte("\n---")); end < 0 || yaml.Unmarshal(head[:end], &front) != nil || front.Name != skillName {
		return refuse
	}
	return nil
}
