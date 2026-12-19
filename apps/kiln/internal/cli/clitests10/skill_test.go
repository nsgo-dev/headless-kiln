package clitests10

import (
	"flag"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// skillCommandSpan matches a code span in the skill that runs kiln, such as `kiln check -budget`.
var skillCommandSpan = regexp.MustCompile("`kiln ([^`]+)`")

// skillFlagSpan matches a code span in the skill that is a flag alone, such as `-json`.
var skillFlagSpan = regexp.MustCompile("`-([a-z][a-z0-9-]*)`")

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
		if !slices.ContainsFunc(cliassetgraph.Commands, func(c *cliassemble2.Command) bool { return flagsOf(c).Lookup(m[1]) != nil }) {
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
