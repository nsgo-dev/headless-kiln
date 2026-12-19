package clitests4

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

// TestConvertFBXRoundTrip exports the skinned hero with its pose clip to both .glb and .fbx, converts the .fbx back with kiln convert, and holds the surface within 1 mm of the .glb export by meshdiff; the report counts the skin and the clip.
func TestConvertFBXRoundTrip(t *testing.T) {
	dir := clitest4.WriteHero(t)
	scenePath := filepath.Join(dir, "hero.scene.yaml")
	cut := filepath.Join(dir, "pose.cutscene.yaml")
	fbx := filepath.Join(dir, "hero.fbx")
	ref := filepath.Join(dir, "hero.glb")
	for _, out := range []string{fbx, ref} {
		if code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-fps", "10", "-o", out, "-json"); code != clicore.ExitOK {
			t.Fatalf("export %s: exit %d\n%s\n%s", out, code, st, stderr)
		}
	}

	back := filepath.Join(dir, "back.glb")
	code, st, stderr := clitest1.RunCapture(t, "convert", fbx, "-o", back, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if res.FBX == nil || res.FBX.Skins != 1 || len(res.FBX.Clips) != 1 || res.FBX.Triangles == 0 || res.Output != back {
		t.Fatalf("convert result %+v, report %+v: want one skin, one clip and triangles", res, res.FBX)
	}
	if fi, err := os.Stat(back); err != nil || int(fi.Size()) != res.Bytes {
		t.Fatalf("output %v, JSON says %d bytes", err, res.Bytes)
	}

	code, st, stderr = clitest1.RunCapture(t, "meshdiff", ref, back, "-samples", "1024", "-max-error", "0.001", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("meshdiff: exit %d\n%s\n%s", code, st, stderr)
	}
	var diff clipose.MeshdiffResult
	clitest1.DecodeOne(t, st, &diff)
	if !diff.Passed || diff.HausdorffMax > 1e-3 {
		t.Errorf("round trip moved the surface by %g m (passed %v)", diff.HausdorffMax, diff.Passed)
	}

	// The default output sits beside the input.
	if code, st, stderr := clitest1.RunCapture(t, "convert", fbx); code != clicore.ExitOK {
		t.Fatalf("convert without -o: exit %d\n%s\n%s", code, st, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "hero.glb")); err != nil {
		t.Error(err)
	}
}

// TestConvertFBXUsage refuses an -o that would overwrite the input, a non-.glb output and unit or axis flags kiln import cannot apply to an .fbx, and reports a file that is not FBX as an error.
func TestConvertFBXUsage(t *testing.T) {
	dir := t.TempDir()
	notFBX := clitest1.WriteTestFile(t, filepath.Join(dir, "x.fbx"), "; FBX 7.4.0 project file\nFBXHeaderExtension:  {\n}\n")
	for _, args := range [][]string{
		{"convert", notFBX, "-o", filepath.Join(dir, "x.gltf")},
		{"convert", filepath.Join(dir, "a.glb"), "-o", filepath.Join(dir, "a.glb")},
		{"convert", filepath.Join(dir, "a.png")},
		{"import", notFBX, "-unit", "cm"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
	code, st, _ := clitest1.RunCapture(t, "convert", notFBX, "-json")
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if code == clicore.ExitOK || !strings.Contains(res.Error, "ASCII") {
		t.Errorf("ASCII .fbx: exit %d, error %q", code, res.Error)
	}
}

// TestImportRigRetargetFBX feeds Kiln-written .fbx files to import, rig and retarget -from: import writes the converted .glb beside the .fbx and a scene that draws it, rig rigs the human from an .fbx, and retarget carries the knight's Walk out of an .fbx onto that rig.
func TestImportRigRetargetFBX(t *testing.T) {
	dir := t.TempDir()

	// The plain human as a static .fbx: import it, then rig it.
	copyFixture(t, clitest2.RigHuman, dir)
	copyFixture(t, clitest2.RetargetKnight, dir)
	clitest1.WriteTestFile(t, filepath.Join(dir, "human.scene.yaml"), "version: 4\nname: human\nlayers:\n  - name: main\n    objects:\n      - id: human\n        model: human.obj\n")
	humanFBX := filepath.Join(dir, "human.fbx")
	if code, st, stderr := clitest1.RunCapture(t, "export", filepath.Join(dir, "human.scene.yaml"), "-o", humanFBX, "-json"); code != clicore.ExitOK {
		t.Fatalf("export human: exit %d\n%s\n%s", code, st, stderr)
	}
	code, st, stderr := clitest1.RunCapture(t, "import", humanFBX, "-o", filepath.Join(dir, "imported.scene.yaml"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.FBX == nil || imp.Converted != humanFBX+".glb" || imp.Triangles == 0 {
		t.Fatalf("import result %+v: want the .fbx converted to %s.glb", imp, humanFBX)
	}
	if _, err := os.Stat(imp.Converted); err != nil {
		t.Fatal(err)
	}
	rigged, rr := clitest4.RigModel(t, dir, humanFBX)
	if len(rr.Bones) == 0 {
		t.Fatalf("rig of the .fbx found no bones: %+v", rr)
	}

	// The knight's Walk as an animated .fbx, retargeted onto the rigged human.
	knightScene := "version: 4\nname: knight\nlayers:\n  - name: main\n    objects:\n      - id: knight\n        model: knight.gltf\n"
	clitest1.WriteTestFile(t, filepath.Join(dir, "knight.scene.yaml"), knightScene)
	clitest1.WriteTestFile(t, filepath.Join(dir, "walk.cutscene.yaml"), "version: 2\nkind: timeline\nscene: knight.scene.yaml\nlength: 800ms\ntracks:\n  - id: walk\n    kind: animation\n    target: knight\n    clips:\n      - {start: 0s, duration: 800ms, gltfClip: Walk}\n")
	knightFBX := filepath.Join(dir, "knight.fbx")
	code, st, stderr = clitest1.RunCapture(t, "export", filepath.Join(dir, "knight.scene.yaml"), "-anim", filepath.Join(dir, "walk.cutscene.yaml"), "-fps", "30", "-o", knightFBX, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export knight: exit %d\n%s\n%s", code, st, stderr)
	}
	var ex clibakemaps.ExportResult
	clitest1.DecodeOne(t, st, &ex)
	if !slices.Contains(ex.AnimationNames, "Walk") {
		t.Fatalf("knight export has clips %v, want Walk", ex.AnimationNames)
	}
	animated := filepath.Join(dir, "human-walk.glb")
	code, st, stderr = clitest1.RunCapture(t, "retarget", "-from", knightFBX, "-clip", "Walk", "-to", rigged, "-o", animated, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("retarget -from .fbx: exit %d\n%s\n%s", code, st, stderr)
	}
	var rt clitintmask.RetargetResult
	clitest1.DecodeOne(t, st, &rt)
	var names []string
	for _, c := range rt.Clips {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, []string{"Walk"}) || len(rt.Bones) == 0 {
		t.Errorf("retarget carried %v over %d bones, want Walk", names, len(rt.Bones))
	}
}

// copyFixture copies the fixture at path into dir under its base name, since a scene names its models relative to itself.
func copyFixture(t *testing.T, path, dir string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, filepath.Join(dir, filepath.Base(path)), string(data))
}
