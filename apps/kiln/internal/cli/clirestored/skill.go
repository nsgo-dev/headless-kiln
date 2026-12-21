package clirestored

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// skillCommand prints the agent skill Kiln ships, so an agent that has only the kiln command can learn its workflow, or installs it where agents load skills from.
var SkillCommand = &cliassemble2.Command{
	Name:    "skill",
	Summary: "Print the agent skill (SKILL.md) that teaches the Kiln workflow end to end: author or import, check, review, match concept pictures, bake, rig, animate, export and present; -install writes it where Claude Code, Codex and other agents load skills from",
	Define:  defineSkill,
}

// skillName is the name of the kiln skill's directory in a skills directory, as its SKILL.md front matter names it.
const skillName = "kiln"

func defineSkill(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	install := fs.String("install", "", "install the skill as a directory named kiln in each of the comma-separated skills `dirs`, replacing the copy an earlier kiln installed, and print the files it wrote: claude (Claude Code, $CLAUDE_CONFIG_DIR/skills or ~/.claude/skills), codex (Codex, $CODEX_HOME/skills or ~/.codex/skills), agents (~/.agents/skills) or a directory path (./claude for a directory named like a target); re-run it after upgrading kiln")
	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("skill takes no arguments, got %d", len(args))
		}
		if *install == "" {
			data, err := SkillText()
			if err != nil {
				return err
			}
			_, err = a.Stdout.Write(data)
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

// skillText is the kiln skill's SKILL.md.
func SkillText() ([]byte, error) {
	return fs.ReadFile(skills.Kiln(), "SKILL.md")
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
		return target, nil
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

// InstallSkill writes the kiln skill as the directory kiln in the skills directory dir, creating dir if it is missing, and returns the paths of the files it wrote. An existing kiln entry is replaced as a whole, so files an earlier version shipped do not linger, but only when it is a kiln skill, so a mistyped directory never loses an unrelated kiln directory; a symbolic link is replaced itself, never what it points to.
func InstallSkill(dir string) ([]string, error) {
	dst := filepath.Join(dir, skillName)
	if err := checkReplaceable(dst); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// Build the new copy beside the old one, so a failed write leaves the old copy in place and agents only briefly see no skill while the old copy is removed and the new one renamed into place.
	tmp, err := os.MkdirTemp(dir, ".kiln-skill-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := os.Chmod(tmp, 0o755); err != nil {
		return nil, err
	}
	src := skills.Kiln()
	if err := os.CopyFS(tmp, src); err != nil {
		return nil, fmt.Errorf("install the kiln skill in %s: %w", dir, err)
	}
	if err := os.RemoveAll(dst); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dst); err != nil {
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
