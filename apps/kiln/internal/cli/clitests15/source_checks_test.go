package clitests15

import (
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

func withCode(ds []diag.Diagnostic, code string) []diag.Diagnostic {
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
			got := withCode(ds, c.code)
			if len(got) != 1 || got[0].Line != 8 || filepath.Base(got[0].File) != "face.sculpt.yaml" {
				t.Errorf("%s: check %s: %+v, want one %s on line 8 of the sculpt", c.name, filepath.Base(path), ds, c.code)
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
			got := withCode(ds, diag.CodeAssemblyHideUnmatched)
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
		got := withCode(ds, diag.CodeCoplanarOverlap)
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

// TestMeshcleanKeepsAThreadClosed cleans a threaded bolt, as a .glb and as a millimetre .stl, in every way meshclean has: the triangles without area must go and the surface stay closed, whatever hard edges run through it.
func TestMeshcleanKeepsAThreadClosed(t *testing.T) {
	dir := t.TempDir()
	cad := filepath.Join(dir, "bolt.cad.yaml")
	clitest2.WriteFile(t, cad, threadedBolt)
	for _, name := range []string{"bolt.glb", "bolt.stl"} {
		in := filepath.Join(dir, name)
		if code, _, stderr := clitest1.RunCapture(t, "cad", cad, "-o", in); code != clicore.ExitOK {
			t.Fatalf("cad: exit %d\n%s", code, stderr)
		}
		_, before := checkFindings(t, in, "-no-degenerate", "-require-whole-watertight")
		if len(withCode(before, diag.CodeAssetTopology)) == 0 || len(withCode(before, diag.CodeAssetNotWatertight)) != 0 {
			t.Fatalf("%s before: %+v, want triangles without area in a closed surface", name, before)
		}
		for _, args := range [][]string{nil, {"-ignore-seams"}, {"-all"}} {
			out := filepath.Join(dir, "clean.glb")
			if code, _, stderr := clitest1.RunCapture(t, append([]string{"meshclean", in, "-o", out}, args...)...); code != clicore.ExitOK {
				t.Fatalf("meshclean: exit %d\n%s", code, stderr)
			}
			if code, ds := checkFindings(t, out, "-no-degenerate", "-require-whole-watertight", "-no-nonmanifold"); code != clicore.ExitOK {
				t.Errorf("%s cleaned with %v: %+v", name, args, ds)
			}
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
		got := withCode(ds, diag.CodeAssetTopology)
		if len(got) != 1 || !strings.Contains(got[0].Fix, "kiln meshclean") || strings.Contains(got[0].Fix, "build the file with kiln cad") != source {
			t.Errorf("%s: %+v", filepath.Base(path), ds)
		}
	}
}

// TestStockThreadHasNoTriangleWithoutArea holds a plain ISO thread to the checks a game asset is held to, straight from its source.
func TestStockThreadHasNoTriangleWithoutArea(t *testing.T) {
	cad := filepath.Join(t.TempDir(), "shank.cad.yaml")
	clitest2.WriteFile(t, cad, "version: 1\nunits: mm\nparts:\n  - {name: shank, primitive: thread, size: 8, length: 30}\n")
	code, ds := checkFindings(t, cad, "-no-degenerate", "-require-whole-watertight", "-no-nonmanifold", "-print", "sla")
	if code != clicore.ExitOK || len(withCode(ds, diag.CodeCADGeometry)) != 0 {
		t.Errorf("exit %d: %+v, want no error and no thin wall", code, ds)
	}
}
