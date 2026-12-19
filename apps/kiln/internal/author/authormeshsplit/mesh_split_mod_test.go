package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func msplModTestCube(center math3d.Vec3, half float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	h := half
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, math3d.Vec3{
				X: f.p[i].X + center.X,
				Y: f.p[i].Y + center.Y,
				Z: f.p[i].Z + center.Z,
			})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i & 1), Y: float32((i >> 1) & 1)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func msplModTestSingleTri(a, b, c math3d.Vec3) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{a, b, c},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}
}

func msplModTestCombineMeshes(meshes ...render3d.Mesh) render3d.Mesh {
	var out render3d.Mesh
	for _, m := range meshes {
		base := uint32(len(out.Positions))
		out.Positions = append(out.Positions, m.Positions...)
		out.Normals = append(out.Normals, m.Normals...)
		out.UVs = append(out.UVs, m.UVs...)
		for _, idx := range m.Indices {
			out.Indices = append(out.Indices, base+idx)
		}
	}
	return out
}

func msplModTestWriteBuiltGLB(t *testing.T, dir, name string, parts []scenemodel.Part) string {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kit")
	_ = root.AddChild(node)
	aabb := math3d.AABBEmpty()
	for i := range parts {
		if parts[i].MeshID == 0 {
			parts[i].MeshID = uint32(i + 1)
		}
		if parts[i].MaterialID == 0 {
			parts[i].MaterialID = uint32(i + 1)
		}
		for _, p := range parts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(p)
		}
	}
	node.SetLocalBounds(aabb)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kit",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	outPath := filepath.Join(dir, name)
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", outPath, err)
	}
	return outPath
}

func msplModAssertValidGLB(t *testing.T, path string) *gltf.Document {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s): %v", path, err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("%s: expected at least 1 mesh in loaded GLB", path)
	}
	return doc
}

func TestMeshSplitModLooseAndRecenter(t *testing.T) {
	dir := t.TempDir()
	// Two spatially disconnected hard-edged cubes in a single primitive.
	c1 := msplModTestCube(math3d.Vec3{X: 4, Y: 2, Z: -3}, 0.5)
	c2 := msplModTestCube(math3d.Vec3{X: -2, Y: 5, Z: 1}, 0.5)
	combined := msplModTestCombineMeshes(c1, c2)

	inPath := msplModTestWriteBuiltGLB(t, dir, "kit.glb", []scenemodel.Part{{
		Mesh:     combined,
		Material: scenemodel.Material{Name: "Stone", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.8},
	}})

	t.Run("loose without recenter", func(t *testing.T) {
		outDir := filepath.Join(dir, "loose")
		opts := DefaultMeshSplitModOptions()
		opts.Mode = "loose"
		rep, err := SplitMeshGLB(inPath, outDir, opts)
		if err != nil {
			t.Fatalf("SplitMeshGLB: %v", err)
		}
		if rep.Mode != "loose" || rep.InputTriangles != 24 || rep.PartCount != 2 || rep.SkippedParts != 0 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		// Equal triangle counts (12 each) -> sorted by center X ascending: -2 then 4.
		wantFiles := []string{"kit_000.glb", "kit_001.glb"}
		wantCenterX := []float64{-2, 4}
		for i, p := range rep.Parts {
			if p.Index != i {
				t.Errorf("part[%d].Index = %d, want %d", i, p.Index, i)
			}
			if p.Filename != wantFiles[i] {
				t.Errorf("part[%d].Filename = %q, want %q", i, p.Filename, wantFiles[i])
			}
			if p.Triangles != 12 {
				t.Errorf("part[%d].Triangles = %d, want 12", i, p.Triangles)
			}
			if p.Vertices != 24 {
				t.Errorf("part[%d].Vertices = %d, want 24", i, p.Vertices)
			}
			if p.FileBytes <= 0 {
				t.Errorf("part[%d].FileBytes = %d, want > 0", i, p.FileBytes)
			}
			cx := (p.BoundsMin[0] + p.BoundsMax[0]) * 0.5
			if math.Abs(cx-wantCenterX[i]) > 1e-4 {
				t.Errorf("part[%d] center X = %v, want %v", i, cx, wantCenterX[i])
			}
			msplModAssertValidGLB(t, filepath.Join(outDir, p.Filename))
		}
	})

	t.Run("loose with recenter", func(t *testing.T) {
		outDir := filepath.Join(dir, "recentered")
		opts := DefaultMeshSplitModOptions()
		opts.Mode = "loose"
		opts.Recenter = true
		rep, err := SplitMeshGLB(inPath, outDir, opts)
		if err != nil {
			t.Fatalf("SplitMeshGLB(recenter): %v", err)
		}
		if rep.PartCount != 2 {
			t.Fatalf("PartCount = %d, want 2", rep.PartCount)
		}
		for i, p := range rep.Parts {
			cx := (p.BoundsMin[0] + p.BoundsMax[0]) * 0.5
			cz := (p.BoundsMin[2] + p.BoundsMax[2]) * 0.5
			if math.Abs(cx) > 1e-5 || math.Abs(cz) > 1e-5 {
				t.Errorf("part[%d] recentered X/Z center = (%v, %v), want (0, 0)", i, cx, cz)
			}
			if math.Abs(p.BoundsMin[1]) > 1e-5 {
				t.Errorf("part[%d] recentered Ymin = %v, want 0", i, p.BoundsMin[1])
			}
			if math.Abs(p.BoundsMax[1]-1.0) > 1e-4 {
				t.Errorf("part[%d] recentered Ymax = %v, want 1.0", i, p.BoundsMax[1])
			}
			msplModAssertValidGLB(t, filepath.Join(outDir, p.Filename))
		}
	})
}

func TestMeshSplitModMaterialAndSubmesh(t *testing.T) {
	dir := t.TempDir()
	// Three submeshes: two using "Wood" and one using "Brass" (intentionally unsorted order).
	inPath := msplModTestWriteBuiltGLB(t, dir, "prop.glb", []scenemodel.Part{
		{
			MeshID:     1,
			MaterialID: 1,
			Mesh:       msplModTestCube(math3d.Vec3{X: 0, Y: 0.5, Z: 0}, 0.5),
			Material:   scenemodel.Material{Name: "Wood Plank", BaseColor: math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.1, W: 1}, Roughness: 0.8},
		},
		{
			MeshID:     2,
			MaterialID: 2,
			Mesh:       msplModTestCube(math3d.Vec3{X: 3, Y: 0.5, Z: 0}, 0.5),
			Material:   scenemodel.Material{Name: "Brass Trim", BaseColor: math3d.Vec4{X: 0.8, Y: 0.65, Z: 0.2, W: 1}, Metallic: 0.9, Roughness: 0.25},
		},
		{
			MeshID:     3,
			MaterialID: 1,
			Mesh:       msplModTestCube(math3d.Vec3{X: 6, Y: 0.5, Z: 0}, 0.5),
			Material:   scenemodel.Material{Name: "Wood Plank", BaseColor: math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.1, W: 1}, Roughness: 0.8},
		},
	})

	t.Run("material mode", func(t *testing.T) {
		outDir := filepath.Join(dir, "by_mat")
		opts := DefaultMeshSplitModOptions()
		opts.Mode = "material"
		rep, err := SplitMeshGLB(inPath, outDir, opts)
		if err != nil {
			t.Fatalf("SplitMeshGLB(material): %v", err)
		}
		if rep.PartCount != 2 || rep.InputTriangles != 36 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		// Sorted deterministically by material name: "Brass Trim" then "Wood Plank".
		if rep.Parts[0].Filename != "prop_Brass_Trim.glb" || rep.Parts[0].Triangles != 12 {
			t.Errorf("part[0] = %+v, want prop_Brass_Trim.glb with 12 tris", rep.Parts[0])
		}
		if rep.Parts[1].Filename != "prop_Wood_Plank.glb" || rep.Parts[1].Triangles != 24 {
			t.Errorf("part[1] = %+v, want prop_Wood_Plank.glb with 24 tris", rep.Parts[1])
		}
		for _, p := range rep.Parts {
			msplModAssertValidGLB(t, filepath.Join(outDir, p.Filename))
		}
	})

	t.Run("submesh mode", func(t *testing.T) {
		outDir := filepath.Join(dir, "by_sub")
		opts := DefaultMeshSplitModOptions()
		opts.Mode = "submesh"
		opts.Prefix = "sub"
		rep, err := SplitMeshGLB(inPath, outDir, opts)
		if err != nil {
			t.Fatalf("SplitMeshGLB(submesh): %v", err)
		}
		if rep.PartCount != 3 || rep.InputTriangles != 36 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		wantFiles := []string{"sub_000.glb", "sub_001.glb", "sub_002.glb"}
		for i, p := range rep.Parts {
			if p.Filename != wantFiles[i] || p.Triangles != 12 {
				t.Errorf("part[%d] = %+v, want %s with 12 tris", i, p, wantFiles[i])
			}
			msplModAssertValidGLB(t, filepath.Join(outDir, p.Filename))
		}
	})
}

func TestMeshSplitModMinTrisFilter(t *testing.T) {
	dir := t.TempDir()
	cubeA := msplModTestCube(math3d.Vec3{X: 0, Y: 0.5, Z: 0}, 0.5)
	cubeB := msplModTestCube(math3d.Vec3{X: 5, Y: 0.5, Z: 0}, 0.5)
	debris := msplModTestSingleTri(
		math3d.Vec3{X: 10, Y: 0, Z: 0},
		math3d.Vec3{X: 10.1, Y: 0, Z: 0},
		math3d.Vec3{X: 10, Y: 0.1, Z: 0},
	)
	combined := msplModTestCombineMeshes(cubeA, debris, cubeB)

	inPath := msplModTestWriteBuiltGLB(t, dir, "scene.glb", []scenemodel.Part{{
		Mesh:     combined,
		Material: scenemodel.Material{Name: "Clay", BaseColor: math3d.Vec4{X: 0.7, Y: 0.4, Z: 0.3, W: 1}, Roughness: 0.7},
	}})

	outDir := filepath.Join(dir, "filtered")
	opts := DefaultMeshSplitModOptions()
	opts.Mode = "loose"
	opts.MinTris = 4
	rep, err := SplitMeshGLB(inPath, outDir, opts)
	if err != nil {
		t.Fatalf("SplitMeshGLB(min-tris): %v", err)
	}
	if rep.InputTriangles != 25 || rep.PartCount != 2 || rep.SkippedParts != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	for _, p := range rep.Parts {
		if p.Triangles != 12 {
			t.Errorf("part %s has %d tris, want 12", p.Filename, p.Triangles)
		}
		msplModAssertValidGLB(t, filepath.Join(outDir, p.Filename))
	}
}

func TestMeshSplitModDeterminism(t *testing.T) {
	dir := t.TempDir()
	c1 := msplModTestCube(math3d.Vec3{X: 2, Y: 1, Z: 0}, 0.5)
	c2 := msplModTestCube(math3d.Vec3{X: -3, Y: 2, Z: 4}, 0.75)
	inPath := msplModTestWriteBuiltGLB(t, dir, "det.glb", []scenemodel.Part{{
		Mesh:     msplModTestCombineMeshes(c1, c2),
		Material: scenemodel.Material{Name: "Iron", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.55, W: 1}, Metallic: 0.8, Roughness: 0.35},
	}})

	opts := MeshSplitModOptions{Mode: "loose", Prefix: "det", Recenter: true, MinTris: 1}
	dir1 := filepath.Join(dir, "run1")
	dir2 := filepath.Join(dir, "run2")

	rep1, err := SplitMeshGLB(inPath, dir1, opts)
	if err != nil {
		t.Fatalf("run1: %v", err)
	}
	rep2, err := SplitMeshGLB(inPath, dir2, opts)
	if err != nil {
		t.Fatalf("run2: %v", err)
	}
	if rep1.PartCount != rep2.PartCount {
		t.Fatalf("PartCount mismatch: %d vs %d", rep1.PartCount, rep2.PartCount)
	}
	for i := range rep1.Parts {
		if rep1.Parts[i] != rep2.Parts[i] {
			t.Errorf("part[%d] metadata mismatch:\n  run1=%+v\n  run2=%+v", i, rep1.Parts[i], rep2.Parts[i])
		}
		b1, err := os.ReadFile(filepath.Join(dir1, rep1.Parts[i].Filename))
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(filepath.Join(dir2, rep2.Parts[i].Filename))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b1, b2) {
			t.Errorf("part %s bytes differ between runs (%d vs %d bytes)", rep1.Parts[i].Filename, len(b1), len(b2))
		}
	}
}

func TestMeshSplitModInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := msplModTestWriteBuiltGLB(t, dir, "one.glb", []scenemodel.Part{{
		Mesh:     msplModTestCube(math3d.Vec3{}, 0.5),
		Material: scenemodel.Material{Name: "Mat"},
	}})

	if _, _, err := SplitMeshBuilt(nil, DefaultMeshSplitModOptions()); err == nil {
		t.Error("expected error for nil built scene")
	}
	if _, err := SplitMeshGLB("", filepath.Join(dir, "o"), DefaultMeshSplitModOptions()); err == nil {
		t.Error("expected error for empty input path")
	}
	if _, err := SplitMeshGLB(inPath, "", DefaultMeshSplitModOptions()); err == nil {
		t.Error("expected error for empty outDir")
	}
	if _, err := SplitMeshGLB(inPath, filepath.Join(dir, "o"), MeshSplitModOptions{Mode: "bogus", MinTris: 1}); err == nil {
		t.Error("expected error for invalid mode")
	}
	if _, err := SplitMeshGLB(inPath, filepath.Join(dir, "o"), MeshSplitModOptions{Mode: "loose", MinTris: -2}); err == nil {
		t.Error("expected error for negative min-tris")
	}
	if _, err := SplitMeshGLB(filepath.Join(dir, "missing.glb"), filepath.Join(dir, "o"), DefaultMeshSplitModOptions()); err == nil {
		t.Error("expected error for missing input file")
	}
}
