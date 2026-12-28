package clitests7

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeFaceCube writes a cube of side 1 whose six faces are meshes of their own, in objects of their own, after edit changed them.
func writeFaceCube(t *testing.T, path string, edit func(faces []render3d.Mesh) []render3d.Mesh) string {
	t.Helper()
	normals := []math3d.Vec3{{Z: 1}, {Z: -1}, {X: 1}, {X: -1}, {Y: 1}, {Y: -1}}
	quads := [][4]math3d.Vec3{
		{{Z: 1}, {X: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {Y: 1, Z: 1}},
		{{X: 1}, {}, {Y: 1}, {X: 1, Y: 1}},
		{{X: 1, Z: 1}, {X: 1}, {X: 1, Y: 1}, {X: 1, Y: 1, Z: 1}},
		{{}, {Z: 1}, {Y: 1, Z: 1}, {Y: 1}},
		{{Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1}, {Y: 1}},
		{{}, {X: 1}, {X: 1, Z: 1}, {Z: 1}},
	}
	var faces []render3d.Mesh
	for i, q := range quads {
		n := normals[i]
		faces = append(faces, render3d.Mesh{Positions: q[:], Normals: []math3d.Vec3{n, n, n, n}, UVs: []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}})
	}
	if edit != nil {
		faces = edit(faces)
	}
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}, Meshes: len(faces), Materials: 1}
	for i, m := range faces {
		name := "face" + string(rune('a'+i))
		n := scene3d.NewNode(name)
		root.AddChild(n)
		b.Objects[name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{Mesh: m, MeshID: uint32(i), Material: scenemodel.Material{Name: "steel", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5}}}})
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestInspectModelTopology checks that inspect -topology reads out what kiln meshinfo and kiln manifold printed of a model, whose parts they welded together.
func TestInspectModelTopology(t *testing.T) {
	path := writeFaceCube(t, filepath.Join(t.TempDir(), "cube.glb"), nil)
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", path, "-topology", "-json")
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || doc.ModelTopology == nil {
		t.Fatalf("inspect -topology (exit %d): %s", code, stderr)
	}
	want := scenetopology.ModelTopology{Parts: 6, Vertices: 24, UniqueVertices: 8, Triangles: 12, Edges: 18, Shells: 1, EulerCharacteristic: 2, SurfaceArea: 6, Volume: 1, Watertight: true, Manifold: true, HasNormals: true, HasUVs: true}
	if *doc.ModelTopology != want {
		t.Errorf("modelTopology:\ngot  %+v\nwant %+v", *doc.ModelTopology, want)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if a := doc.Scene.Asset; doc.Scene.FileBytes != fi.Size() || a.Materials != 1 || len(a.MaterialNames) != 1 || a.MaterialNames[0] != "steel" || doc.Scene.WorldBounds.Max[0] != 1 {
		t.Errorf("file and asset: %d bytes, %+v", doc.Scene.FileBytes, a)
	}
	if _, stdout, _ := clitest1.RunCapture(t, "inspect", path, "-topology"); !strings.Contains(stdout, "topology (all meshes welded): 24 vertices (8 unique, 0 not finite), 12 triangles (0 degenerate, 0 duplicate), 18 edges (0 boundary, 0 non-manifold, 0 inconsistent), watertight true, manifold true, shells 1, euler 2") {
		t.Errorf("inspect -topology text:\n%s", stdout)
	}
}

// TestCheckWholeModelGates holds the gates of kiln meshinfo and kiln manifold -strict to the models they passed and failed.
func TestCheckWholeModelGates(t *testing.T) {
	dir := t.TempDir()
	type faces = []render3d.Mesh
	models := map[string]string{
		"cube": writeFaceCube(t, filepath.Join(dir, "cube.glb"), nil),
		"open": writeFaceCube(t, filepath.Join(dir, "open.glb"), func(f faces) faces { return f[1:] }),
		"flipped": writeFaceCube(t, filepath.Join(dir, "flipped.glb"), func(f faces) faces {
			f[4].Indices = []uint32{0, 2, 1, 0, 3, 2}
			return f
		}),
		"doubled": writeFaceCube(t, filepath.Join(dir, "doubled.glb"), func(f faces) faces {
			f[0].Indices = append(f[0].Indices, 0, 1, 2)
			return f
		}),
		"degenerate": writeFaceCube(t, filepath.Join(dir, "degenerate.glb"), func(f faces) faces {
			f[0].Indices = append(f[0].Indices, 0, 0, 1)
			return f
		}),
		"narrow": writeFaceCube(t, filepath.Join(dir, "narrow.glb"), func(f faces) faces {
			f[0].Positions = append(f[0].Positions, math3d.Vec3{X: 1e-6, Z: 1})
			f[0].Normals = append(f[0].Normals, f[0].Normals[0])
			f[0].UVs = append(f[0].UVs, f[0].UVs[0])
			f[0].Indices = append(f[0].Indices, 0, 4, 2)
			return f
		}),
		"tiled": writeFaceCube(t, filepath.Join(dir, "tiled.glb"), func(f faces) faces {
			f[0].UVs[2].X = 1.5
			return f
		}),
	}
	for _, tc := range []struct {
		flag string
		code string
		fail []string
	}{
		{"-require-whole-watertight", "asset-not-watertight", []string{"open", "flipped", "doubled"}},
		{"-no-nonmanifold", "asset-topology", []string{"doubled"}},
		{"-no-degenerate", "asset-topology", []string{"degenerate", "narrow"}},
		{"-require-unit-uv", "asset-uv-bounds", []string{"tiled"}},
	} {
		for name, path := range models {
			want := clicore.ExitOK
			for _, f := range tc.fail {
				if f == name {
					want = clicore.ExitFailed
				}
			}
			code, stdout, stderr := clitest1.RunCapture(t, "check", path, tc.flag)
			if code != want || strings.Contains(stdout, "error "+tc.code) != (want == clicore.ExitFailed) {
				t.Errorf("check %s.glb %s: exit %d, want %d\n%s%s", name, tc.flag, code, want, stdout, stderr)
			}
		}
	}
	if code, stdout, _ := clitest1.RunCapture(t, "check", models["cube"], "-require-watertight"); code != clicore.ExitFailed || !strings.Contains(stdout, "facea") {
		t.Errorf("-require-watertight judges each object alone, and a face is open (exit %d):\n%s", code, stdout)
	}
	// kiln manifold -repair is what meshclean does.
	for _, name := range []string{"doubled", "degenerate", "narrow"} {
		out := filepath.Join(dir, name+"-clean.glb")
		if code, _, stderr := clitest1.RunCapture(t, "meshclean", models[name], "-o", out); code != clicore.ExitOK {
			t.Fatalf("meshclean %s.glb: exit %d: %s", name, code, stderr)
		}
		if code, stdout, _ := clitest1.RunCapture(t, "check", out, "-require-whole-watertight", "-no-nonmanifold", "-no-degenerate"); code != clicore.ExitOK {
			t.Errorf("check %s after meshclean: exit %d\n%s", name, code, stdout)
		}
	}
}

// TestCheckModelSaysWhatItChecked holds kiln check of a finished model with no flags to a warning on its triangles without area and vertices that are not finite, and to a last line, and a list in the JSON document, of what it did and did not check.
func TestCheckModelSaysWhatItChecked(t *testing.T) {
	dir := t.TempDir()
	type faces = []render3d.Mesh
	clean := writeFaceCube(t, filepath.Join(dir, "clean.glb"), nil)
	flat := writeFaceCube(t, filepath.Join(dir, "flat.glb"), func(f faces) faces {
		f[0].Indices = append(f[0].Indices, 0, 0, 1)
		return f
	})
	const (
		checked   = "checked: loading, zero-area triangles, non-finite vertices, z-fighting"
		unchecked = "not checked: holes (-require-whole-watertight), non-manifold edges (-no-nonmanifold), missing UVs (-require-uv), UVs outside 0..1 (-require-unit-uv), PBR values (-pbr-ranges), ground contact (-require-grounded), a platform's budget (-budget)"
		warning   = "warning asset-topology: 1 of 13 triangles have no area"
	)
	code, stdout, stderr := clitest1.RunCapture(t, "check", clean)
	if want := "ok; " + checked + "; " + unchecked + "\n"; code != clicore.ExitOK || stdout != want || stderr != "" {
		t.Errorf("check of a clean model: exit %d\ngot  %swant %s%s", code, stdout, want, stderr)
	}
	code, stdout, _ = clitest1.RunCapture(t, "check", flat)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if code != clicore.ExitOK || len(lines) != 2 || !strings.HasPrefix(lines[0], flat+": "+warning) || lines[1] != "ok, 1 warning; "+checked+"; "+unchecked {
		t.Errorf("check of a model with a flat triangle: exit %d\n%s", code, stdout)
	}
	// The gate reports the same triangles once, as an error, and a failed check has no line that says ok.
	code, stdout, _ = clitest1.RunCapture(t, "check", flat, "-no-degenerate")
	if code != clicore.ExitFailed || strings.Count(stdout, "asset-topology") != 1 || !strings.Contains(stdout, "error asset-topology") || strings.Contains(stdout, "checked") {
		t.Errorf("check -no-degenerate: exit %d\n%s", code, stdout)
	}
	// A preset judges the most of them itself, and still warns of flat triangles.
	code, stdout, _ = clitest1.RunCapture(t, "check", flat, "-budget", "desktop")
	if code != clicore.ExitOK || !strings.Contains(stdout, warning) || !strings.HasSuffix(stdout, "UVs outside 0..1, PBR values, a platform's budget; not checked: holes (-require-whole-watertight), ground contact (-require-grounded)\n") {
		t.Errorf("check -budget desktop: exit %d\n%s", code, stdout)
	}

	var doc cliassemble3.CheckResult
	code, stdout, _ = clitest1.RunCapture(t, "check", flat, "-require-uv", "-json")
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Severity != diag.Warning || doc.Diagnostics[0].File != flat {
		t.Errorf("check -json: exit %d, %+v", code, doc.Diagnostics)
	}
	if !slices.Contains(doc.Checked, "missing UVs") || len(doc.NotChecked) != 6 || doc.NotChecked[0] != (clispatial.Unchecked{What: "holes", Flag: "-require-whole-watertight"}) {
		t.Errorf("check -json: checked %q, notChecked %+v", doc.Checked, doc.NotChecked)
	}

	// Several files get one line for all, and a broken one no claim about its geometry.
	code, stdout, _ = clitest1.RunCapture(t, "check", clean, flat)
	if code != clicore.ExitOK || !strings.HasSuffix(stdout, "\nok, 1 warning; "+checked+"; "+unchecked+"\n") || strings.Count(stdout, "not checked") != 1 {
		t.Errorf("check of two models: exit %d\n%s", code, stdout)
	}
	junk := clitest1.WriteTestFile(t, filepath.Join(dir, "junk.glb"), "hello\n")
	_, stdout, _ = clitest1.RunCapture(t, "check", junk, "-json")
	if strings.Contains(stdout, `"checked"`) || strings.Contains(stdout, `"notChecked"`) {
		t.Errorf("check of a file that is no model says what it checked:\n%s", stdout)
	}
}

// TestCheckSourceSaysZeroAreaIsUnchecked checks that kiln check of a source file, whose triangles are not those of the file it builds, names -no-degenerate among what it did not check, and that a scene gets no such list.
func TestCheckSourceSaysZeroAreaIsUnchecked(t *testing.T) {
	cad := clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "box.cad.yaml"), "version: 1\nunits: mm\nmaterials: {alu: {color: '#b0b8c0'}}\nparts:\n  - {name: box, material: alu, primitive: box, size: [20, 20, 20]}\n")
	code, stdout, stderr := clitest1.RunCapture(t, "check", cad)
	if code != clicore.ExitOK || !strings.Contains(stdout, "ok; checked: the build, z-fighting; not checked: zero-area triangles (-no-degenerate), holes (") {
		t.Errorf("check of a CAD file: exit %d\n%s%s", code, stdout, stderr)
	}
	code, stdout, _ = clitest1.RunCapture(t, "check", filepath.Join("testdata", "spin.scene.yaml"), "-json")
	if code != clicore.ExitOK || strings.Contains(stdout, `"notChecked"`) {
		t.Errorf("check of a scene: exit %d\n%s", code, stdout)
	}
	if _, stdout, _ = clitest1.RunCapture(t, "check", filepath.Join("testdata", "spin.scene.yaml")); strings.Contains(stdout, "not checked") {
		t.Errorf("check of a scene:\n%s", stdout)
	}
}

// TestCheckWholeWatertightFix holds that the fix names kiln cap only for a model with open borders, not for one whose closed parts touch.
func TestCheckWholeWatertightFix(t *testing.T) {
	dir := t.TempDir()
	crate, barrel := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "barrel.glb")
	for kind, out := range map[string]string{"crate": crate, "barrel": barrel} {
		if code, stdout, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-o", out); code != clicore.ExitOK {
			t.Fatalf("gen mesh %s: exit %d %s%s", kind, code, stdout, stderr)
		}
	}
	for in, open := range map[string]bool{crate: false, barrel: true} {
		_, stdout, stderr := clitest1.RunCapture(t, "check", in, "-require-whole-watertight")
		s := stdout + stderr
		if !strings.Contains(s, "asset-not-watertight") || strings.Contains(s, "close open borders with kiln cap") != open || strings.Contains(s, "separate parts that only touch") == open {
			t.Errorf("%s: %s", filepath.Base(in), s)
		}
	}
}
