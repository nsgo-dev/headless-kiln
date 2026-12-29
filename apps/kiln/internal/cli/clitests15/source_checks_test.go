package clitests15

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// checkFindings runs kiln check -json on path with args and returns its exit code and findings.
func checkFindings(t *testing.T, path string, args ...string) (int, []diag.Diagnostic) {
	t.Helper()
	code, stdout, _ := clitest1.RunCapture(t, append([]string{"check", path, "-json"}, args...)...)
	var doc struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	}
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc.Diagnostics
}

func findingsWithCode(ds []diag.Diagnostic, code string) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range ds {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

// TestCheckBuildsShapes checks that kiln check, on a sculpt and on an assembly with one, reports a shape kiln sculpt cannot build and one that moves nothing, on the shape's line of the sculpt.
func TestCheckBuildsShapes(t *testing.T) {
	const head = "version: 1\nresolution: 24\nprimitives:\n  - {name: a, shape: sphere, radius: 0.5}\n  - {name: core, shape: sphere, radius: 0.1}\nshapes:\n  - {name: ok, primitives: {a: {move: [0, 0.1, 0]}}}\n"
	for _, c := range []struct {
		name, shape, code string
		exit              int
	}{
		{"unknown primitive", "  - {name: smile, primitives: {b: {move: [0, 0.1, 0]}}}\n", diag.CodeBuildFailed, clicore.ExitFailed},
		{"no effect", "  - {name: smile, primitives: {core: {move: [0, 0.05, 0]}}}\n", diag.CodeSculptShapeNoEffect, clicore.ExitOK},
		{"sound", "", "", clicore.ExitOK},
	} {
		dir := t.TempDir()
		sculpt := filepath.Join(dir, "face.sculpt.yaml")
		clitest2.WriteFile(t, sculpt, head+c.shape)
		asm := filepath.Join(dir, "body.assembly.yaml")
		clitest2.WriteFile(t, asm, "version: 1\nparts:\n  - {id: b, sculpt: face.sculpt.yaml}\n")
		for _, path := range []string{sculpt, asm} {
			code, ds := checkFindings(t, path)
			if code != c.exit {
				t.Errorf("%s: check %s: exit %d, want %d: %+v", c.name, filepath.Base(path), code, c.exit, ds)
			}
			if c.code == "" {
				if got := slices.DeleteFunc(ds, func(d diag.Diagnostic) bool { return d.Severity == diag.Info }); len(got) != 0 {
					t.Errorf("%s: check %s: %+v, want nothing", c.name, filepath.Base(path), ds)
				}
				continue
			}
			got := findingsWithCode(ds, c.code)
			if len(got) != 1 || got[0].Line != 8 || filepath.Base(got[0].File) != "face.sculpt.yaml" {
				t.Errorf("%s: check %s: %+v, want one %s on line 8 of the sculpt", c.name, filepath.Base(path), ds, c.code)
			}
		}
	}
}

// TestCutThatAShapeOpens checks that a mouth lying in front of the face at rest, which a shape moves into it, is no cut without effect, in kiln check and kiln sculpt, while one no shape brings to the face is.
func TestCutThatAShapeOpens(t *testing.T) {
	for _, c := range []struct {
		move  string
		warns int
	}{{"[0, 0, -0.25]", 0}, {"[0, 0.1, 0]", 1}} {
		dir := t.TempDir()
		sculpt := filepath.Join(dir, "face.sculpt.yaml")
		clitest2.WriteFile(t, sculpt, "version: 1\nresolution: 32\nprimitives:\n  - {name: head, shape: sphere, radius: 0.5}\n  - {name: mouth, shape: ellipsoid, op: subtract, pos: [0, 0, 0.75], radii: [0.2, 0.1, 0.2]}\nshapes:\n  - {name: open, primitives: {mouth: {move: "+c.move+"}}}\n")
		_, checked := checkFindings(t, sculpt)
		_, stdout, _ := clitest1.RunCapture(t, "sculpt", sculpt, "-o", filepath.Join(dir, "face.glb"), "-json")
		var doc struct {
			Diagnostics []diag.Diagnostic `json:"diagnostics"`
		}
		clitest1.DecodeOne(t, stdout, &doc)
		for cmd, ds := range map[string][]diag.Diagnostic{"check": checked, "sculpt": doc.Diagnostics} {
			if got := findingsWithCode(ds, diag.CodeSculptCutUnused); len(got) != c.warns {
				t.Errorf("%s, mouth moved by %s: %+v, want %d sculpt-cut-unused", cmd, c.move, ds, c.warns)
			}
		}
	}
}

const twoMaterialsCAD = `version: 1
materials:
  steel: {color: '#8899aa', metallic: 0.8, roughness: 0.3}
  rubber: {color: '#222222', roughness: 0.9}
parts:
  - {name: a, primitive: box, size: [1, 1, 1], material: steel}
  - {name: b, primitive: box, size: [1, 1, 1], pos: [0.5, 0, 0], material: rubber}
`

// TestHideMaterialsThatMatchNothing checks that kiln assemble and kiln check warn of a hideMaterials entry no material of the model matches, on its line and with the model's materials, and stay silent for one that matches.
func TestHideMaterialsThatMatchNothing(t *testing.T) {
	dir := t.TempDir()
	cad := filepath.Join(dir, "two.cad.yaml")
	clitest2.WriteFile(t, cad, twoMaterialsCAD)
	if code, _, stderr := clitest1.RunCapture(t, "cad", cad, "-o", filepath.Join(dir, "two.glb")); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d\n%s", code, stderr)
	}
	for _, c := range []struct {
		entry string
		warns bool
	}{{"ruber", true}, {"rubber", false}} {
		asm := filepath.Join(dir, c.entry+".assembly.yaml")
		clitest2.WriteFile(t, asm, "version: 1\nparts:\n  - id: b\n    model: two.glb\n    hideMaterials: [steel, "+c.entry+"]\n")
		if !c.warns {
			clitest2.WriteFile(t, asm, "version: 1\nparts:\n  - id: b\n    model: two.glb\n    hideMaterials: ["+c.entry+"]\n")
		}
		code, stdout, stderr := clitest1.RunCapture(t, "assemble", asm, "-o", filepath.Join(dir, "out.glb"), "-json")
		if code != clicore.ExitOK {
			t.Fatalf("assemble: exit %d\n%s", code, stderr)
		}
		var doc struct {
			Diagnostics []diag.Diagnostic `json:"diagnostics"`
		}
		clitest1.DecodeOne(t, stdout, &doc)
		_, checked := checkFindings(t, asm)
		for cmd, ds := range map[string][]diag.Diagnostic{"assemble": doc.Diagnostics, "check": checked} {
			got := findingsWithCode(ds, diag.CodeAssemblyHideUnmatched)
			if !c.warns {
				if len(got) != 0 {
					t.Errorf("%s: %+v for an entry that matches", cmd, got)
				}
				continue
			}
			if len(got) != 1 || got[0].Severity != diag.Warning || got[0].Line != 5 || !strings.Contains(got[0].Message, `"ruber"`) || !strings.Contains(got[0].Message, "steel, rubber") {
				t.Errorf("%s: %+v, want one warning on line 5 with the model's materials", cmd, ds)
			}
		}
	}
}

// TestHideMaterialsOfASeparateGLTF hides a material of a .gltf whose buffers are in a .bin beside it, as most exporters write it.
func TestHideMaterialsOfASeparateGLTF(t *testing.T) {
	dir := t.TempDir()
	cad, glb := filepath.Join(dir, "two.cad.yaml"), filepath.Join(dir, "two.glb")
	clitest2.WriteFile(t, cad, twoMaterialsCAD)
	if code, _, stderr := clitest1.RunCapture(t, "cad", cad, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d\n%s", code, stderr)
	}
	raw, err := os.ReadFile(glb)
	if err != nil {
		t.Fatal(err)
	}
	// A GLB is a 12-byte header and two chunks, each a length, a type and its data: the JSON and the buffer.
	n := binary.LittleEndian.Uint32(raw[12:])
	js, bin := raw[20:20+n], raw[28+n:]
	clitest2.WriteFile(t, filepath.Join(dir, "two parts.gltf"), strings.Replace(string(js), `"buffers":[{`, `"buffers":[{"uri":"two%20parts.bin",`, 1))
	clitest2.WriteFile(t, filepath.Join(dir, "two parts.bin"), string(bin))
	asm := filepath.Join(dir, "body.assembly.yaml")
	clitest2.WriteFile(t, asm, "version: 1\nparts:\n  - {id: b, model: two parts.gltf, hideMaterials: [rubber]}\n")
	code, stdout, stderr := clitest1.RunCapture(t, "assemble", asm, "-o", filepath.Join(dir, "out.glb"), "-json")
	var doc struct {
		Triangles int `json:"triangles"`
	}
	if code != clicore.ExitOK {
		t.Fatalf("assemble: exit %d\n%s", code, stderr)
	}
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Triangles != 12 {
		t.Errorf("%d triangles, want the 12 of the steel box", doc.Triangles)
	}
	if code, ds := checkFindings(t, asm); code != clicore.ExitOK || len(findingsWithCode(ds, diag.CodeAssemblyHideUnmatched)) != 0 {
		t.Errorf("check: exit %d, %+v", code, ds)
	}
}

// TestCheckNamesSourceMaterials checks that kiln check calls the materials of a CAD file, and of an assembly's parts, by their names, as it does those of the model built from it.
func TestCheckNamesSourceMaterials(t *testing.T) {
	dir := t.TempDir()
	cad := filepath.Join(dir, "two.cad.yaml")
	clitest2.WriteFile(t, cad, twoMaterialsCAD)
	glb := filepath.Join(dir, "two.glb")
	if code, _, stderr := clitest1.RunCapture(t, "cad", cad, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d\n%s", code, stderr)
	}
	ofCAD, ofModel := filepath.Join(dir, "cad.assembly.yaml"), filepath.Join(dir, "model.assembly.yaml")
	clitest2.WriteFile(t, ofCAD, "version: 1\nparts:\n  - {id: p, cad: two.cad.yaml}\n")
	clitest2.WriteFile(t, ofModel, "version: 1\nparts:\n  - {id: p, model: two.glb}\n")
	for _, path := range []string{cad, glb, ofCAD, ofModel} {
		_, ds := checkFindings(t, path)
		got := findingsWithCode(ds, diag.CodeCoplanarOverlap)
		if len(got) == 0 {
			t.Errorf("%s: no coplanar-overlap in %+v", filepath.Base(path), ds)
		}
		for _, d := range got {
			if strings.Contains(d.Message, "material_") || !strings.Contains(d.Message, `"steel"`) || !strings.Contains(d.Message, `"rubber"`) {
				t.Errorf("%s: %s", filepath.Base(path), d.Message)
			}
		}
	}
}

// TestCheckNamesSculptMaterials checks that kiln check calls the materials of a sculpt in an assembly by the names kiln sculpt writes.
func TestCheckNamesSculptMaterials(t *testing.T) {
	dir := t.TempDir()
	clitest2.WriteFile(t, filepath.Join(dir, "toy.sculpt.yaml"), "version: 1\nname: toy\nresolution: 32\nmaterials:\n  - {name: skin, color: '#ff0000'}\n  - {name: cloth, color: '#00ff00'}\nprimitives:\n  - {shape: box, size: [1, 1, 1], k: 0, material: skin}\n  - {shape: box, size: [1, 1, 1], k: 0, pos: [0.5, 0, 0], material: cloth}\n")
	path := filepath.Join(dir, "toys.assembly.yaml")
	clitest2.WriteFile(t, path, "version: 1\nparts:\n  - {id: s, sculpt: toy.sculpt.yaml}\n  - {id: t, sculpt: toy.sculpt.yaml, pos: [0, 0.3, 0]}\n")
	_, ds := checkFindings(t, path)
	got := findingsWithCode(ds, diag.CodeCoplanarOverlap)
	if len(got) == 0 {
		t.Errorf("no coplanar-overlap in %+v", ds)
	}
	for _, d := range got {
		if strings.Contains(d.Message, "material_") || !strings.Contains(d.Message, `"toy_skin"`) && !strings.Contains(d.Message, `"toy_cloth"`) {
			t.Error(d.Message)
		}
	}
}

// threadedBolt is an M8 thread with two flats, cut to length by a boolean, which leaves triangles without area where it grazes the helix.
const threadedBolt = `version: 1
units: mm
parts:
  - name: bolt
    primitive: thread
    size: 8
    length: 30
    ops:
      - {op: intersect, part: {primitive: box, size: [20, 20.05, 7.3], pos: [0, 0.37, 0]}}
`

// smallThreadedBolt is an M3 one, with corners nearer each other than the distance a weld joins.
var smallThreadedBolt = strings.NewReplacer("size: 8", "size: 3", "length: 30", "length: 8", "7.3], pos: [0, 0.37, 0]", "2.6], pos: [0, 0.1, 0]").Replace(threadedBolt)

// TestMeshcleanKeepsAThreadClosed cleans a threaded bolt, as a .glb and as a millimetre .stl, in every way meshclean has and with glbopt: the triangles without area must go and the surface stay closed, whatever hard edges run through it.
func TestMeshcleanKeepsAThreadClosed(t *testing.T) {
	for size, src := range map[string]string{"M8": threadedBolt, "M3": smallThreadedBolt} {
		dir := t.TempDir()
		cad := filepath.Join(dir, "bolt.cad.yaml")
		clitest2.WriteFile(t, cad, src)
		for _, name := range []string{"bolt.glb", "bolt.stl"} {
			in := filepath.Join(dir, name)
			if code, _, stderr := clitest1.RunCapture(t, "cad", cad, "-o", in); code != clicore.ExitOK {
				t.Fatalf("cad: exit %d\n%s", code, stderr)
			}
			_, before := checkFindings(t, in, "-no-degenerate", "-require-whole-watertight")
			if len(findingsWithCode(before, diag.CodeAssetTopology)) == 0 || len(findingsWithCode(before, diag.CodeAssetNotWatertight)) != 0 {
				t.Fatalf("%s %s before: %+v, want triangles without area in a closed surface", size, name, before)
			}
			for _, args := range [][]string{{"meshclean"}, {"meshclean", "-ignore-seams"}, {"meshclean", "-all"}, {"glbopt"}} {
				out := filepath.Join(dir, "clean.glb")
				if code, _, stderr := clitest1.RunCapture(t, append(args, in, "-o", out)...); code != clicore.ExitOK {
					t.Fatalf("%v: exit %d\n%s", args, code, stderr)
				}
				if code, ds := checkFindings(t, out, "-no-degenerate", "-require-whole-watertight", "-no-nonmanifold"); code != clicore.ExitOK {
					t.Errorf("%s %s after %v: %+v", size, name, args, ds)
				}
			}
		}
	}
}

// TestLodpackKeepsAThreadClosed checks that kiln lodpack, whose repair strips triangles without area too, leaves a threaded bolt closed.
func TestLodpackKeepsAThreadClosed(t *testing.T) {
	for size, src := range map[string]string{"M8": threadedBolt, "M3": smallThreadedBolt} {
		dir := t.TempDir()
		cad, in := filepath.Join(dir, "bolt.cad.yaml"), filepath.Join(dir, "bolt.glb")
		clitest2.WriteFile(t, cad, src)
		for _, args := range [][]string{{"cad", cad, "-o", in}, {"lodpack", in, "-out-dir", dir, "-lods", "1", "-skip-icon", "-collider", "none"}} {
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("%s: exit %d\n%s", args[0], code, stderr)
			}
		}
		if code, ds := checkFindings(t, filepath.Join(dir, "mesh_lod0.glb"), "-no-degenerate", "-require-whole-watertight", "-no-nonmanifold"); code != clicore.ExitOK {
			t.Errorf("%s: %+v", size, ds)
		}
	}
}

// TestDegenerateFixFitsTheFile checks that the fix for triangles without area tells the owner of a source file to build it first, since kiln meshclean edits models only.
func TestDegenerateFixFitsTheFile(t *testing.T) {
	dir := t.TempDir()
	cad, glb := filepath.Join(dir, "bolt.cad.yaml"), filepath.Join(dir, "bolt.glb")
	clitest2.WriteFile(t, cad, threadedBolt)
	if code, _, stderr := clitest1.RunCapture(t, "cad", cad, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("cad: exit %d\n%s", code, stderr)
	}
	for path, source := range map[string]bool{cad: true, glb: false} {
		_, ds := checkFindings(t, path, "-no-degenerate")
		got := findingsWithCode(ds, diag.CodeAssetTopology)
		if len(got) != 1 || !strings.Contains(got[0].Fix, "kiln meshclean") || strings.Contains(got[0].Fix, "build the file with kiln cad") != source {
			t.Errorf("%s: %+v", filepath.Base(path), ds)
		}
	}
}

// TestCleanupKeepsObjectsAtRestScaleZero cleans models with an object an animation pops up from scale 0 and with ones scaled flat: their triangles have no area in the rest pose, and must stay.
func TestCleanupKeepsObjectsAtRestScaleZero(t *testing.T) {
	data := filepath.Join("..", "formats", "blend", "testdata")
	out := filepath.Join(t.TempDir(), "out.glb")
	for _, c := range []struct{ path, tris string }{
		{filepath.Join(data, "pose_b52_clips.glb"), "tris 48->48"},
		{filepath.Join(data, "pose_b52.glb"), "tris 48->48"},
		{filepath.Join(data, "deform", "zeroscale_b52.glb"), "tris 36->36"},
	} {
		for _, cmd := range []string{"meshclean", "glbopt"} {
			if code, stdout, stderr := clitest1.RunCapture(t, cmd, c.path, "-o", out); code != clicore.ExitOK || !strings.Contains(stdout, c.tris) {
				t.Errorf("%s %s: exit %d, want %s\n%s%s", cmd, filepath.Base(c.path), code, c.tris, stdout, stderr)
			}
		}
	}
}

// TestStockThreadHasNoTriangleWithoutArea holds a plain ISO thread to the checks a game asset is held to, straight from its source.
func TestStockThreadHasNoTriangleWithoutArea(t *testing.T) {
	cad := filepath.Join(t.TempDir(), "shank.cad.yaml")
	clitest2.WriteFile(t, cad, "version: 1\nunits: mm\nparts:\n  - {name: shank, primitive: thread, size: 8, length: 30}\n")
	code, ds := checkFindings(t, cad, "-no-degenerate", "-require-whole-watertight", "-no-nonmanifold", "-print", "sla")
	if code != clicore.ExitOK || len(findingsWithCode(ds, diag.CodeCADGeometry)) != 0 {
		t.Errorf("exit %d: %+v, want no error and no thin wall", code, ds)
	}
}

// TestFineThreadExportsClosed builds threads whose profile is only a few cells of the exported mesh's grid high, where clearing the cut's slivers must not leave a surface that pinches once written.
func TestFineThreadExportsClosed(t *testing.T) {
	for _, th := range []string{"size: 0.3, pitch: 0.08, length: 1", "size: 0.4, pitch: 0.1, length: 1", "size: 0.8, pitch: 0.2, length: 2.3", "size: 1, pitch: 0.25, length: 2.3"} {
		cad := filepath.Join(t.TempDir(), "screw.cad.yaml")
		clitest2.WriteFile(t, cad, "version: 1\nunits: mm\nparts:\n  - {name: screw, primitive: thread, "+th+"}\n")
		if code, ds := checkFindings(t, cad, "-require-whole-watertight", "-no-nonmanifold"); code != clicore.ExitOK {
			t.Errorf("%s: exit %d: %+v", th, code, ds)
		}
	}
}
