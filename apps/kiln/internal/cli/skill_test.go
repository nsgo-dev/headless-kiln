package cli

import (
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// skillCommandSpan matches a code span in the skill that runs kiln, such as `kiln check -budget`.
var skillCommandSpan = regexp.MustCompile("`kiln ([^`]+)`")

func TestSkillPrintsSkill(t *testing.T) {
	want, err := skillText()
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCapture(t, "skill")
	if code != ExitOK || stdout != string(want) {
		t.Fatalf("kiln skill: exit %d, %d bytes of %d\nstderr: %s", code, len(stdout), len(want), stderr)
	}
	if !strings.HasPrefix(stdout, "---\nname: kiln\ndescription: ") {
		t.Errorf("the skill lacks its name and description front matter:\n%.200s", stdout)
	}
	if code, _, _ := runCapture(t, "skill", "extra"); code != ExitUsage {
		t.Errorf("kiln skill extra: exit %d, want %d", code, ExitUsage)
	}
}

// TestSkillCommands holds the skill to the command table: every kiln command and flag it names exists, and it names every step of the workflow it teaches.
func TestSkillCommands(t *testing.T) {
	text, err := skillText()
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
		c := lookup(name)
		if c == nil {
			t.Errorf("the skill names `kiln %s`, which is no command", m[1])
			continue
		}
		fs := newFlagSet(c, io.Discard)
		c.define(&app{}, fs)
		for _, w := range words[1:] {
			if flagName, ok := strings.CutPrefix(w, "-"); ok && fs.Lookup(flagName) == nil {
				t.Errorf("the skill names `kiln %s`, but kiln %s has no flag %s", m[1], name, w)
			}
		}
	}
	steps := []string{"help", "spec", "init", "sculpt", "cad", "assemble", "import", "check", "inspect", "views", "reference", "compare", "fit", "bakemaps", "rig", "clip", "retarget", "frames", "export", "turntable", "sprite"}
	for _, s := range steps {
		if !slices.Contains(named, s) {
			t.Errorf("the skill never names `kiln %s`", s)
		}
	}
}
