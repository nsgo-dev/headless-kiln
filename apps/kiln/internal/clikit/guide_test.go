package clikit

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// longCommand is a command with a long help, which -h shortens.
func longCommand(guide *Guide) *Command {
	return &Command{Name: "probe", Args: "<model.glb|.gltf|.obj|.stl|.fbx|.usda|.usdz|.dae>", Summary: "Probe a model", Guide: guide, Define: func(s *IO, fs *flag.FlagSet) func([]string) error {
		fs.String("o", "", "the output model `file`; the whole text goes on after the first clause")
		fs.Int("spp", 16, "samples per pixel `N` (1-4096)")
		for i := range 30 {
			fs.Bool(fmt.Sprintf("shadow-%d", i), false, "shadows: turn part "+strings.Repeat("so and so ", 12)+"on")
		}
		return func(args []string) error {
			switch {
			case len(args) == 0:
				return Usagef("probe takes a model")
			case args[0] == "gone.glb":
				_, err := os.Stat(args[0])
				return err
			case args[0] != "ok.glb":
				return fmt.Errorf("model %q must end with .glb, .gltf, .obj or .stl", args[0])
			}
			r := Result{Command: "probe", Diagnostics: []diag.Diagnostic{{Severity: diag.Info, Code: "fine", Message: "all is well"}}}
			return s.Finish(false, r, &r)
		}
	}}
}

func exec(c *Command, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	code := Exec(c, args, IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errs})
	return code, out.String(), errs.String()
}

// TestShortHelp checks what -h writes of a command whose help is long: its examples, its usual flags and the names of all others, and that a topic explains some of them and -full or -all everything.
func TestShortHelp(t *testing.T) {
	c := longCommand(&Guide{
		Examples: []string{"kiln probe a.glb -o b.glb"},
		Common:   []string{"o", "spp: more is smoother"},
		Groups:   []FlagGroup{{Title: "Shadows", Flags: "shadow-0 shadow-1"}},
	})
	_, _, short := exec(c, "-h")
	for _, want := range []string{"usage: kiln probe [flags] <model.glb|.gltf|.obj|...>", "Examples:\n  kiln probe a.glb -o b.glb", "-o file", "the output model file\n", "more is smoother (default 16)", "Shadows: -shadow-0 -shadow-1\n", "Other: -shadow-10", "-h -full"} {
		if !strings.Contains(short, want) {
			t.Errorf("-h lacks %q:\n%s", want, short)
		}
	}
	if len(short) > 1800 {
		t.Errorf("-h is %d bytes", len(short))
	}
	for i := range 30 {
		if !strings.Contains(short, fmt.Sprintf("-shadow-%d", i)) {
			t.Errorf("-h hides -shadow-%d", i)
		}
	}
	_, _, full := exec(c, "-h", "-full")
	if strings.Count(full, "so and so so and so") < 30 || !strings.Contains(full, "the whole text goes on") || !strings.Contains(full, ".usdz|.dae>") {
		t.Errorf("-h -full:\n%s", full)
	}
	if _, _, all := exec(c, "-h", "-all"); all != full {
		t.Error("-h -all differs from -h -full")
	}
	if _, _, one := exec(c, "-h", "spp"); !strings.Contains(one, "samples per pixel N (1-4096)") || strings.Contains(one, "-shadow-0") {
		t.Errorf("-h spp:\n%s", one)
	}
	if _, _, group := exec(c, "-h", "shadow"); strings.Count(group, "\n  -shadow-") != 30 || strings.Contains(group, "-spp") {
		t.Errorf("-h shadow:\n%s", group)
	}
	if _, _, none := exec(c, "-h", "zebra"); !strings.HasPrefix(none, "No flag or group of kiln probe matches \"zebra\"") || !strings.Contains(none, "Usual flags:") {
		t.Errorf("-h zebra:\n%s", none)
	}
	// Without a guide every flag has a line.
	if _, _, plain := exec(longCommand(nil), "-h"); strings.Count(plain, "\n  -shadow-") != 30 || len(plain) > 5000 {
		t.Errorf("no guide, %d bytes:\n%s", len(plain), plain)
	}
}

// TestOperationHelp checks that an operation before -h narrows the help to its flags and names the usual ones beside them, while any other word there, a file's name or a flag's value, leaves the help whole.
func TestOperationHelp(t *testing.T) {
	c := longCommand(&Guide{Examples: []string{"kiln probe a.glb"}, Common: []string{"o", "spp"}, Groups: []FlagGroup{{Title: "Shadows", Flags: "shadow-0"}}})
	_, _, op := exec(c, "shadows", "-h")
	if strings.Contains(op, "Examples:") || !strings.Contains(op, "Not tied to one operation of kiln probe: -o -spp\n") || !strings.Contains(op, "-h -full all.") {
		t.Errorf("shadows -h:\n%s", op)
	}
	_, _, short := exec(c, "-h")
	for _, args := range [][]string{{"model", "-h"}, {"a.glb", "shadows", "-h"}, {"a.glb", "-spp", "4", "-h"}, {"a.glb", "-o", "model", "-h"}} {
		if _, _, got := exec(c, args...); got != short {
			t.Errorf("%v is not the help of the command:\n%s", args, got)
		}
	}
}

// TestOperations checks which operations a flag's usage names, each with what the flag does there.
func TestOperations(t *testing.T) {
	for _, tc := range []struct{ usage, operation, want string }{
		{"walk, run: `N` cycles of two steps (default 1); quadruped: N gait cycles", "quadruped", "N gait cycles"},
		{"walk, run: `N` cycles of two steps (default 1); quadruped: N gait cycles", "run", "`N` cycles of two steps (default 1)"},
		{"join -match position: farthest a vertex may lie; compress: most it may move", "join", "farthest a vertex may lie"},
		{"bone map: auto, or a file", "map", ""},
		{"bone map: auto, or a `file` (quadruped: its roles; creature: the profile written)", "creature", ""},
		{"renderer `backend`: raster or pathtrace", "renderer", ""},
		{"output file", "output", ""},
	} {
		if got, ok := operationText(tc.usage, tc.operation); got != tc.want || ok != (tc.want != "") {
			t.Errorf("operationText(%q, %q) = %q, %v, want %q", tc.usage, tc.operation, got, ok, tc.want)
		}
	}
}

// TestShortUsage checks that a clause cut out of a list of choices says that there are more.
func TestShortUsage(t *testing.T) {
	for _, tc := range []struct{ usage, want string }{
		{"renderer backend: raster (the machine's GPU), pathtrace (offline, slow) or both", "renderer backend: raster, ..."},
		{"output file (.glb): the input with the baked motion clip added (default the name of the input with .sim.glb)", "output file (.glb): the input with the baked motion clip added"},
		{"samples per pixel (1-4096); more is smoother", "samples per pixel"},
		{"output file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdz, .vox or .blend", "output file ending in .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, ..."},
	} {
		if got := ShortUsage(tc.usage); got != tc.want {
			t.Errorf("ShortUsage(%q) = %q, want %q", tc.usage, got, tc.want)
		}
	}
}

// TestFullFlag checks that every command takes -full, which shows the notes its findings leave to a count.
func TestFullFlag(t *testing.T) {
	c := longCommand(nil)
	code, _, short := exec(c, "ok.glb")
	if code != ExitOK || short != "1 note not shown: fine (-full shows them)\n" {
		t.Errorf("exit %d, %q", code, short)
	}
	code, _, full := exec(c, "ok.glb", "-full")
	if code != ExitOK || !strings.Contains(full, "all is well") {
		t.Errorf("-full: exit %d, %q", code, full)
	}
	for arg, want := range map[string]string{"-full=true": full, "--full": full, "-full=false": short} {
		if code, _, got := exec(c, "ok.glb", arg); code != ExitOK || got != want {
			t.Errorf("%s: exit %d, %q", arg, code, got)
		}
	}
}

// TestCallHints checks the line to run instead that follows the mistakes made most.
func TestCallHints(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("out", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("out/gone.glb", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ok.sculpt.yaml"}, "build it first with kiln sculpt ok.sculpt.yaml -o ok.glb, then run kiln probe ok.glb\n"},
		{[]string{"gone.glb"}, "there is " + filepath.Join("out", "gone.glb") + "\n"},
		{[]string{"ok.glb", "-output", "b.glb"}, "did you mean -o?\n"},
		{[]string{"ok.glb", "-samples", "4"}, "did you mean -spp?\n"},
		{[]string{"ok.glb", "-format", "fbx"}, "the ending of -o chooses the format, such as -o model.fbx\n"},
	} {
		if code, _, stderr := exec(longCommand(nil), tc.args...); code == ExitOK || !strings.Contains(stderr, tc.want) {
			t.Errorf("kiln probe %v: exit %d, %q lacks %q", tc.args, code, stderr, tc.want)
		}
	}
	two := &Command{Name: "convert", Summary: "Convert", Define: func(_ *IO, fs *flag.FlagSet) func([]string) error {
		fs.String("o", "", "output `file`")
		return func(args []string) error { return Usagef("convert takes one model file, got %d arguments", len(args)) }
	}}
	if _, _, stderr := exec(two, "a.glb", "b.obj"); !strings.Contains(stderr, "kiln convert a.glb -o b.obj\n") {
		t.Errorf("two arguments: %q", stderr)
	}
}

// TestShortLists checks that only long lists of alternatives are cut.
func TestShortLists(t *testing.T) {
	for in, want := range map[string]string{
		"kiln x <a.glb|.obj>":                             "kiln x <a.glb|.obj>",
		"kiln x <a.glb|.obj|.stl|.fbx|.dae|.abc|.ply>...": "kiln x <a.glb|.obj|.stl|...>...",
		"walk|run|idle|hit|sit|jump|wave <a.glb>":         "walk|run|idle|... <a.glb>",
	} {
		if got := shortLists(in, 6, 3, false); got != want {
			t.Errorf("shortLists(%q) = %q, want %q", in, got, want)
		}
	}
	if in := "walk|run|idle|hit|sit|jump|wave <a.glb>"; shortLists(in, 6, 3, true) != in {
		t.Error("a list that is not of file endings was cut")
	}
}
