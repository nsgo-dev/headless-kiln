package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// mbfxPositionBounds returns the min and max of every POSITION accessor in a GLB, in accessor order.
func mbfxPositionBounds(t *testing.T, glb []byte) string {
	t.Helper()
	_, rep, err := authorbuild.FixMeshBoundsGLBBytes(glb, authorbuild.MeshBoundsFixOptions{CheckOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, a := range rep.Accessors {
		if a.Role == "POSITION" {
			b.WriteString(clipose.MbfxFmtVec(a.BeforeMin) + clipose.MbfxFmtVec(a.BeforeMax) + ";")
		}
	}
	return b.String()
}

func TestMeshBoundsFixAnimCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "attack")
	clitest3.ClipRun(t, dir, "jump", "-height", "1", "-in-place")
	rig := filepath.Join(dir, "rig.glb")
	in, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}

	run := func(out string) (clipose.MbfxResult, []byte) {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, "meshboundsfix", "-anim", "all", "-engine", "godot,unreal,unity", "-out-dir", filepath.Join(filepath.Dir(out), "engine"), "-o", out, "-json", rig)
		var r clipose.MbfxResult
		clitest1.DecodeOne(t, st, &r)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d %s\n%s", code, r.Error, stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return r, data
	}
	// A Godot project around the output, so the .import names the script by its res:// path.
	outA := filepath.Join(t.TempDir(), "a", "hero.glb")
	if err := os.MkdirAll(filepath.Dir(outA), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, filepath.Join(filepath.Dir(outA), "project.godot"), "config_version=5\n")
	r, glb := run(outA)
	ab := r.Anim
	if ab == nil || len(ab.Clips) < 2 || len(r.Sidecars) != 5 {
		t.Fatalf("report %+v sidecars %v", ab, r.Sidecars)
	}
	// The bind-pose accessor bounds stay exact and unpadded.
	if got, want := mbfxPositionBounds(t, glb), mbfxPositionBounds(t, in); got != want {
		t.Fatalf("POSITION bounds changed:\n%s\n%s", got, want)
	}
	var jump *authorbuild.AnimBoundsClip
	for i, c := range ab.Clips {
		if strings.HasPrefix(c.Name, "jump") {
			jump = &ab.Clips[i]
		}
		for k := range 3 {
			if c.Bounds.Min[k] < ab.Combined.Min[k] || c.Bounds.Max[k] > ab.Combined.Max[k] {
				t.Fatalf("clip %s %+v outside combined %+v", c.Name, c.Bounds, ab.Combined)
			}
		}
	}
	if jump == nil || jump.Exceed.Pos[1] < 0.5 {
		t.Fatalf("a 1 m jump should reach well above the bind pose: %+v", jump)
	}

	// Determinism: a second run writes the same model and engine files.
	outB := filepath.Join(t.TempDir(), "b", "hero.glb")
	r2, glb2 := run(outB)
	if !bytes.Equal(glb, glb2) {
		t.Fatal("model differs between runs")
	}
	for i, p := range r.Sidecars {
		a, _ := os.ReadFile(p)
		b, _ := os.ReadFile(r2.Sidecars[i])
		if !bytes.Equal(a, b) && !strings.HasSuffix(p, ".import") {
			t.Fatalf("%s differs between runs", filepath.Base(p))
		}
	}

	engineDir := filepath.Join(filepath.Dir(outA), "engine")
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(engineDir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// Unity: model space with X mirrored, metres.
	var u struct {
		Combined struct{ Min, Max [3]float64 } `json:"combined"`
		Meshes   []struct{ Name string }       `json:"meshes"`
	}
	if err := json.Unmarshal([]byte(read("hero.bounds.unity.json")), &u); err != nil {
		t.Fatal(err)
	}
	if u.Combined.Min[0] != -ab.Combined.Max[0] || u.Combined.Max[0] != -ab.Combined.Min[0] || u.Combined.Max[1] != ab.Combined.Max[1] || u.Combined.Min[2] != ab.Combined.Min[2] || len(u.Meshes) == 0 {
		t.Fatalf("unity %+v from %+v", u, ab.Combined)
	}
	if !strings.Contains(read("KilnAnimBounds.cs"), "smr.localBounds = b;") {
		t.Fatal("KilnAnimBounds.cs does not set localBounds")
	}
	// Unreal: extensions past the bind box in centimetres, glTF Y and Z swapped.
	py := read("hero.bounds.unreal.py")
	vec := func(name string) [3]float64 {
		t.Helper()
		m := regexp.MustCompile(`(?m)^` + name + ` = \(([^,]+), ([^,]+), ([^)]+)\)$`).FindStringSubmatch(py)
		if m == nil {
			t.Fatalf("no %s in\n%s", name, py)
		}
		var v [3]float64
		for i := range 3 {
			if v[i], err = strconv.ParseFloat(m[i+1], 64); err != nil {
				t.Fatal(err)
			}
		}
		return v
	}
	pos, neg := vec("POSITIVE"), vec("NEGATIVE")
	gltfAxis := [3]int{0, 2, 1}
	for k := range 3 {
		g := gltfAxis[k]
		wantPos := math.Max(0, ab.Combined.Max[g]-ab.Bind.Max[g]) * 100
		wantNeg := math.Max(0, ab.Bind.Min[g]-ab.Combined.Min[g]) * 100
		if math.Abs(pos[k]-wantPos) > 1e-3 || math.Abs(neg[k]-wantNeg) > 1e-3 {
			t.Fatalf("unreal axis %d: +%v -%v, want +%v -%v", k, pos[k], neg[k], wantPos, wantNeg)
		}
	}
	if pos[2] < 50 || !strings.Contains(py, `set_editor_property("positive_bounds_extension"`) {
		t.Fatalf("unreal script should raise the top by the jump:\n%s", py)
	}
	// Godot: the post-import script holds the model-space box, and the model's .import names it.
	gd := read("hero.bounds.gd")
	m := regexp.MustCompile(`(?m)^const COMBINED := (.+)$`).FindStringSubmatch(gd)
	if m == nil || !strings.Contains(gd, "extends EditorScenePostImport") || !strings.Contains(gd, "custom_aabb") {
		t.Fatalf("godot script:\n%s", gd)
	}
	var g struct{ Min, Max [3]float64 }
	if err := json.Unmarshal([]byte(m[1]), &g); err != nil || g.Min != ab.Combined.Min || g.Max != ab.Combined.Max {
		t.Fatalf("godot COMBINED %s (%v), want %+v", m[1], err, ab.Combined)
	}
	imp, err := os.ReadFile(outA + ".import")
	if err != nil || !strings.Contains(string(imp), `import_script/path="res://engine/hero.bounds.gd"`) {
		t.Fatalf("godot .import (%v):\n%s", err, imp)
	}

	// Plain -pad still pads the accessors and writes no animated bounds.
	padOut := filepath.Join(t.TempDir(), "pad.glb")
	if code, _, stderr := clitest1.RunCapture(t, "meshboundsfix", "-pad", "0.5", "-o", padOut, rig); code != clicore.ExitOK {
		t.Fatalf("pad: exit %d\n%s", code, stderr)
	}
	padded, _ := os.ReadFile(padOut)
	if bytes.Contains(padded, []byte(authorbuild.AnimBoundsExtrasKey)) {
		t.Fatal("plain -pad wrote animated bounds")
	}
	want, _, err := authorbuild.FixMeshBoundsGLBBytes(in, authorbuild.MeshBoundsFixOptions{Pad: 0.5})
	if err != nil || !bytes.Equal(padded, want) {
		t.Fatalf("plain -pad output differs from FixMeshBoundsGLBBytes (%v)", err)
	}

	for _, args := range [][]string{
		{"meshboundsfix", "-engine", "godot", "-o", padOut, rig},
		{"meshboundsfix", "-anim", "all", "-check-only", rig},
		{"meshboundsfix", "-anim", "all", "-engine", "blender", "-o", padOut, rig},
		{"meshboundsfix", "-anim", "all", "-fps", "0", "-o", padOut, rig},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
