package clitests12

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestConvertUSDRoundTrip exports the textured box to .glb, .usda and .usdz, converts both USD files back with kiln convert, and holds each within 0.1 mm of the .glb export by meshdiff, which also reads the .usda itself through the shared model loader.
func TestConvertUSDRoundTrip(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteTexturedBoxScene(t, dir)
	ref := filepath.Join(dir, "box.glb")
	for _, ext := range []string{".glb", ".usda", ".usdz"} {
		out := filepath.Join(dir, "box"+ext)
		if code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out, "-json"); code != clicore.ExitOK {
			t.Fatalf("export %s: exit %d\n%s\n%s", out, code, st, stderr)
		}
	}
	meshdiff := func(a, b string) {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, "meshdiff", a, b, "-samples", "1024", "-max-error", "0.0001", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("meshdiff %s: exit %d\n%s\n%s", b, code, st, stderr)
		}
		var diff clipose.MeshdiffResult
		clitest1.DecodeOne(t, st, &diff)
		if !diff.Passed || diff.HausdorffMax > 1e-4 {
			t.Errorf("%s moved the surface by %g m (passed %v)", b, diff.HausdorffMax, diff.Passed)
		}
	}
	for _, ext := range []string{".usda", ".usdz"} {
		in := filepath.Join(dir, "box"+ext)
		back := filepath.Join(dir, "back-"+ext[1:]+".glb")
		code, st, stderr := clitest1.RunCapture(t, "convert", in, "-o", back, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("convert %s: exit %d\n%s\n%s", in, code, st, stderr)
		}
		var res cliassemble3.ConvertResult
		clitest1.DecodeOne(t, st, &res)
		if r := res.USD; r == nil || r.Format != "usd" || r.Triangles != 12 || r.Materials != 1 || r.Textures != 2 || res.Output != back {
			t.Fatalf("convert %s: result %+v, report %+v: want the box's 12 triangles, its material and both maps", in, res, res.USD)
		}
		if fi, err := os.Stat(back); err != nil || int(fi.Size()) != res.Bytes {
			t.Fatalf("output %v, JSON says %d bytes", err, res.Bytes)
		}
		meshdiff(ref, back)
	}
	meshdiff(ref, filepath.Join(dir, "box.usda"))

	// The text report names the format and its frame.
	code, st, stderr := clitest1.RunCapture(t, "convert", filepath.Join(dir, "box.usda"))
	if code != clicore.ExitOK || !strings.Contains(st, "USD, +y up, 1 m per unit") {
		t.Errorf("convert text: exit %d\n%s\n%s", code, st, stderr)
	}
}

// floorDAE is a Collada 1.4.1 document in centimetres with Z up holding a 2 m quad drawn by a phong material, so import has to scale it by 0.01 and stand it in Y up.
const floorDAE = `<?xml version="1.0" encoding="utf-8"?>
<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1">
  <asset><contributor><authoring_tool>Hand</authoring_tool></contributor><unit name="centimeter" meter="0.01"/><up_axis>Z_UP</up_axis></asset>
  <library_effects><effect id="red-fx"><profile_COMMON><technique sid="common"><phong><diffuse><color>0.8 0.1 0.1 1</color></diffuse><shininess><float>50</float></shininess></phong></technique></profile_COMMON></effect></library_effects>
  <library_materials><material id="red" name="Red"><instance_effect url="#red-fx"/></material></library_materials>
  <library_geometries><geometry id="quad" name="quad"><mesh>
    <source id="quad-pos"><float_array id="quad-pos-a" count="12">-100 -100 0 100 -100 0 100 100 0 -100 100 0</float_array><technique_common><accessor source="#quad-pos-a" count="4" stride="3"><param name="X" type="float"/><param name="Y" type="float"/><param name="Z" type="float"/></accessor></technique_common></source>
    <vertices id="quad-v"><input semantic="POSITION" source="#quad-pos"/></vertices>
    <polylist material="m" count="1"><input semantic="VERTEX" source="#quad-v" offset="0"/><vcount>4</vcount><p>0 1 2 3</p></polylist>
  </mesh></geometry></library_geometries>
  <library_visual_scenes><visual_scene id="s"><node id="floor" name="floor"><translate>0 0 50</translate><instance_geometry url="#quad"><bind_material><technique_common><instance_material symbol="m" target="#red"/></technique_common></bind_material></instance_geometry></node></visual_scene></library_visual_scenes>
  <scene><instance_visual_scene url="#s"/></scene>
</COLLADA>
`

// TestImportCollada imports a hand-written .dae: import converts it to <model>.dae.glb beside it, reports its unit, axis and material, and measures the quad 2 m wide lying flat once Z up is stood in Y up; unit and axis flags are refused, as the file states its own.
func TestImportCollada(t *testing.T) {
	dir := t.TempDir()
	dae := clitest1.WriteTestFile(t, filepath.Join(dir, "floor.dae"), floorDAE)
	code, st, stderr := clitest1.RunCapture(t, "import", dae, "-center=false", "-ground=false", "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	r := imp.Collada
	if r == nil || r.Version != "1.4.1" || r.Creator != "Hand" || r.Up != "+z" || r.UnitScale != 0.01 || r.Triangles != 2 || r.Materials != 1 || imp.Converted != dae+".glb" {
		t.Fatalf("import result %+v, report %+v", imp, r)
	}
	if _, err := os.Stat(imp.Converted); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "floor.scene.yaml")); err != nil {
		t.Fatal(err)
	}
	b := imp.Bounds
	if b == nil {
		t.Fatal("import measured no bounds")
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-4 }
	if !near(b.Max[0]-b.Min[0], 2) || !near(b.Max[1]-b.Min[1], 0) || !near(b.Max[2]-b.Min[2], 2) || !near(b.Min[1], 0.5) {
		t.Errorf("bounds %+v, want a 2 m quad lying flat 0.5 m up", b)
	}

	for _, args := range [][]string{
		{"import", dae, "-unit", "cm"},
		{"import", dae, "-up", "z"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// TestConvertUSDRefuses reports a binary crate layer as not supported yet rather than misreading it.
func TestConvertUSDRefuses(t *testing.T) {
	dir := t.TempDir()
	crate := clitest1.WriteTestFile(t, filepath.Join(dir, "scene.usd"), "PXR-USDC\x00\x00\x00\x00")
	code, st, _ := clitest1.RunCapture(t, "convert", crate, "-json")
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if code == clicore.ExitOK || !strings.Contains(res.Error, "not supported yet") {
		t.Errorf("crate: exit %d, error %q", code, res.Error)
	}
}
