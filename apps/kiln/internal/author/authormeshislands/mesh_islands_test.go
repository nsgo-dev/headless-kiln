package authormeshislands

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mislTestHardCube creates a 24-vertex hard-edged (split UV/normal seam) cube with 12 triangles.
func mislTestHardCube(center math3d.Vec3, half float32) render3d.Mesh {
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

func mislTestAppendMesh(dst *render3d.Mesh, src render3d.Mesh) {
	base := uint32(len(dst.Positions))
	dst.Positions = append(dst.Positions, src.Positions...)
	dst.Normals = append(dst.Normals, src.Normals...)
	dst.UVs = append(dst.UVs, src.UVs...)
	for _, id := range src.Indices {
		dst.Indices = append(dst.Indices, base+id)
	}
}

// mislTestWriteThreeComponentGLB creates a 3-component GLB:
//   - Big cube (12 tris, side 2.0m, centered at (-5, 3, 2))
//   - Medium cube (12 tris, side 0.6m, centered at (4, 5, -1))
//   - Tiny stray triangle (1 tri, ~0.05m, around (10, 1, 0))
func mislTestWriteThreeComponentGLB(t *testing.T, path string) {
	t.Helper()
	var combined render3d.Mesh
	mislTestAppendMesh(&combined, mislTestHardCube(math3d.Vec3{X: -5, Y: 3, Z: 2}, 1.0))
	mislTestAppendMesh(&combined, mislTestHardCube(math3d.Vec3{X: 4, Y: 5, Z: -1}, 0.3))
	// Stray triangle (1 tri).
	stray := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 10, Y: 1, Z: 0},
			{X: 10.05, Y: 1, Z: 0},
			{X: 10, Y: 1.05, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
	mislTestAppendMesh(&combined, stray)

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("asset")
	n.SetParent(root, false)
	mat := scenemodel.Material{
		Name:      "metal",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Metallic:  0.8,
		Roughness: 0.3,
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"asset": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "asset",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   mat,
				Mesh:       combined,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func mislTestCountGLBTrianglesAndBounds(t *testing.T, path string) (tris int, verts int, minY, maxY, cx, cz float64) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s): %v", path, err)
	}
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY = math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, m := range doc.Meshes {
		for _, prim := range m.Primitives {
			verts += len(prim.Positions)
			for _, p := range prim.Positions {
				if float64(p.X) < minX {
					minX = float64(p.X)
				}
				if float64(p.X) > maxX {
					maxX = float64(p.X)
				}
				if float64(p.Y) < minY {
					minY = float64(p.Y)
				}
				if float64(p.Y) > maxY {
					maxY = float64(p.Y)
				}
				if float64(p.Z) < minZ {
					minZ = float64(p.Z)
				}
				if float64(p.Z) > maxZ {
					maxZ = float64(p.Z)
				}
			}
			if len(prim.Indices) > 0 {
				tris += len(prim.Indices) / 3
			} else {
				tris += len(prim.Positions) / 3
			}
		}
	}
	cx = (minX + maxX) * 0.5
	cz = (minZ + maxZ) * 0.5
	return tris, verts, minY, maxY, cx, cz
}

func TestIslandsInspectAndFilter(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "three_parts.glb")
	mislTestWriteThreeComponentGLB(t, inPath)

	// 1. Inspect-only (outPath == "" && outDir == "").
	rep, err := SplitIslandsGLB(inPath, "", "", DefaultIslandsOptions())
	if err != nil {
		t.Fatalf("SplitIslandsGLB inspect: %v", err)
	}
	if rep.TotalIslands != 3 || rep.KeptIslands != 3 || rep.DroppedIslands != 0 {
		t.Fatalf("inspect counts = (%d total, %d kept, %d dropped), want (3, 3, 0)",
			rep.TotalIslands, rep.KeptIslands, rep.DroppedIslands)
	}
	if rep.TrianglesBefore != 25 || rep.TrianglesAfter != 25 {
		t.Fatalf("inspect tris = (%d before, %d after), want (25, 25)", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	// Sorted descending by triangle count (12, 12, 1), tie-break by centroid X (-5 < 4).
	if rep.Islands[0].Triangles != 12 || rep.Islands[1].Triangles != 12 || rep.Islands[2].Triangles != 1 {
		t.Fatalf("unexpected island triangle order: %+v", rep.Islands)
	}
	if rep.Islands[0].BoundsMin[0] >= rep.Islands[1].BoundsMin[0] {
		t.Fatalf("expected centroid tie-break (-5 before 4), got island0=%v island1=%v",
			rep.Islands[0].BoundsMin, rep.Islands[1].BoundsMin)
	}

	// 2. -min-tris 4 drops the stray triangle into -o.
	filteredPath := filepath.Join(dir, "filtered.glb")
	opts := DefaultIslandsOptions()
	opts.MinTris = 4
	repFilter, err := SplitIslandsGLB(inPath, filteredPath, "", opts)
	if err != nil {
		t.Fatalf("SplitIslandsGLB min-tris 4: %v", err)
	}
	if repFilter.TotalIslands != 3 || repFilter.KeptIslands != 2 || repFilter.DroppedIslands != 1 {
		t.Fatalf("filter counts = (%d, %d, %d), want (3, 2, 1)",
			repFilter.TotalIslands, repFilter.KeptIslands, repFilter.DroppedIslands)
	}
	if repFilter.TrianglesBefore != 25 || repFilter.TrianglesAfter != 24 {
		t.Fatalf("filter tris = (%d -> %d), want (25 -> 24)", repFilter.TrianglesBefore, repFilter.TrianglesAfter)
	}
	tris, verts, _, _, _, _ := mislTestCountGLBTrianglesAndBounds(t, filteredPath)
	if tris != 24 || verts != 48 {
		t.Fatalf("filtered GLB has %d tris, %d verts; want 24 tris, 48 verts", tris, verts)
	}

	// 3. -min-size 1.5 drops both the medium cube (diag ~1.04) and stray tri (diag ~0.07).
	sizePath := filepath.Join(dir, "sized.glb")
	optsSize := DefaultIslandsOptions()
	optsSize.MinSize = 1.5
	repSize, err := SplitIslandsGLB(inPath, sizePath, "", optsSize)
	if err != nil {
		t.Fatalf("SplitIslandsGLB min-size 1.5: %v", err)
	}
	if repSize.KeptIslands != 1 || repSize.DroppedIslands != 2 || repSize.TrianglesAfter != 12 {
		t.Fatalf("min-size counts = (%d kept, %d dropped, %d tris), want (1, 2, 12)",
			repSize.KeptIslands, repSize.DroppedIslands, repSize.TrianglesAfter)
	}

	// 4. -largest-only keeps exactly 1 shell.
	largestPath := filepath.Join(dir, "largest.glb")
	optsLargest := DefaultIslandsOptions()
	optsLargest.LargestOnly = true
	repLargest, err := SplitIslandsGLB(inPath, largestPath, "", optsLargest)
	if err != nil {
		t.Fatalf("SplitIslandsGLB largest-only: %v", err)
	}
	if repLargest.KeptIslands != 1 || repLargest.DroppedIslands != 2 || repLargest.TrianglesAfter != 12 {
		t.Fatalf("largest-only = (%d kept, %d dropped, %d tris), want (1, 2, 12)",
			repLargest.KeptIslands, repLargest.DroppedIslands, repLargest.TrianglesAfter)
	}
	trisL, vertsL, _, _, _, _ := mislTestCountGLBTrianglesAndBounds(t, largestPath)
	if trisL != 12 || vertsL != 24 {
		t.Fatalf("largest GLB has %d tris, %d verts; want 12, 24", trisL, vertsL)
	}
}

func TestIslandsOutDirAndCenterEach(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "three_parts.glb")
	mislTestWriteThreeComponentGLB(t, inPath)

	outDir := filepath.Join(dir, "parts")
	opts := DefaultIslandsOptions()
	opts.MinTris = 4
	opts.CenterEach = true

	rep, err := SplitIslandsGLB(inPath, "", outDir, opts)
	if err != nil {
		t.Fatalf("SplitIslandsGLB out-dir: %v", err)
	}
	if rep.KeptIslands != 2 || rep.DroppedIslands != 1 {
		t.Fatalf("kept=%d dropped=%d, want 2, 1", rep.KeptIslands, rep.DroppedIslands)
	}
	if rep.Islands[0].File != "island_00.glb" || rep.Islands[1].File != "island_01.glb" || rep.Islands[2].File != "" {
		t.Fatalf("unexpected island files: %q, %q, %q", rep.Islands[0].File, rep.Islands[1].File, rep.Islands[2].File)
	}

	// Verify islands.json exists and decodes cleanly.
	manifestRaw, err := os.ReadFile(filepath.Join(outDir, "islands.json"))
	if err != nil {
		t.Fatalf("read islands.json: %v", err)
	}
	var decoded IslandsReport
	if err := json.Unmarshal(manifestRaw, &decoded); err != nil {
		t.Fatalf("unmarshal islands.json: %v", err)
	}
	if decoded.TotalIslands != 3 || decoded.KeptIslands != 2 {
		t.Fatalf("decoded islands.json counts = (%d, %d), want (3, 2)", decoded.TotalIslands, decoded.KeptIslands)
	}

	// Verify each exported GLB reloads via gltf.Load and is centered/grounded at minY == 0.
	for _, name := range []string{"island_00.glb", "island_01.glb"} {
		p := filepath.Join(outDir, name)
		tris, verts, minY, _, cx, cz := mislTestCountGLBTrianglesAndBounds(t, p)
		if tris != 12 || verts != 24 {
			t.Fatalf("%s: got %d tris, %d verts; want 12, 24", name, tris, verts)
		}
		if math.Abs(minY) > 1e-4 {
			t.Fatalf("%s: -center-each minY = %v, want 0", name, minY)
		}
		if math.Abs(cx) > 1e-4 || math.Abs(cz) > 1e-4 {
			t.Fatalf("%s: -center-each center XZ = (%v, %v), want (0, 0)", name, cx, cz)
		}
	}
}

func TestIslandsPreservesSkinning(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "skinned.glb")

	cube := mislTestHardCube(math3d.Vec3{X: 0, Y: 1, Z: 0}, 0.5)
	stray := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 5, Y: 0, Z: 0}, {X: 5.1, Y: 0, Z: 0}, {X: 5, Y: 0.1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	mislTestAppendMesh(&cube, stray)

	nVerts := len(cube.Positions)
	joints := make([][4]uint16, nVerts)
	weights := make([]math3d.Vec4, nVerts)
	for i := range nVerts {
		joints[i] = [4]uint16{0, 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0}
	}

	root := scene3d.NewNode("root")
	bone := scene3d.NewNode("bone0")
	bone.SetParent(root, false)
	meshNode := scene3d.NewNode("body")
	meshNode.SetParent(root, false)

	skin := &scenemodel.Skin{
		Name:        "armature",
		Joints:      []*scene3d.Node{bone},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"body": meshNode},
		Skins:   []*scenemodel.Skin{skin},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: "body",
			Skin:   skin,
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "skinmat", BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.5, W: 1}},
				Mesh:       cube,
				Skin:       &scenemodel.PartSkin{Joints: joints, Weights: weights},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB skinned: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write skinned GLB: %v", err)
	}

	outPath := filepath.Join(dir, "skinned_clean.glb")
	opts := DefaultIslandsOptions()
	opts.MinTris = 4
	rep, err := SplitIslandsGLB(inPath, outPath, "", opts)
	if err != nil {
		t.Fatalf("SplitIslandsGLB skinned: %v", err)
	}
	if rep.KeptIslands != 1 || rep.DroppedIslands != 1 || rep.TrianglesAfter != 12 {
		t.Fatalf("skinned filter = (%d kept, %d dropped, %d tris), want (1, 1, 12)",
			rep.KeptIslands, rep.DroppedIslands, rep.TrianglesAfter)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read skinned_clean.glb: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load skinned_clean.glb: %v", err)
	}
	if len(doc.Skins) != 1 {
		t.Fatalf("expected 1 skin preserved, got %d", len(doc.Skins))
	}
	prim := doc.Meshes[0].Primitives[0]
	if _, ok := prim.Attributes["JOINTS_0"]; !ok {
		t.Fatalf("JOINTS_0 attribute missing after island filtering")
	}
	if _, ok := prim.Attributes["WEIGHTS_0"]; !ok {
		t.Fatalf("WEIGHTS_0 attribute missing after island filtering")
	}
}

func TestIslandsByteDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "three_parts.glb")
	mislTestWriteThreeComponentGLB(t, inPath)

	opts := DefaultIslandsOptions()
	opts.MinTris = 4
	opts.CenterEach = true

	outA := filepath.Join(dir, "clean_a.glb")
	outB := filepath.Join(dir, "clean_b.glb")
	dirA := filepath.Join(dir, "dir_a")
	dirB := filepath.Join(dir, "dir_b")

	if _, err := SplitIslandsGLB(inPath, outA, dirA, opts); err != nil {
		t.Fatalf("run A: %v", err)
	}
	if _, err := SplitIslandsGLB(inPath, outB, dirB, opts); err != nil {
		t.Fatalf("run B: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("filtered GLB is not byte-deterministic")
	}

	for _, name := range []string{"island_00.glb", "island_01.glb"} {
		fa, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read dirA/%s: %v", name, err)
		}
		fb, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read dirB/%s: %v", name, err)
		}
		if !bytes.Equal(fa, fb) {
			t.Fatalf("%s is not byte-deterministic", name)
		}
	}
}
