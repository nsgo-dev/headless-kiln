package clitests12

import (
	"flag"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// commandFlags returns the flags c defines.
func commandFlags(c *cliassemble2.Command) *flag.FlagSet {
	fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	return fs
}

// TestGuides holds each guide of -h to its command: every flag it names exists and stands in one group at most, every flag of the command has a place, and each example is a call the command's flags take.
func TestGuides(t *testing.T) {
	for name, g := range clicore.Guides {
		c := cliassetgraph.Lookup(name)
		if c == nil {
			t.Errorf("a guide for %q, which is no command", name)
			continue
		}
		fs := commandFlags(c)
		// kiln render and kiln frames share their groups, which hold what either of them has.
		twin := map[string]string{"render": "frames", "frames": "render"}[name]
		placed := map[string]string{}
		place := func(flagName, where string) {
			if fs.Lookup(flagName) == nil && (twin == "" || commandFlags(cliassetgraph.Lookup(twin)).Lookup(flagName) == nil) {
				t.Errorf("kiln %s: %s names -%s, which the command does not have", name, where, flagName)
			}
			// A usual flag that is in a group as well is listed once, as usual, and explained with the group.
			if at := placed[flagName]; at != "" && at != "Common" {
				t.Errorf("kiln %s: -%s is in %s and in %s", name, flagName, at, where)
			}
			placed[flagName] = where
		}
		for _, common := range g.Common {
			flagName, _, _ := strings.Cut(common, ": ")
			place(flagName, "Common")
		}
		for _, group := range g.Groups {
			for _, flagName := range strings.Fields(group.Flags) {
				place(flagName, group.Title)
			}
		}
		fs.VisitAll(func(f *flag.Flag) {
			if placed[f.Name] == "" {
				t.Errorf("kiln %s: the guide has no place for -%s", name, f.Name)
			}
		})
		if len(g.Examples) < 2 || len(g.Examples) > 6 || len(g.Common) < 5 || len(g.Common) > 16 {
			t.Errorf("kiln %s: the guide has %d examples and %d usual flags", name, len(g.Examples), len(g.Common))
		}
		named := false
		for _, e := range g.Examples {
			line, _, _ := strings.Cut(e, " # ")
			words := exampleWords(line)
			if len(words) < 2 || words[0] != "kiln" || cliassetgraph.Lookup(words[1]) == nil {
				t.Errorf("kiln %s: example %q runs no command", name, e)
				continue
			}
			named = named || words[1] == name
			if slices.Contains(words, "-h") {
				continue
			}
			if _, err := clikit.ParseInterspersed(commandFlags(cliassetgraph.Lookup(words[1])), slices.DeleteFunc(words[2:], func(w string) bool { return w == "-full" })); err != nil {
				t.Errorf("kiln %s: example %q: %v", name, e, err)
			}
		}
		if !named {
			t.Errorf("kiln %s: no example runs it", name)
		}
	}
}

// exampleWords splits a command line into words, with '...' and "..." as one.
func exampleWords(line string) []string {
	var words []string
	quote := rune(0)
	word, in := "", false
	for _, r := range line + " " {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word += string(r)
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ':
			if in {
				words = append(words, word)
			}
			word, in = "", false
		default:
			word += string(r)
			in = true
		}
	}
	return words
}

// TestHelpSizes holds what -h writes to what is worth reading for one job, whatever the command.
func TestHelpSizes(t *testing.T) {
	const most = 5000
	for _, c := range cliassetgraph.Commands {
		_, _, help := clitest1.RunCapture(t, c.Name, "-h")
		if len(help) > most {
			t.Errorf("kiln %s -h is %d bytes, over %d", c.Name, len(help), most)
		}
		if _, out, _ := clitest1.RunCapture(t, "help", c.Name); out != help {
			t.Errorf("kiln help %s differs from kiln %s -h", c.Name, c.Name)
		}
	}
}

// TestClipOperationHelp holds what kiln clip <operation> -h names to the flags the operation takes, so none is left out unsaid.
func TestClipOperationHelp(t *testing.T) {
	for op, flags := range clispatial.ClipFlags {
		_, _, help := clitest1.RunCapture(t, "clip", op, "-h")
		if strings.Contains(help, "Examples:") {
			t.Errorf("kiln clip %s -h is the help of every operation", op)
			continue
		}
		named := strings.Fields(help)
		for _, name := range append(slices.Clone(flags), clispatial.ClipCommon...) {
			if !slices.Contains(named, "-"+name) {
				t.Errorf("kiln clip %s -h does not name -%s", op, name)
			}
		}
	}
}

// TestFullIsEveryCommands checks that no command or generator has a -full of its own, which the one every command takes would hide.
func TestFullIsEveryCommands(t *testing.T) {
	cmds := slices.Clone(cliassetgraph.Commands)
	for _, g := range cligen.Catalog {
		cmds = append(cmds, g.Named())
	}
	for _, c := range cmds {
		if commandFlags(c).Lookup("full") != nil {
			t.Errorf("kiln %s defines -full", c.Name)
		}
	}
}

// TestSpecBrief checks what kiln spec prints of every format: its example first, no more than a short read, the names of all it leaves out, each of which kiln spec then explains, and everything with -full.
func TestSpecBrief(t *testing.T) {
	const most = 4000
	for _, name := range authoruv.Formats() {
		code, brief, stderr := clitest1.RunCapture(t, "spec", name)
		if code != clicore.ExitOK || len(brief) > most || !strings.HasPrefix(brief, "kiln "+name+": ") {
			t.Errorf("kiln spec %s: exit %d, %d bytes: %s%.200s", name, code, len(brief), stderr, brief)
		}
		_, full, _ := clitest1.RunCapture(t, "spec", name, "-full")
		if want, err := authoruv.Spec(name); err != nil || full != want {
			t.Errorf("kiln spec %s -full is not the reference (%v)", name, err)
		}
		_, others, ok := strings.Cut(brief, "Other sections: ")
		if !ok {
			continue
		}
		others, _, _ = strings.Cut(others, "\n")
		for _, section := range strings.Fields(others) {
			if code, text, stderr := clitest1.RunCapture(t, "spec", name, section); code != clicore.ExitOK || !strings.HasPrefix(text, section+": ") {
				t.Errorf("kiln spec %s %s: exit %d, %s%.200s", name, section, code, stderr, text)
			}
		}
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"scene", "lights"}, "Light: "},
		{[]string{"scene", "object"}, "Object: "},
		{[]string{"sculpt", "tube"}, " tube: points:"},
		{[]string{"sculpt", "detail"}, "Detail: "},
		{[]string{"cad", "bevel"}, " bevel: edges:"},
		{[]string{"cad", "rotDeg"}, "rotDeg:v3"},
		// A key of an object is told from a section of its name: an object's camera is no 2D Camera, and a material is no AcousticMaterial.
		{[]string{"scene", "camera"}, "Object has camera:Camera3D\nCamera3D: "},
		{[]string{"scene", "material"}, "Object, ObjectOverride have material:s\n"},
		{[]string{"scene", "tint"}, ", Object, ObjectOverride have tint:s\n"},
	} {
		if code, text, stderr := clitest1.RunCapture(t, append([]string{"spec"}, tc.args...)...); code != clicore.ExitOK || !strings.Contains(text, tc.want) || len(text) > 5000 {
			t.Errorf("kiln spec %v: exit %d, %d bytes, lacks %q: %s%.300s", tc.args, code, len(text), tc.want, stderr, text)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "spec", "scene", "zebra"); code != clicore.ExitUsage || !strings.Contains(stderr, "its sections are ") {
		t.Errorf("kiln spec scene zebra: exit %d, %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "spec", "scene", "ligth"); code != clicore.ExitUsage || !strings.Contains(stderr, "did you mean Light?") {
		t.Errorf("kiln spec scene ligth: exit %d, %s", code, stderr)
	}
	if _, list, _ := clitest1.RunCapture(t, "spec"); len(list) > 2500 {
		t.Errorf("kiln spec is %d bytes", len(list))
	} else {
		for _, name := range authoruv.Formats() {
			if !strings.Contains(list, name) {
				t.Errorf("kiln spec does not name %s", name)
			}
		}
	}
}

// TestSceneExample checks that the scene kiln spec scene starts with is sound as it stands, since agents start from it.
func TestSceneExample(t *testing.T) {
	_, brief, _ := clitest1.RunCapture(t, "spec", "scene")
	_, example, _ := strings.Cut(brief, "Example:\n")
	example, _, ok := strings.Cut(example, "\nKeys by section")
	if !ok {
		t.Fatalf("no example in %s", brief)
	}
	file := t.TempDir() + "/yard.scene.yaml"
	if err := os.WriteFile(file, []byte(example+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", file); code != clicore.ExitOK || strings.Contains(stdout+stderr, "warning") {
		t.Errorf("exit %d, %s%s", code, stdout, stderr)
	}
}
