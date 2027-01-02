package clitests14

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestTextureAsSharedList gives every part of a scene the one -as list: a part without the materials is textured with a warning, a list whose names stand nowhere is an error, and so is any miss with -strict.
func TestTextureAsSharedList(t *testing.T) {
	dir := t.TempDir()
	cad := func(name, material string) string {
		src, out := filepath.Join(dir, name+".cad.yaml"), filepath.Join(dir, name+".glb")
		clitest2.WriteFile(t, src, "version: 1\nmaterials:\n  "+material+": {color: '#7a5230', roughness: 0.7}\nparts:\n  - {name: p, primitive: box, size: [0.2, 1, 0.1], pos: [0, 0.5, 0], material: "+material+"}\n")
		if c, _, stderr := clitest3.RunCLIForTest(t, "cad", src, "-o", out); c != 0 {
			t.Fatal(stderr)
		}
		return out
	}
	water, anvil := cad("water", "water_glass"), cad("anvil", "bark")
	const list = "brick_a=stone,brick_b=stone,brick_c=stone,brick_soot=stone,bark=wood"
	run := func(in string, args ...string) (int, climesh.TextureResult, string) {
		c, stdout, stderr := clitest3.RunCLIForTest(t, append([]string{"texture", "-auto", in, "-size", "64", "-o", filepath.Join(dir, "out", filepath.Base(in)), "-json"}, args...)...)
		var res climesh.TextureResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err, stdout, stderr)
		}
		return c, res, res.Error
	}
	for _, c := range []struct{ in, names string }{{water, "brick_a, brick_b, brick_c, brick_soot, bark"}, {anvil, "brick_a, brick_b, brick_c, brick_soot"}} {
		code, res, _ := run(c.in, "-as", list)
		if code != 0 || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeTextureAsUnused || res.Diagnostics[0].Severity != diag.Warning || !strings.Contains(res.Diagnostics[0].Message, "-as "+c.names+":") || !strings.Contains(res.Diagnostics[0].Fix, "-strict") {
			t.Errorf("%s: exit %d, %+v", filepath.Base(c.in), code, res.Diagnostics)
		}
	}
	if _, res, _ := run(anvil, "-as", list); len(res.Surfaces) != 1 || res.Surfaces[0].Surface != "wood" {
		t.Errorf("anvil's surfaces: %+v", res.Surfaces)
	}
	if code, res, msg := run(anvil, "-as", "bark=wood"); code != 0 || len(res.Diagnostics) != 0 {
		t.Errorf("a list that fits: exit %d, %+v %s", code, res.Diagnostics, msg)
	}
	if code, _, msg := run(water, "-as", "brick_z=stone"); code != clicore.ExitUsage || !strings.Contains(msg, "no material brick_z; the model has water_glass, and no .glb beside it") {
		t.Errorf("a name no model has: exit %d, %q", code, msg)
	}
	if code, _, msg := run(anvil, "-as", list, "-strict"); code != clicore.ExitUsage || !strings.Contains(msg, "no material brick_a, brick_b") {
		t.Errorf("-strict: exit %d, %q", code, msg)
	}
	// -skip takes one list for every model too.
	for in, names := range map[string]string{water: "bark, brick_a", anvil: "water_glass, brick_a"} {
		code, res, _ := run(in, "-skip", "bark,water_glass,brick_a")
		if code != 0 || len(res.Diagnostics) != 1 || res.Diagnostics[0].Severity != diag.Warning || !strings.Contains(res.Diagnostics[0].Message, "-skip "+names+":") || len(res.Surfaces) != 1 || res.Surfaces[0].Surface != "kept" {
			t.Errorf("%s -skip: exit %d, %+v, %+v", filepath.Base(in), code, res.Diagnostics, res.Surfaces)
		}
	}
	if code, res, msg := run(anvil, "-skip", "brick_a"); code != 0 || len(res.Diagnostics) != 1 {
		t.Errorf("-skip of a material for another model: exit %d, %+v %s", code, res.Diagnostics, msg)
	}
	if code, _, msg := run(water, "-skip", "watr_glass"); code != clicore.ExitUsage || !strings.Contains(msg, "write -skip water_glass") {
		t.Errorf("-skip of a misspelt name: exit %d, %q", code, msg)
	}
}

// TestClipEditSheets writes the sheet of a tween and of a layer, as every generated clip has one.
func TestClipEditSheets(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rig := filepath.Join(dir, "rig.glb")
	spec := filepath.Join(dir, "wave.tween.yaml")
	clitest2.WriteFile(t, spec, "name: wave\nfps: 30\nkeys:\n  - {t: 0, bones: {upperarm_r: {rotation: [0, 0, 0]}}}\n  - {t: 0.5, bones: {upperarm_r: {rotation: [0, 0, 60]}}}\n  - {t: 1, bones: {upperarm_r: {rotation: [0, 0, 0]}}}\n")
	for _, args := range [][]string{{"tween", "-spec", spec}, {"layer", "-clip", "wave", "-overlay", "wave", "-name", "both"}} {
		sheet := filepath.Join(dir, args[0]+".png")
		code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"clip"}, args...), rig, "-o", rig, "-sheet", sheet)...)
		if code != clicore.ExitOK || !strings.Contains(stdout, ", sheet "+sheet) {
			t.Fatalf("clip %s -sheet: exit %d\n%s%s", args[0], code, stdout, stderr)
		}
		f, err := os.Open(sheet)
		if err != nil {
			t.Fatal(err)
		}
		c, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || c.Width < 2*c.Height {
			t.Errorf("clip %s: the sheet is %dx%d (%v), want eight moments in three views", args[0], c.Width, c.Height, err)
		}
	}
}

// TestRigLook fits a skeleton without writing a model, for its landmarks.
func TestRigLook(t *testing.T) {
	dir := t.TempDir()
	raw, err := os.ReadFile(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	body := filepath.Join(dir, "body.obj")
	clitest2.WriteFile(t, body, string(raw))
	t.Chdir(dir)
	code, stdout, stderr := clitest1.RunCapture(t, "rig", "body.obj", "-json", "-o", "/dev/null")
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, stdout, &rr)
	if code != clicore.ExitOK || len(rr.Landmarks) == 0 || len(rr.Bones) == 0 || rr.Output != "" {
		t.Errorf("rig -o /dev/null: exit %d, %d landmarks, output %q\n%s", code, len(rr.Landmarks), rr.Output, stderr)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("%d files beside the model, want none written", len(files)-1)
	}
	if code, _, stderr := clitest1.RunCapture(t, "rig", "body.obj", "-o", "body.fbx"); code != clicore.ExitUsage || !strings.Contains(stderr, "must end with .glb") {
		t.Errorf("-o body.fbx: exit %d %s", code, stderr)
	}
}

// TestForgivingFlags answers flags of other tools with what kiln calls them, and takes a folder in glbtex's -o.
func TestForgivingFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"glbtex", "-unpack", "bird.glb", "-o", "tx"}, "-unpack is -mode unpack"},
		{[]string{"gen", "kit", "forge", "-out-dir", "kit"}, "did you mean -o (the one file this command writes, not a folder)?"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, c.args...); code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("kiln %s: exit %d, want %q in\n%s", strings.Join(c.args, " "), code, c.want, stderr)
		}
	}
	dir := t.TempDir()
	src, flat, out, tx := filepath.Join(dir, "m.cad.yaml"), filepath.Join(dir, "m.glb"), filepath.Join(dir, "t.glb"), filepath.Join(dir, "tx")
	clitest2.WriteFile(t, src, autoCAD)
	for _, args := range [][]string{{"cad", src, "-o", flat}, {"texture", "-auto", flat, "-size", "64", "-o", out}, {"glbtex", out, "-o", tx}} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d %s", args[0], code, stderr)
		}
	}
	if files, err := os.ReadDir(tx); err != nil || len(files) < 2 {
		t.Errorf("glbtex -o tx wrote %d files (%v)", len(files), err)
	}
}

// TestFailedBuildSaysNotWritten starts the message of a build that failed with the file it did not write, and says when one of an earlier run is still there.
func TestFailedBuildSaysNotWritten(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const good = "version: 1\nmaterials:\n  oak: {color: '#7a5230'}\nparts:\n  - {name: p, primitive: box, size: [1, 1, 1], material: oak}\n"
	bad := strings.Replace(good, "material: oak", "material: hull", 1)
	clitest2.WriteFile(t, "pigeon.cad.yaml", bad)
	clitest2.WriteFile(t, "blob.sculpt.yaml", "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.2, material: hull}\n")
	clitest2.WriteFile(t, "kit.assembly.yaml", "version: 1\nparts:\n  - {name: a, source: missing.glb}\n")
	first := func(args ...string) string {
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitFailed {
			t.Errorf("kiln %v: exit %d %s", args, code, stderr)
		}
		line, _, _ := strings.Cut(stderr, "\n")
		return line
	}
	for _, c := range [][]string{
		{"kiln cad: raw.glb was not written", "cad", "pigeon.cad.yaml", "-ground", "-o", "raw.glb"},
		{"kiln sculpt: out/blob.glb was not written", "sculpt", "blob.sculpt.yaml"},
		{"kiln assemble: out/kit.glb was not written", "assemble", "kit.assembly.yaml"},
	} {
		if got := filepath.ToSlash(first(c[1:]...)); got != c[0] {
			t.Errorf("first line %q, want %q", got, c[0])
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "cad", "pigeon.cad.yaml", "-o", "raw.glb", "-json")
	if code != clicore.ExitFailed || !strings.Contains(stdout, `"notWritten": "raw.glb"`) {
		t.Errorf("cad -json: exit %d %s", code, stdout)
	}
	clitest2.WriteFile(t, "pigeon.cad.yaml", good)
	if code, stdout, stderr := clitest1.RunCapture(t, "cad", "pigeon.cad.yaml", "-o", "raw.glb", "-json"); code != clicore.ExitOK || strings.Contains(stdout, "notWritten") {
		t.Fatalf("cad: exit %d %s%s", code, stdout, stderr)
	}
	clitest2.WriteFile(t, "pigeon.cad.yaml", bad)
	if got := first("cad", "pigeon.cad.yaml", "-o", "raw.glb"); got != "kiln cad: raw.glb was not written; the file of that name is from an earlier run" {
		t.Errorf("first line %q", got)
	}
}
