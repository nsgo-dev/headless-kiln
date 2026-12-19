package clitests7

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// skinnedRestBounds loads the model at path into a one-object scene and returns the world bounds of its skinned parts at rest, each vertex skinned by its joints' world matrices times their inverse bind matrices (Skin.JointMatrices), together with the number of skinned parts.
func skinnedRestBounds(t *testing.T, path string) (math3d.AABB, int) {
	t.Helper()
	dir := filepath.Dir(path)
	yaml := fmt.Sprintf("version: 4\nname: check\nlayers:\n  - name: main\n    objects:\n      - id: m\n        model: %q\n", filepath.Base(path))
	sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "_check.scene.yaml"), []byte(yaml), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %+v", path, err, ds)
	}
	box := math3d.AABBEmpty()
	parts := 0
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		jm := d.Skin.JointMatrices(nil, nil)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil {
				continue
			}
			parts++
			for v, pos := range p.Mesh.Positions {
				sp, _ := render3d.SkinVertex(pos, math3d.Vec3{}, p.Skin.Joints[v], p.Skin.Weights[v], jm)
				box = box.ExpandPoint(sp)
			}
		}
	}
	return box, parts
}

// assertSkinnedPBRGLB checks that the GLB at path still holds the three-joint skin on every primitive, with normalised weights, and the normal and ORM maps.
func assertSkinnedPBRGLB(t *testing.T, path string) {
	t.Helper()
	gdoc, err := gltf.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatalf("gltf.LoadFS(%s): %v", path, err)
	}
	if len(gdoc.Skins) != 1 || len(gdoc.Skins[0].Joints) != 3 {
		t.Fatalf("%s: skins = %d, want one skin with 3 joints", path, len(gdoc.Skins))
	}
	prims := 0
	for _, m := range gdoc.Meshes {
		for _, prim := range m.Primitives {
			prims++
			n := len(prim.Positions)
			if n == 0 || len(prim.Joints0) != n || len(prim.Weights0) != n {
				t.Fatalf("%s: primitive JOINTS_0/WEIGHTS_0 = %d/%d for %d vertices", path, len(prim.Joints0), len(prim.Weights0), n)
			}
			for v := range n {
				for _, j := range prim.Joints0[v] {
					if j >= 3 {
						t.Fatalf("%s: vertex %d joint %d out of range", path, v, j)
					}
				}
				w := prim.Weights0[v]
				if s := float64(w.X) + float64(w.Y) + float64(w.Z) + float64(w.W); math.Abs(s-1) > 1e-4 {
					t.Fatalf("%s: vertex %d weights sum %v, want 1", path, v, s)
				}
			}
		}
	}
	if prims == 0 {
		t.Fatalf("%s: no primitives", path)
	}
	if len(gdoc.Materials) != 1 {
		t.Fatalf("%s: materials = %d, want 1", path, len(gdoc.Materials))
	}
	if mat := gdoc.Materials[0]; mat.NormalTexture == nil || mat.MetallicRoughnessTexture == nil || mat.OcclusionTexture == nil {
		t.Errorf("%s: material lost its normal or ORM map: %+v", path, mat)
	}
}

// gltfJointPositions returns the rest world position of each joint of the first skin of the GLB at path.
func gltfJointPositions(t *testing.T, path string) []math3d.Vec3 {
	t.Helper()
	gdoc, err := gltf.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := gdoc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	var out []math3d.Vec3
	for _, j := range gdoc.Skins[0].Joints {
		w := gdoc.Nodes[j].WorldMatrix
		out = append(out, math3d.Vec3{X: w[12], Y: w[13], Z: w[14]})
	}
	return out
}

func assertBoundsNear(t *testing.T, label string, got, want math3d.AABB, tol float64) {
	t.Helper()
	g := [6]float32{got.Min.X, got.Min.Y, got.Min.Z, got.Max.X, got.Max.Y, got.Max.Z}
	w := [6]float32{want.Min.X, want.Min.Y, want.Min.Z, want.Max.X, want.Max.Y, want.Max.Z}
	for k := range 6 {
		if math.Abs(float64(g[k]-w[k])) > tol {
			t.Errorf("%s: bounds %v, want %v within %g", label, got, want, tol)
			return
		}
	}
}

func boxAABB(b *scenecore4.Box) math3d.AABB {
	return math3d.AABB{
		Min: math3d.Vec3{X: float32(b.Min[0]), Y: float32(b.Min[1]), Z: float32(b.Min[2])},
		Max: math3d.Vec3{X: float32(b.Max[0]), Y: float32(b.Max[1]), Z: float32(b.Max[2])},
	}
}

// TestMeshKeepsSkinsAndPBRMapsCLI runs kiln mesh over an envelope-skinned scene and over the glTF-skinned GLB kiln export makes of it, and checks that every output keeps the skin, its normalised weights and the PBR maps, and that the inverse bind matrices and the rest joints still put the vertices where kiln mesh reports them.
func TestMeshKeepsSkinsAndPBRMapsCLI(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteSkinnedPBRScene(t, dir)
	glbPath := filepath.Join(dir, "skinned.glb")
	if code, _, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", glbPath); code != clicore.ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	inB, parts := skinnedRestBounds(t, glbPath)
	if parts == 0 {
		t.Fatal("exported GLB has no skinned parts")
	}
	inJoints := gltfJointPositions(t, glbPath)

	runMesh := func(in, out string, args ...string) climesh.MeshResult {
		t.Helper()
		full := append([]string{"mesh", in}, args...)
		full = append(full, "-o", out, "-json")
		code, st, stderr := clitest1.RunCapture(t, full...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d, stdout=%s stderr=%s", full, code, st, stderr)
		}
		var mr climesh.MeshResult
		clitest1.DecodeOne(t, st, &mr)
		return mr
	}

	for _, in := range []struct {
		Name, Path string `json:"-" yaml:"-" xml:"-"`
	}{{"envelope", scenePath}, {"gltf", glbPath}} {
		for _, c := range []struct {
			name string
			args []string
			// loose is how far the result's rest bounds may move from the input's; 0 means the normalised box below.
			loose float64
		}{
			{"smooth", []string{"-smooth", "3"}, 0.1},
			{"subdivide", []string{"-subdivide", "1"}, 0.1},
			{"decimate", []string{"-decimate", "0.5"}, 0.1},
			{"taper", []string{"-taper", "y:-0.3"}, 0.1},
			{"normalize", []string{"-center", "-ground", "-normalize-size", "3"}, 0},
		} {
			label := in.Name + "/" + c.name
			out := filepath.Join(dir, in.Name+"-"+c.name+".glb")
			mr := runMesh(in.Path, out, c.args...)
			assertSkinnedPBRGLB(t, out)
			got, _ := skinnedRestBounds(t, out)
			if mr.Bounds == nil {
				t.Fatalf("%s: no bounds reported", label)
			}
			// The exported skin reproduces the rest pose kiln mesh computed.
			assertBoundsNear(t, label+" reported", got, boxAABB(mr.Bounds), 1e-3)
			if c.loose > 0 {
				assertBoundsNear(t, label+" vs input", got, inB, c.loose)
				continue
			}
			sz := inB.Size()
			s := 3 / max(sz.X, sz.Y, sz.Z)
			half := sz.Scale(s * 0.5)
			want := math3d.AABB{Min: math3d.Vec3{X: -half.X, Y: 0, Z: -half.Z}, Max: math3d.Vec3{X: half.X, Y: 2 * half.Y, Z: half.Z}}
			assertBoundsNear(t, label, got, want, 1e-3)
			// The joints moved with the vertices, so a pose bends the normalised body about the scaled skeleton.
			offset := math3d.Vec3{X: -inB.Center().X * s, Y: -inB.Min.Y * s, Z: -inB.Center().Z * s}
			outJoints := gltfJointPositions(t, out)
			for i, p := range inJoints {
				w := p.Scale(s).Add(offset)
				if d := outJoints[i].Sub(w); d.Len() > 1e-3 {
					t.Errorf("%s: joint %d at %v, want %v", label, i, outJoints[i], w)
				}
			}
		}

		lodDir := filepath.Join(dir, in.Name+"-lods")
		mr := runMesh(in.Path, lodDir, "-lods", "1,0.5")
		if len(mr.LODs) != 2 {
			t.Fatalf("%s lods = %+v, want 2", in.Name, mr.LODs)
		}
		// Both levels sit in one file, every primitive skinned, and NSGo Game attaches the coarser one to the skinned part.
		assertSkinnedPBRGLB(t, mr.File)
		got, _ := skinnedRestBounds(t, mr.File)
		assertBoundsNear(t, in.Name+" lods", got, inB, 1e-3)
		side := clitest2.ReadSidecar(t, mr.ImportSidecar)
		levels := clitest4.EngineLODLevels(t, filepath.Dir(mr.File), filepath.Base(mr.File), side.Model.LODs)
		if slices.Max(slices.Collect(maps.Values(levels))) != 2 {
			t.Errorf("%s lods: NSGo Game draws %v levels per node, want the skinned part's 2", in.Name, levels)
		}
		gdoc, err := gltf.LoadFS(os.DirFS(filepath.Dir(mr.File)), filepath.Base(mr.File))
		if err != nil {
			t.Fatal(err)
		}
		skinnedLOD1 := false
		for _, n := range gdoc.Nodes {
			skinnedLOD1 = skinnedLOD1 || (strings.HasSuffix(n.Name, "_LOD1") && n.Skin >= 0 && n.Mesh >= 0)
		}
		if !skinnedLOD1 {
			t.Errorf("%s lods: no skinned _LOD1 node", in.Name)
		}
	}

	// A mirror of a skinned part and an unwrap of a textured part are refused, as one JSON document with the code.
	for _, c := range []struct {
		in   string
		args []string
		flag string
	}{
		{scenePath, []string{"-mirror", "x"}, "-mirror"},
		{glbPath, []string{"-mirror", "x"}, "-mirror"},
		{scenePath, []string{"-unwrap-uv"}, "-unwrap-uv"},
		{glbPath, []string{"-smooth", "1", "-unwrap-uv"}, "-unwrap-uv"},
	} {
		full := append([]string{"mesh", c.in}, c.args...)
		full = append(full, "-o", filepath.Join(dir, "refused.glb"), "-json")
		code, st, _ := clitest1.RunCapture(t, full...)
		if code != clicore.ExitFailed {
			t.Fatalf("%v: exit %d, want %d", full, code, clicore.ExitFailed)
		}
		var mr climesh.MeshResult
		clitest1.DecodeOne(t, st, &mr)
		found := false
		for _, d := range mr.Diagnostics {
			if d.Code == diag.CodeMeshModifierUnsupported && d.Severity == diag.Error && strings.Contains(d.Fix, c.flag) {
				found = true
			}
		}
		if !found {
			t.Errorf("%v: diagnostics %+v, want %s naming %s", full, mr.Diagnostics, diag.CodeMeshModifierUnsupported, c.flag)
		}
		// -only is a usage error on model inputs, so only a scene input's fix may suggest it.
		for _, d := range mr.Diagnostics {
			if d.Code == diag.CodeMeshModifierUnsupported && strings.Contains(d.Fix, "-only") != (c.in == scenePath) {
				t.Errorf("%v: fix %q, want -only suggested for scene inputs only", full, d.Fix)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "refused.glb")); !os.IsNotExist(err) {
		t.Errorf("a refused run wrote its output: %v", err)
	}

	// OBJ keeps the rest pose but warns that it drops the skin and the maps.
	objPath := filepath.Join(dir, "skinned.obj")
	mr := runMesh(scenePath, objPath, "-smooth", "1")
	var skinWarn, mapWarn bool
	for _, d := range mr.Diagnostics {
		if d.Code != diag.CodeExportAttributeDropped || d.Severity != diag.Warning || d.Object != "body" {
			continue
		}
		skinWarn = skinWarn || strings.Contains(d.Message, "skin")
		mapWarn = mapWarn || strings.Contains(d.Message, "normal")
	}
	if !skinWarn || !mapWarn {
		t.Errorf("obj diagnostics = %+v, want export-attribute-dropped warnings for body's skin and normal map", mr.Diagnostics)
	}
	pos, _ := clitest3.ReadOBJ(t, objPath)
	objB := math3d.AABBEmpty()
	for _, p := range pos {
		objB = objB.ExpandPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	}
	assertBoundsNear(t, "obj", objB, boxAABB(mr.Bounds), 1e-3)
	assertBoundsNear(t, "obj vs input", objB, inB, 0.1)
}
