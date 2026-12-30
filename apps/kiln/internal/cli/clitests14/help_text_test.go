package clitests14

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestHelpSaysWhichCommand holds the help of commands a reader has to choose between, or whose values or input files only an error used to name, to saying so.
func TestHelpSaysWhichCommand(t *testing.T) {
	shading := []string{"face-orientation", "weights", "texel-density", "overdraw"}
	for _, c := range []struct {
		command string
		want    []string
	}{
		{"mesh", []string{"visemes (", "arkit (", "vrm (VRM's 17 expressions", "body ("}},
		{"render", shading},
		{"sprite", shading},
		{"views", shading},
		{"turntable", shading},
		{"tileset", []string{"files named center, edge, outer and inner", "the north (-Z)", "edge has its border along the north side", "outer has the convex corner with borders along north and east", "inner has the concave notch at the north-east corner"}},
		{"texheightbake", []string{"kiln texheight2normal, texao or texcurvature"}},
		{"texheight2normal", []string{"kiln texheightbake"}},
		{"texao", []string{"kiln texheightbake"}},
		{"texcurvature", []string{"kiln texheightbake"}},
		{"texhist", []string{"kiln texlevels"}},
		{"texlevels", []string{"kiln texhist"}},
		{"convert", []string{"kiln export"}},
		{"export", []string{"kiln convert"}},
		{"schema", []string{"any YAML format kiln reads"}},
		{"gen kit gym", []string{"kiln gen kit boxing"}},
		{"gen kit boxing", []string{"kiln gen kit gym"}},
		{"gen kit dock", []string{"kiln gen kit marina", "kiln gen kit boathouse"}},
		{"gen kit marina", []string{"kiln gen kit dock", "kiln gen kit boathouse"}},
		{"gen kit boathouse", []string{"kiln gen kit dock", "kiln gen kit marina"}},
		{"gen kit distillery", []string{"kiln gen kit winery"}},
		{"gen kit winery", []string{"kiln gen kit distillery"}},
	} {
		_, stdout, stderr := clitest1.RunCapture(t, append(strings.Fields(c.command), "-h", "-full")...)
		for _, want := range c.want {
			if !strings.Contains(stdout+stderr, want) {
				t.Errorf("kiln %s -h -full does not say %q", c.command, want)
			}
		}
	}
	if !strings.Contains(clibakemaps.McpInstructions, "kiln://spec/ resources list") {
		t.Errorf("the MCP server's instructions name some formats without saying where the rest are: %q", clibakemaps.McpInstructions)
	}
}

// TestErrorsSayWhatToRun checks the errors that send a reader on: kiln convert to the command that writes other formats, and kiln tileset to how the missing piece faces.
func TestErrorsSayWhatToRun(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"convert", "a.fbx", "-o", filepath.Join(dir, "a.obj")}, "kiln export writes a model as .obj"},
		{[]string{"tileset", dir}, "add center.glb (or .gltf, .cad.yaml, .sculpt.yaml, .obj, .stl), which has no border"},
	} {
		code, _, stderr := clitest1.RunCapture(t, c.args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("kiln %s: exit %d, %q; want exit %d and %q", strings.Join(c.args, " "), code, stderr, clicore.ExitUsage, c.want)
		}
	}
}

// guideLines returns the example lines of the authoring guide that start with prefix.
func guideLines(t *testing.T, prefix string) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash("../../../../docs/public/en/authoring.md"))
	if err != nil {
		t.Fatal(err)
	}
	var lines [][]string
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, prefix) {
			lines = append(lines, strings.Fields(line)[1:])
		}
	}
	return lines
}

// TestGuideBulletExamplesRun runs the kiln bullets examples of the authoring guide one after another, as a reader does: each reads what the first wrote.
func TestGuideBulletExamplesRun(t *testing.T) {
	lines := guideLines(t, "kiln bullets ")
	if len(lines) < 3 {
		t.Fatalf("the guide has %d kiln bullets examples, want 3 or more", len(lines))
	}
	t.Chdir(t.TempDir())
	for _, args := range lines {
		if code, _, stderr := clitest1.RunCapture(t, args...); code == clicore.ExitUsage {
			t.Errorf("kiln %s: exit %d: %s", strings.Join(args, " "), code, stderr)
		}
	}
}

// TestGuideGripExamplesKeepTheInput holds the kiln grip examples of the authoring guide to a -glb other than their input, which grip refuses to replace.
func TestGuideGripExamplesKeepTheInput(t *testing.T) {
	lines := guideLines(t, "kiln grip ")
	if len(lines) == 0 {
		t.Fatal("the guide has no kiln grip example")
	}
	for _, args := range lines {
		if i := slices.Index(args, "-glb"); i >= 0 && i+1 < len(args) && slices.Contains(args[:i], args[i+1]) {
			t.Errorf("kiln %s writes over its input", strings.Join(args, " "))
		}
	}
}
