package authormeshsplit

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// msplitTestHardCube builds a 24-vertex hard-edged cube (4 separate vertices per face, 12 triangles)
// centered at center with half-extent half.
func msplitTestHardCube(center math3d.Vec3, half float32) render3d.Mesh {
	type faceSpec struct {
		n  math3d.Vec3
		p  [4]math3d.Vec3
		uv [4]math3d.Vec2
	}
	h := half
	faces := []faceSpec{
		{
			n:  math3d.Vec3{Z: 1},
			p:  [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		{
			n:  math3d.Vec3{Z: -1},
			p:  [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		{
			n:  math3d.Vec3{X: 1},
			p:  [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		{
			n:  math3d.Vec3{X: -1},
			p:  [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		{
			n:  math3d.Vec3{Y: 1},
			p:  [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
		{
			n:  math3d.Vec3{Y: -1},
			p:  [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}},
			uv: [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		},
	}

	pos := make([]math3d.Vec3, 0, 24)
	nrm := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	idx := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(pos))
		for k := range 4 {
			pos = append(pos, math3d.Vec3{
				X: f.p[k].X + center.X,
				Y: f.p[k].Y + center.Y,
				Z: f.p[k].Z + center.Z,
			})
			nrm = append(nrm, f.n)
			uvs = append(uvs, f.uv[k])
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   idx,
	}
}

func msplitTestAppendMesh(dst *render3d.Mesh, src render3d.Mesh) {
	base := uint32(len(dst.Positions))
	dst.Positions = append(dst.Positions, src.Positions...)
	dst.Normals = append(dst.Normals, src.Normals...)
	dst.UVs = append(dst.UVs, src.UVs...)
	for _, id := range src.Indices {
		dst.Indices = append(dst.Indices, base+id)
	}
}

func msplitTestBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("mesh")
	n.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "mesh",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func msplitTestRoundTripBuilt(t *testing.T, b *scenemodel.Built) *scenemodel.Built {
	t.Helper()
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "input.glb")
	if err := os.WriteFile(glbPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write input.glb: %v", err)
	}
	wrapper := filepath.Join(dir, "_wrap.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("input", "input", "input.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload input.glb: %v", err)
	}
	return sc.Built
}

func TestMeshSplitLooseHardEdgedCubes(t *testing.T) {
	// Combine 3 spatially separated hard-edged cubes (each 24 verts / 12 tris, unshared corner vertices)
	// plus 3 loose unreferenced vertices into a single primitive.
	var combined render3d.Mesh
	centers := []math3d.Vec3{
		{X: 6, Y: 2, Z: 0},
		{X: -4, Y: 1, Z: 3},
		{X: 0, Y: 5, Z: -2},
	}
	for _, c := range centers {
		msplitTestAppendMesh(&combined, msplitTestHardCube(c, 1))
	}
	// Add 3 unused loose vertices to verify unused vertex stripping.
	combined.Positions = append(combined.Positions, math3d.Vec3{X: 100}, math3d.Vec3{X: 101}, math3d.Vec3{X: 102})
	combined.Normals = append(combined.Normals, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
	combined.UVs = append(combined.UVs, math3d.Vec2{}, math3d.Vec2{}, math3d.Vec2{})

	b := msplitTestBuilt(scenemodel.Part{
		MeshID:     1,
		MaterialID: 1,
		Material:   scenemodel.Material{Name: "stone", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}},
		Mesh:       combined,
	})
	loaded := msplitTestRoundTripBuilt(t, b)

	outDir := filepath.Join(t.TempDir(), "out")
	rep, err := SplitBuiltMeshFiles(loaded, outDir, "", MeshSplitOptions{
		Mode:   MeshSplitLoose,
		Prefix: "cubes",
		Input:  "cubes.glb",
	})
	if err != nil {
		t.Fatalf("SplitBuiltMeshFiles: %v", err)
	}
	if rep.PartsCount != 3 {
		t.Fatalf("PartsCount = %d, want 3 (hard-edged cubes must not split into faces)", rep.PartsCount)
	}
	if rep.SkippedParts != 0 {
		t.Fatalf("SkippedParts = %d, want 0", rep.SkippedParts)
	}

	// All 3 cubes have 12 triangles; tie-break sorts by bounding-box center X ascending: -4, 0, 6.
	wantCenterX := []float64{-4, 0, 6}
	for i, p := range rep.Parts {
		if p.Index != i+1 {
			t.Errorf("part[%d].Index = %d, want %d", i, p.Index, i+1)
		}
		if p.Triangles != 12 {
			t.Errorf("part[%d].Triangles = %d, want 12", i, p.Triangles)
		}
		if p.Vertices != 24 {
			t.Errorf("part[%d].Vertices = %d, want 24 (unused vertices stripped)", i, p.Vertices)
		}
		cx := (p.Bounds.Min[0] + p.Bounds.Max[0]) * 0.5
		if math.Abs(cx-wantCenterX[i]) > 1e-4 {
			t.Errorf("part[%d] center X = %v, want %v", i, cx, wantCenterX[i])
		}
		// GLB round-trip check via gltf.Load.
		raw, err := os.ReadFile(filepath.Join(outDir, p.File))
		if err != nil {
			t.Fatalf("read %s: %v", p.File, err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load(%s): %v", p.File, err)
		}
		if len(doc.Meshes) != 1 || len(doc.Materials) != 1 {
			t.Errorf("%s: meshes=%d materials=%d, want 1, 1", p.File, len(doc.Meshes), len(doc.Materials))
		}
	}

	// Verify manifest.json round-trips cleanly.
	mBytes, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var manifest MeshSplitReport
	if err := json.Unmarshal(mBytes, &manifest); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	if manifest.PartsCount != 3 || len(manifest.Parts) != 3 {
		t.Fatalf("manifest partsCount=%d len=%d, want 3", manifest.PartsCount, len(manifest.Parts))
	}
}

func TestMeshSplitRecenterAndOriginalOffset(t *testing.T) {
	var combined render3d.Mesh
	// Cube A: center (-4, 3, 2), half 1 -> bottom-center = (-4, 2, 2).
	// Cube B: center (5, 7, -3), half 1.5 -> bottom-center = (5, 5.5, -3).
	msplitTestAppendMesh(&combined, msplitTestHardCube(math3d.Vec3{X: -4, Y: 3, Z: 2}, 1))
	msplitTestAppendMesh(&combined, msplitTestHardCube(math3d.Vec3{X: 5, Y: 7, Z: -3}, 1.5))

	b := msplitTestBuilt(scenemodel.Part{
		MeshID:     1,
		MaterialID: 1,
		Material:   scenemodel.Material{Name: "wood", BaseColor: math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1}},
		Mesh:       combined,
	})

	parts, rep, err := SplitBuiltMesh(b, MeshSplitOptions{
		Mode:     MeshSplitLoose,
		Recenter: MeshSplitRecenterBottom,
		Prefix:   "kit",
	})
	if err != nil {
		t.Fatalf("SplitBuiltMesh: %v", err)
	}
	if rep.PartsCount != 2 || len(parts) != 2 {
		t.Fatalf("PartsCount = %d, want 2", rep.PartsCount)
	}

	wantOffsets := [][3]float64{
		{-4, 2, 2},
		{5, 5.5, -3},
	}
	for i, p := range rep.Parts {
		for axis := range 3 {
			if math.Abs(p.OriginalOffset[axis]-wantOffsets[i][axis]) > 1e-4 {
				t.Errorf("part[%d].OriginalOffset[%d] = %v, want %v", i, axis, p.OriginalOffset[axis], wantOffsets[i][axis])
			}
		}
		// Grounded at Y=0 and centered at X=0, Z=0.
		cx := (p.Bounds.Min[0] + p.Bounds.Max[0]) * 0.5
		cz := (p.Bounds.Min[2] + p.Bounds.Max[2]) * 0.5
		if math.Abs(p.Bounds.Min[1]) > 1e-4 {
			t.Errorf("part[%d].Bounds.Min[1] = %v, want 0", i, p.Bounds.Min[1])
		}
		if math.Abs(cx) > 1e-4 || math.Abs(cz) > 1e-4 {
			t.Errorf("part[%d] center XZ = (%v, %v), want (0, 0)", i, cx, cz)
		}
	}
}

func TestMeshSplitByMaterial(t *testing.T) {
	mat0 := scenemodel.Material{Name: "brick", BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.2, W: 1}}
	mat1 := scenemodel.Material{Name: "steel", BaseColor: math3d.Vec4{X: 0.6, Y: 0.65, Z: 0.7, W: 1}}

	// 2 primitives sharing mat0, 1 primitive using mat1.
	b := msplitTestBuilt(
		scenemodel.Part{MeshID: 1, MaterialID: 1, Material: mat0, Mesh: msplitTestHardCube(math3d.Vec3{X: 0}, 1)},
		scenemodel.Part{MeshID: 2, MaterialID: 1, Material: mat0, Mesh: msplitTestHardCube(math3d.Vec3{X: 4}, 1)},
		scenemodel.Part{MeshID: 3, MaterialID: 2, Material: mat1, Mesh: msplitTestHardCube(math3d.Vec3{X: 8}, 1)},
	)
	loaded := msplitTestRoundTripBuilt(t, b)

	outDir := filepath.Join(t.TempDir(), "by-mat")
	rep, err := SplitBuiltMeshFiles(loaded, outDir, "", MeshSplitOptions{
		Mode:   MeshSplitMaterial,
		Prefix: "wall",
		Input:  "wall.glb",
	})
	if err != nil {
		t.Fatalf("SplitBuiltMeshFiles(material): %v", err)
	}
	if rep.PartsCount != 2 {
		t.Fatalf("PartsCount = %d, want 2", rep.PartsCount)
	}

	if rep.Parts[0].File != "wall_brick.glb" || rep.Parts[0].Triangles != 24 || rep.Parts[0].Material != "brick" {
		t.Errorf("part[0] = %+v, want wall_brick.glb 24 tris brick", rep.Parts[0])
	}
	if rep.Parts[1].File != "wall_steel.glb" || rep.Parts[1].Triangles != 12 || rep.Parts[1].Material != "steel" {
		t.Errorf("part[1] = %+v, want wall_steel.glb 12 tris steel", rep.Parts[1])
	}

	// Each exported GLB must carry only 1 material slot.
	for _, p := range rep.Parts {
		raw, err := os.ReadFile(filepath.Join(outDir, p.File))
		if err != nil {
			t.Fatalf("read %s: %v", p.File, err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load(%s): %v", p.File, err)
		}
		if len(doc.Materials) != 1 {
			t.Errorf("%s: len(doc.Materials) = %d, want 1", p.File, len(doc.Materials))
		}
	}
}

func TestMeshSplitByPrimitiveAndMinTris(t *testing.T) {
	mat0 := scenemodel.Material{Name: "matA", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}}
	mat1 := scenemodel.Material{Name: "matB", BaseColor: math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.2, W: 1}}

	// Small 2-triangle quad debris.
	smallQuad := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 10, Y: 0, Z: 0}, {X: 11, Y: 0, Z: 0}, {X: 11, Y: 1, Z: 0}, {X: 10, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}

	b := msplitTestBuilt(
		scenemodel.Part{MeshID: 1, MaterialID: 1, Material: mat0, Mesh: msplitTestHardCube(math3d.Vec3{X: 0}, 1)},
		scenemodel.Part{MeshID: 2, MaterialID: 1, Material: mat0, Mesh: msplitTestHardCube(math3d.Vec3{X: 4}, 1)},
		scenemodel.Part{MeshID: 3, MaterialID: 2, Material: mat1, Mesh: smallQuad},
	)

	// -by primitive emits 3 parts.
	_, repPrim, err := SplitBuiltMesh(b, MeshSplitOptions{
		Mode:   MeshSplitPrimitive,
		Prefix: "prim",
	})
	if err != nil {
		t.Fatalf("SplitBuiltMesh(primitive): %v", err)
	}
	if repPrim.PartsCount != 3 || repPrim.SkippedParts != 0 {
		t.Fatalf("primitive: parts=%d skipped=%d, want 3, 0", repPrim.PartsCount, repPrim.SkippedParts)
	}

	// -min-tris 4 drops the 2-triangle debris fragment cleanly.
	_, repFiltered, err := SplitBuiltMesh(b, MeshSplitOptions{
		Mode:    MeshSplitLoose,
		MinTris: 4,
		Prefix:  "clean",
	})
	if err != nil {
		t.Fatalf("SplitBuiltMesh(min-tris): %v", err)
	}
	if repFiltered.PartsCount != 2 || repFiltered.SkippedParts != 1 {
		t.Fatalf("min-tris=4: parts=%d skipped=%d, want 2, 1", repFiltered.PartsCount, repFiltered.SkippedParts)
	}
}

func TestMeshSplitDeterminism(t *testing.T) {
	var combined render3d.Mesh
	msplitTestAppendMesh(&combined, msplitTestHardCube(math3d.Vec3{X: -3, Y: 1, Z: 0}, 1))
	msplitTestAppendMesh(&combined, msplitTestHardCube(math3d.Vec3{X: 3, Y: 2, Z: 1}, 1))
	b := msplitTestBuilt(scenemodel.Part{
		MeshID:     1,
		MaterialID: 1,
		Material:   scenemodel.Material{Name: "clay", BaseColor: math3d.Vec4{X: 0.8, Y: 0.5, Z: 0.4, W: 1}},
		Mesh:       combined,
	})

	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")
	opts := MeshSplitOptions{Mode: MeshSplitLoose, Recenter: MeshSplitRecenterBottom, Prefix: "det", Input: "det.glb"}

	rep1, err := SplitBuiltMeshFiles(b, dir1, "", opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := SplitBuiltMeshFiles(b, dir2, "", opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1.PartsCount != rep2.PartsCount {
		t.Fatalf("partsCount mismatch: %d vs %d", rep1.PartsCount, rep2.PartsCount)
	}

	m1, err := os.ReadFile(filepath.Join(dir1, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest 1: %v", err)
	}
	m2, err := os.ReadFile(filepath.Join(dir2, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest 2: %v", err)
	}
	if !bytes.Equal(m1, m2) {
		t.Fatal("manifest.json differs between deterministic runs")
	}

	for _, p := range rep1.Parts {
		g1, err := os.ReadFile(filepath.Join(dir1, p.File))
		if err != nil {
			t.Fatalf("read run1 %s: %v", p.File, err)
		}
		g2, err := os.ReadFile(filepath.Join(dir2, p.File))
		if err != nil {
			t.Fatalf("read run2 %s: %v", p.File, err)
		}
		if !bytes.Equal(g1, g2) {
			t.Fatalf("%s GLB bytes differ between deterministic runs", p.File)
		}
	}
}

// TestMeshSplitFiltersSkinnedMorphedModel leaves a stray triangle out of a skinned, morphed mesh whose bone stands a metre up: the rest keeps its skin, weights and morph target, and is measured and recentred where the bone puts it.
func TestMeshSplitFiltersSkinnedMorphedModel(t *testing.T) {
	mesh := msplitTestHardCube(math3d.Vec3{X: 3, Y: 1}, 0.5)
	msplitTestAppendMesh(&mesh, render3d.Mesh{
		Positions: []math3d.Vec3{{X: 5}, {X: 5.1}, {X: 5, Y: 0.1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2},
	})
	n := len(mesh.Positions)
	weights, deltas := make([]math3d.Vec4, n), make([]math3d.Vec3, n)
	for i := range n {
		weights[i], deltas[i] = math3d.Vec4{X: 1}, math3d.Vec3{Z: float32(i)}
	}
	b := msplitTestBuilt(scenemodel.Part{
		MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, Mesh: mesh,
		Skin: &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: weights},
	})
	bone := scene3d.NewNode("bone")
	bone.SetPosition(math3d.Vec3{Y: 1})
	bone.SetParent(b.Layers["main"], false)
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{bone}, InverseBind: []math3d.Mat4{math3d.Mat4Identity()}}
	b.Skins, b.Drawables[0].Skin = []*scenemodel.Skin{skin}, skin
	if err := b.Drawables[0].SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: deltas}}); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	one := filepath.Join(dir, "one.glb")
	rep, err := SplitBuiltMeshFiles(b, dir, one, MeshSplitOptions{Mode: MeshSplitLoose, MinTris: 4, Recenter: MeshSplitRecenterBottom, Prefix: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.PartsCount != 1 || rep.SkippedParts != 1 || rep.Skipped[0].Triangles != 1 || rep.TrianglesBefore != 13 || rep.TrianglesAfter != 12 {
		t.Fatalf("unexpected report %+v", rep)
	}
	p := rep.Parts[0]
	if p.Skins != 1 || p.OriginalOffset != [3]float64{3, 1.5, 0} || p.Bounds.Min != [3]float64{-0.5, 0, -0.5} {
		t.Errorf("part %+v, want one skin, moved from 3,1.5,0", p)
	}
	for _, f := range []string{one, filepath.Join(dir, p.File)} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		prim := doc.Meshes[0].Primitives[0]
		if len(doc.Skins) != 1 || len(prim.Positions) != 24 || len(prim.Indices) != 36 || len(prim.Targets) != 1 {
			t.Errorf("%s: %d skins, %d vertices, %d indices and %d targets, want 1, 24, 36 and 1", filepath.Base(f), len(doc.Skins), len(prim.Positions), len(prim.Indices), len(prim.Targets))
		}
	}
	if len(b.Drawables[0].Parts[0].Mesh.Positions) != n {
		t.Error("splitting changed the input")
	}
}
