package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mwldMakeSmoothSoupBox() render3d.Mesh {
	// 8 corners of unit cube [-0.5, 0.5]^3 with smooth outward radial normals and identical UVs per corner.
	corners := [8]math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	invSqrt3 := float32(1.0 / math.Sqrt(3))
	tris := [12][3]int{
		// +Z
		{4, 5, 6}, {4, 6, 7},
		// -Z
		{1, 0, 3}, {1, 3, 2},
		// +X
		{5, 1, 2}, {5, 2, 6},
		// -X
		{0, 4, 7}, {0, 7, 3},
		// +Y
		{7, 6, 2}, {7, 2, 3},
		// -Y
		{0, 1, 5}, {0, 5, 4},
	}

	var m render3d.Mesh
	for _, tri := range tris {
		for _, ci := range tri {
			p := corners[ci]
			n := math3d.Vec3{X: p.X * 2 * invSqrt3, Y: p.Y * 2 * invSqrt3, Z: p.Z * 2 * invSqrt3}
			uv := math3d.Vec2{X: p.X + 0.5, Y: p.Y + 0.5}
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, uv)
			m.Indices = append(m.Indices, uint32(len(m.Positions)-1))
		}
	}
	return m
}

func mwldMakeHardBox24() render3d.Mesh {
	type face struct {
		n  math3d.Vec3
		p  [4]math3d.Vec3
		uv [4]math3d.Vec2
	}
	h := float32(0.5)
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, f.uv[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func mwldWrapBuilt(m render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("box")
	n.SetParent(root, false)
	mat := scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   mat,
				Mesh:       m,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestWeldSmoothSoupBoxTo8Vertices(t *testing.T) {
	b := mwldWrapBuilt(mwldMakeSmoothSoupBox())
	opts := DefaultWeldOptions()
	rep, err := WeldMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("WeldMeshBuilt: %v", err)
	}
	if rep.VerticesBefore != 36 {
		t.Fatalf("VerticesBefore = %d, want 36", rep.VerticesBefore)
	}
	if rep.VerticesAfter != 8 {
		t.Fatalf("VerticesAfter = %d, want 8", rep.VerticesAfter)
	}
	if rep.VerticesMerged != 28 {
		t.Fatalf("VerticesMerged = %d, want 28", rep.VerticesMerged)
	}
	if rep.TrianglesBefore != 12 || rep.TrianglesAfter != 12 {
		t.Fatalf("triangles = %d -> %d, want 12 -> 12", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.DegeneratesRemoved != 0 {
		t.Fatalf("DegeneratesRemoved = %d, want 0", rep.DegeneratesRemoved)
	}
	wantPct := 28.0 * 100.0 / 36.0
	if math.Abs(rep.ReductionPct-wantPct) > 1e-6 {
		t.Fatalf("ReductionPct = %v, want %v", rep.ReductionPct, wantPct)
	}
}

func TestWeldHardBoxNormalAndUVSeamPreservation(t *testing.T) {
	// 1. With -normal-angle 30, 90-degree creases must preserve all 24 vertices.
	bHard := mwldWrapBuilt(mwldMakeHardBox24())
	repHard, err := WeldMeshBuilt(bHard, DefaultWeldOptions())
	if err != nil {
		t.Fatalf("WeldMeshBuilt (hard): %v", err)
	}
	if repHard.VerticesBefore != 24 || repHard.VerticesAfter != 24 || repHard.VerticesMerged != 0 {
		t.Fatalf("hard box with normal-deg=30: got %d->%d (merged=%d), want 24->24 (merged=0)",
			repHard.VerticesBefore, repHard.VerticesAfter, repHard.VerticesMerged)
	}

	// 2. With -normal-angle 180 and -ignore-uv, all 24 corner duplicates merge down to 8 vertices.
	bAll := mwldWrapBuilt(mwldMakeHardBox24())
	optsAll := DefaultWeldOptions()
	optsAll.NormalDeg = 180.0
	optsAll.IgnoreUV = true
	optsAll.RecalcNormals = true
	repAll, err := WeldMeshBuilt(bAll, optsAll)
	if err != nil {
		t.Fatalf("WeldMeshBuilt (ignore normals+uv): %v", err)
	}
	if repAll.VerticesBefore != 24 || repAll.VerticesAfter != 8 || repAll.VerticesMerged != 16 {
		t.Fatalf("hard box with normal-deg=180 ignore-uv: got %d->%d (merged=%d), want 24->8 (merged=16)",
			repAll.VerticesBefore, repAll.VerticesAfter, repAll.VerticesMerged)
	}
	// Recalculated normals should be unit-length smooth normals.
	m := &bAll.Drawables[0].Parts[0].Mesh
	if len(m.Normals) != 8 {
		t.Fatalf("recalc normals len = %d, want 8", len(m.Normals))
	}
	for i, n := range m.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] length = %v, want ~1", i, l)
		}
	}
}

func TestWeldDegenerateSliverRemoved(t *testing.T) {
	// Triangle 0 is valid; Triangle 1 has two vertices 1e-5 apart which collapse when dist=1e-3.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0},
			{X: 1e-5, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 0, Y: 0}, {X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}
	b := mwldWrapBuilt(m)
	opts := DefaultWeldOptions()
	opts.Distance = 1e-3
	rep, err := WeldMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("WeldMeshBuilt: %v", err)
	}
	if rep.TrianglesBefore != 2 || rep.TrianglesAfter != 1 {
		t.Fatalf("triangles = %d -> %d, want 2 -> 1", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if rep.DegeneratesRemoved != 1 {
		t.Fatalf("DegeneratesRemoved = %d, want 1", rep.DegeneratesRemoved)
	}
	if rep.VerticesAfter != 3 {
		t.Fatalf("VerticesAfter = %d, want 3", rep.VerticesAfter)
	}
}

func TestWeldPreservesUV2ColorsAndSkinning(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0}, // duplicate of 0
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: 0}},
		UV2s:    []math3d.Vec2{{X: 0.2, Y: 0.2}, {X: 0.8, Y: 0.2}, {X: 0.2, Y: 0.8}, {X: 0.2, Y: 0.2}},
		LinearColors: []math3d.Vec4{
			{X: 1, Y: 0, Z: 0, W: 1},
			{X: 0, Y: 1, Z: 0, W: 1},
			{X: 0, Y: 0, Z: 1, W: 1},
			{X: 1, Y: 0, Z: 0, W: 1},
		},
		Indices: []uint32{3, 1, 2},
	}
	b := mwldWrapBuilt(m)
	b.Drawables[0].Parts[0].VertexColors = append([]math3d.Vec4(nil), m.LinearColors...)
	b.Drawables[0].Parts[0].Skin = &scenemodel.PartSkin{
		Joints:  [][4]uint16{{0, 1, 0, 0}, {1, 0, 0, 0}, {0, 0, 0, 0}, {0, 1, 0, 0}},
		Weights: []math3d.Vec4{{X: 0.7, Y: 0.3}, {X: 1}, {X: 1}, {X: 0.7, Y: 0.3}},
	}

	rep, err := WeldMeshBuilt(b, DefaultWeldOptions())
	if err != nil {
		t.Fatalf("WeldMeshBuilt: %v", err)
	}
	if rep.VerticesBefore != 4 || rep.VerticesAfter != 3 {
		t.Fatalf("verts = %d -> %d, want 4 -> 3", rep.VerticesBefore, rep.VerticesAfter)
	}
	part := &b.Drawables[0].Parts[0]
	if len(part.Mesh.UV2s) != 3 {
		t.Fatalf("UV2s len = %d, want 3", len(part.Mesh.UV2s))
	}
	if len(part.VertexColors) != 3 || len(part.Mesh.LinearColors) != 3 {
		t.Fatalf("colors len = %d/%d, want 3/3", len(part.VertexColors), len(part.Mesh.LinearColors))
	}
	if part.Skin == nil || len(part.Skin.Joints) != 3 || len(part.Skin.Weights) != 3 {
		t.Fatalf("skin not preserved: %+v", part.Skin)
	}
	if part.Skin.Joints[0] != [4]uint16{0, 1, 0, 0} {
		t.Fatalf("skin joints[0] = %v, want [0 1 0 0]", part.Skin.Joints[0])
	}
}

func TestWeldGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "soup_box.glb")
	out1 := filepath.Join(dir, "welded1.glb")
	out2 := filepath.Join(dir, "welded2.glb")

	b := mwldWrapBuilt(mwldMakeSmoothSoupBox())
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}

	opts := DefaultWeldOptions()
	rep1, err := WeldMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("WeldMeshGLB #1: %v", err)
	}
	rep2, err := WeldMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("WeldMeshGLB #2: %v", err)
	}

	if rep1.VerticesBefore != 36 || rep1.VerticesAfter != 8 || rep1.VerticesMerged != 28 {
		t.Fatalf("rep1 = %+v, want 36->8 (merged=28)", rep1)
	}
	if rep2.VerticesAfter != rep1.VerticesAfter || rep2.TrianglesAfter != rep1.TrianglesAfter {
		t.Fatalf("rep mismatch: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("WeldMeshGLB output is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// Verify round-trip via gltf.Load.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("loaded glTF meshes=%d, want 1 mesh with 1 primitive", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 8 {
		t.Fatalf("loaded POSITION count = %d, want 8", len(prim.Positions))
	}
	if len(prim.Indices) != 36 {
		t.Fatalf("loaded index count = %d, want 36 (12 tris)", len(prim.Indices))
	}
}

func TestWeldValidationErrors(t *testing.T) {
	if _, err := WeldMeshBuilt(nil, DefaultWeldOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	b := mwldWrapBuilt(mwldMakeSmoothSoupBox())
	if _, err := WeldMeshBuilt(b, WeldOptions{Distance: -1}); err == nil {
		t.Fatal("expected error for negative distance")
	}
	if _, err := WeldMeshBuilt(b, WeldOptions{Distance: 1e-4, NormalDeg: 200}); err == nil {
		t.Fatal("expected error for normal-deg > 180")
	}
	if _, err := WeldMeshBuilt(b, WeldOptions{Distance: 1e-4, UVTol: math.NaN()}); err == nil {
		t.Fatal("expected error for NaN uv-tol")
	}
}

// TestWeldRefusesFullCollapse welds a box with a distance larger than the box, which collapses every triangle, and checks weld fails instead of leaving a part with vertices and no triangles, which no GLB can hold.
func TestWeldRefusesFullCollapse(t *testing.T) {
	opts := DefaultWeldOptions()
	opts.Distance = 10
	opts.NormalDeg = 180
	opts.IgnoreUV = true
	_, err := WeldMeshBuilt(mwldWrapBuilt(mwldMakeSmoothSoupBox()), opts)
	if err == nil || !strings.Contains(err.Error(), "collapses every triangle") {
		t.Fatalf("WeldMeshBuilt error = %v, want a full-collapse error", err)
	}

	opts.KeepDegenerates = true
	if _, err := WeldMeshBuilt(mwldWrapBuilt(mwldMakeSmoothSoupBox()), opts); err != nil {
		t.Fatalf("WeldMeshBuilt with KeepDegenerates: %v", err)
	}
}
