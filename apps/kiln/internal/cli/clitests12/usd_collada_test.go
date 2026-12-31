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

// TestConvertUSDRoundTrip exports the textured box to .glb, .usda, .usdc and .usdz, converts the USD files back with kiln convert, and holds each within 0.1 mm of the .glb export by meshdiff, which also reads the .usda itself through the shared model loader.
func TestConvertUSDRoundTrip(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteTexturedBoxScene(t, dir)
	ref := filepath.Join(dir, "box.glb")
	for _, ext := range []string{".glb", ".usda", ".usdc", ".usdz"} {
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
	for _, ext := range []string{".usda", ".usdc", ".usdz"} {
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
	meshdiff(ref, filepath.Join(dir, "box.usdc"))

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

// TestConvertUSDRefuses says that a binary layer is cut short rather than misreading it.
func TestConvertUSDRefuses(t *testing.T) {
	dir := t.TempDir()
	crate := clitest1.WriteTestFile(t, filepath.Join(dir, "scene.usd"), "PXR-USDC\x00\x00\x00\x00")
	code, st, _ := clitest1.RunCapture(t, "convert", crate, "-json")
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if code == clicore.ExitOK || !strings.Contains(res.Error, "truncated") {
		t.Errorf("crate: exit %d, error %q", code, res.Error)
	}
}

// TestExportColladaPLY exports the textured box to .dae, binary .ply and ASCII .ply, holds each within 0.1 mm of the .glb export by meshdiff, which reads them through the shared model loader, writes the same bytes again, converts the .dae back with its material and maps, and refuses flags these formats fix.
func TestExportColladaPLY(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteTexturedBoxScene(t, dir)
	ref := filepath.Join(dir, "box.glb")
	if code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", ref); code != clicore.ExitOK {
		t.Fatalf("export .glb: exit %d\n%s\n%s", code, st, stderr)
	}
	for _, tc := range []struct {
		name  string
		args  []string
		head  string
		files int
	}{
		{"box.dae", nil, `<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1">`, 2},
		{"box.ply", nil, "ply\nformat binary_little_endian 1.0\n", 0},
		{"ascii.ply", []string{"-ply-ascii"}, "ply\nformat ascii 1.0\n", 0},
	} {
		out := filepath.Join(dir, tc.name)
		var first []byte
		var sidecars []string
		for range 2 {
			args := append([]string{"export", scenePath, "-o", out, "-json"}, tc.args...)
			code, st, stderr := clitest1.RunCapture(t, args...)
			if code != clicore.ExitOK {
				t.Fatalf("export %s: exit %d\n%s\n%s", tc.name, code, st, stderr)
			}
			var res clibakemaps.ExportResult
			clitest1.DecodeOne(t, st, &res)
			if res.Triangles != 12 {
				t.Errorf("export %s: %d triangles, want 12", tc.name, res.Triangles)
			}
			sidecars = res.Sidecars
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if first != nil && string(first) != string(data) {
				t.Errorf("export %s wrote other bytes the second time", tc.name)
			}
			first = data
		}
		if !strings.Contains(string(first), tc.head) {
			t.Errorf("%s does not start as it should: %.120q", tc.name, first)
		}
		if len(sidecars) != tc.files {
			t.Errorf("%s: maps written beside it %v, want %d", tc.name, sidecars, tc.files)
		}
		for _, f := range sidecars {
			if _, err := os.Stat(f); err != nil || !strings.HasPrefix(filepath.Base(f), "box_") {
				t.Errorf("%s: map %s: %v", tc.name, f, err)
			}
		}
		code, st, stderr := clitest1.RunCapture(t, "meshdiff", ref, out, "-samples", "1024", "-max-error", "0.0001", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("meshdiff %s: exit %d\n%s\n%s", tc.name, code, st, stderr)
		}
		var diff clipose.MeshdiffResult
		clitest1.DecodeOne(t, st, &diff)
		if !diff.Passed || diff.HausdorffMax > 1e-4 {
			t.Errorf("%s moved the surface by %g m (passed %v)", tc.name, diff.HausdorffMax, diff.Passed)
		}
	}

	back := filepath.Join(dir, "back-dae.glb")
	code, st, stderr := clitest1.RunCapture(t, "convert", filepath.Join(dir, "box.dae"), "-o", back, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert .dae: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if r := res.Collada; r == nil || r.Triangles != 12 || r.Materials != 1 || r.Textures != 2 || len(r.Dropped) != 0 {
		t.Errorf("convert .dae: report %+v, want the box's 12 triangles, its material and both maps", res.Collada)
	}

	for _, args := range [][]string{
		{"export", scenePath, "-o", filepath.Join(dir, "x.dae"), "-unit", "cm"},
		{"export", scenePath, "-o", filepath.Join(dir, "x.dae"), "-up", "z"},
		{"export", scenePath, "-o", filepath.Join(dir, "x.stl"), "-ply-ascii"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
	// A .ply takes -unit and -up as an .obj does: the box's 1 m edge is 100 cm along each axis, Z up.
	zUp := filepath.Join(dir, "zup.ply")
	if code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", zUp, "-unit", "cm", "-up", "z", "-ply-ascii"); code != clicore.ExitOK {
		t.Fatalf("export -unit cm -up z: exit %d\n%s\n%s", code, st, stderr)
	}
	if data, err := os.ReadFile(zUp); err != nil || !strings.Contains(string(data), "\n50 -50 50 ") && !strings.Contains(string(data), "\n-50 -50 50 ") {
		t.Errorf("zup.ply %v: want corners 50 cm from the centre: %.400q", err, data)
	}
}

// TestExportColladaSkinned exports the skinned capsule to .dae and converts it back with its skin and material.
func TestExportColladaSkinned(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteSkinnedPBRScene(t, dir)
	out := filepath.Join(dir, "skinned.dae")
	code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, st, stderr)
	}
	var ex clibakemaps.ExportResult
	clitest1.DecodeOne(t, st, &ex)
	dropped := false
	for _, d := range ex.Diagnostics {
		dropped = dropped || d.Code == "export-attribute-dropped" && strings.Contains(d.Message, "occlusion")
	}
	if !dropped {
		t.Errorf("export diagnostics %+v, want the occlusion map reported as left out", ex.Diagnostics)
	}
	code, st, stderr = clitest1.RunCapture(t, "convert", out, "-o", filepath.Join(dir, "back.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if r := res.Collada; r == nil || r.Skins != 1 || r.Materials != 1 || r.Triangles != ex.Triangles {
		t.Errorf("convert: report %+v, want one skin, one material and the %d exported triangles", res.Collada, ex.Triangles)
	}
}

// TestImport3MF exports the box to .3mf, converts and imports it back through 3MF import, holding it within 0.1 mm of the .glb export, and refuses -unit and -up, which the package states itself.
func TestImport3MF(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteTexturedBoxScene(t, dir)
	ref := filepath.Join(dir, "box.glb")
	pkg := filepath.Join(dir, "print.3mf")
	for _, out := range []string{ref, pkg} {
		if code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out); code != clicore.ExitOK {
			t.Fatalf("export %s: exit %d\n%s\n%s", out, code, st, stderr)
		}
	}
	back := filepath.Join(dir, "back-3mf.glb")
	code, st, stderr := clitest1.RunCapture(t, "convert", pkg, "-o", back, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var res cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &res)
	if r := res.ThreeMF; r == nil || r.Format != "3mf" || r.Up != "+z" || r.UnitScale != 0.001 || r.Triangles != 12 || r.Materials != 1 || len(r.Dropped) != 0 {
		t.Fatalf("convert: report %+v", res.ThreeMF)
	}
	for _, b := range []string{back, pkg} {
		code, st, stderr := clitest1.RunCapture(t, "meshdiff", ref, b, "-samples", "1024", "-max-error", "0.0001", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("meshdiff %s: exit %d\n%s\n%s", b, code, st, stderr)
		}
		var diff clipose.MeshdiffResult
		clitest1.DecodeOne(t, st, &diff)
		if !diff.Passed || diff.HausdorffMax > 1e-4 {
			t.Errorf("%s moved the surface by %g m (passed %v)", b, diff.HausdorffMax, diff.Passed)
		}
	}
	code, st, stderr = clitest1.RunCapture(t, "convert", pkg)
	if code != clicore.ExitOK || !strings.Contains(st, "3MF, +z up, 0.001 m per unit") {
		t.Errorf("convert text: exit %d\n%s\n%s", code, st, stderr)
	}

	code, st, stderr = clitest1.RunCapture(t, "import", pkg, "-floor=false", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.ThreeMF == nil || imp.Converted != pkg+".glb" || imp.Bounds == nil || math.Abs(imp.Bounds.Max[1]-imp.Bounds.Min[1]-1) > 1e-4 {
		t.Errorf("import result %+v, report %+v: want the 1 m box", imp, imp.ThreeMF)
	}
	for _, args := range [][]string{{"import", pkg, "-unit", "cm"}, {"import", pkg, "-up", "z"}} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
