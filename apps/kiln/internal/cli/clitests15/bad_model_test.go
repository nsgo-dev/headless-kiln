package clitests15

import (
	"encoding/json"
	"flag"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// badModelFlags are what a command needs beside a model and -o before it reads the model.
var badModelFlags = map[string][]string{
	"camera":      {"-preset", "isometric"},
	"collision":   {"-mode", "hull"},
	"gridfill":    {"-spacing", "1"},
	"meshextrude": {"-distance", "0.1"},
	"meshflatten": {"-axis", "y"},
	"meshformula": {"y=y+1"},
	"meshinflate": {"-amount", "0.1"},
	"vcolor":      {"-bake", "ao"},
}

// modelArg is a usage line that is one model file.
var modelArg = regexp.MustCompile(`^[<\[][^ ]*(\.glb|model)[^ ]*[>\]]$`)

// TestBadModelNamesTheCause gives every command that reads one model a missing file and a file that is no model. Each fails with what the loader says about that file, in text and in the JSON document, and never with "nothing could be built", an empty model or a file kiln wrote for itself.
func TestBadModelNamesTheCause(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("bad.glb", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	reached := map[string]bool{}
	for _, c := range cliassetgraph.Commands {
		if !modelArg.MatchString(c.Args) {
			continue
		}
		set := definedFlags(c)
		var out []string
		if f := set.Lookup("o"); f != nil {
			if name := outNameFor(c, f); name != "" {
				out = []string{"-o", name}
			}
		} else if set.Lookup("out-dir") != nil {
			out = []string{"-out-dir", "out"}
		}
		for _, tc := range []struct{ file, want string }{{"missing.glb", "no such file"}, {"bad.glb", ""}} {
			args := slices.Concat([]string{c.Name, tc.file}, out, badModelFlags[c.Name])
			code, stdout, stderr := clitest1.RunCapture(t, args...)
			if code == clicore.ExitUsage {
				continue // it needs more flags than these before it reads the model
			}
			reached[c.Name] = true
			line := "kiln " + strings.Join(args, " ")
			got := stdout + stderr
			if code == clicore.ExitOK {
				t.Errorf("%s: exit 0", line)
				continue
			}
			checkCause(t, line, got, tc.file, tc.want)
			if set.Lookup("json") == nil {
				continue
			}
			_, stdout, _ = clitest1.RunCapture(t, append(args, "-json")...)
			var doc struct {
				Error       string            `json:"error"`
				Diagnostics []diag.Diagnostic `json:"diagnostics"`
			}
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Errorf("%s -json: %v in %q", line, err, stdout)
				continue
			}
			said := doc.Error
			for _, d := range doc.Diagnostics {
				said += "\n" + d.File + ": " + d.Message + "; fix: " + d.Fix
			}
			checkCause(t, line+" -json", said, tc.file, tc.want)
		}
	}
	if len(reached) < 120 {
		t.Errorf("%d commands read the model, want the 120 or more that take one", len(reached))
	}
}

// checkCause fails the test unless said names file, or for a file that is no model its fix, and why it does not load: want, or for a file that is no model what a loader calls it.
func checkCause(t *testing.T, line, said, file, want string) {
	t.Helper()
	causes := []string{want, "cannot find the"} // the second is what Windows says
	if want == "" {
		causes = []string{"glTF", "GLB", "parse", "cannot use"}
	}
	// A command with one input need not repeat its name, but says how to get a model it can read.
	named := strings.Contains(said, file) || want == "" && strings.Contains(said, "fix:")
	why := slices.ContainsFunc(causes, func(c string) bool { return strings.Contains(strings.ReplaceAll(said, file, ""), c) })
	if !named || !why || strings.Contains(said, "nothing could be built") || strings.Contains(said, "_kiln_") {
		t.Errorf("%s: %q; want %s and why it does not load", line, said, file)
	}
}

// outNameFor is an -o of the command c takes, or "" for one that wants none of these.
func outNameFor(c *cliassemble2.Command, f *flag.Flag) string {
	if !clikit.WritesFile(f) {
		return "out"
	}
	exts := clikit.OutExtsOf(c.Kit(&cliassemble2.App{}), f)
	for _, e := range exts {
		if e != "" {
			return "out" + e
		}
	}
	return ""
}

// TestRigDiagnosticsNameTheModel rigs a mannequin of separate pieces, whose collar bones carry no vertex: every diagnostic names the model given, not the scene kiln writes around it for the time of the run.
func TestRigDiagnosticsNameTheModel(t *testing.T) {
	t.Chdir(t.TempDir())
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "mannequin", "-o", "mann.glb"); code != clicore.ExitOK {
		t.Fatalf("gen mesh mannequin: exit %d, %s", code, stderr)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "rig", "mann.glb", "-o", "rig.glb", "-json")
	var doc clicore.JSONResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK {
		t.Fatalf("rig: exit %d, %s", code, stderr)
	}
	skin := false
	for _, d := range doc.Diagnostics {
		skin = skin || d.Code == diag.CodeSkinJointUnweighted
		if d.File != "mann.glb" || d.Line != 0 {
			t.Errorf("%s names %s:%d, want mann.glb", d.Code, d.File, d.Line)
		}
	}
	if !skin {
		t.Errorf("no note of the skin check, which named the wrapper: %+v", doc.Diagnostics)
	}
}
