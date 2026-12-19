package authorglb

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func makeOptTestQuad(xOff float32, dupVerts bool, addDegen bool) render3d.Mesh {
	// Two triangles forming a unit square at xOff..xOff+1 on Y=0.
	if dupVerts {
		// Unshared vertices per triangle (6 verts instead of 4), plus optional zero-area tri and loose vertex.
		pos := []math3d.Vec3{
			{X: xOff, Y: 0, Z: 0},
			{X: xOff, Y: 0, Z: 1},
			{X: xOff + 1, Y: 0, Z: 0},
			{X: xOff + 1, Y: 0, Z: 0},
			{X: xOff, Y: 0, Z: 1},
			{X: xOff + 1, Y: 0, Z: 1},
		}
		nrm := make([]math3d.Vec3, len(pos))
		for i := range nrm {
			nrm[i] = math3d.Vec3{Y: 1}
		}
		uvs := []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 0},
			{X: 1, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1},
		}
		idx := []uint32{0, 1, 2, 3, 4, 5}
		if addDegen {
			// Collinear zero-area triangle + index-degenerate triangle + loose vertex.
			base := uint32(len(pos))
			pos = append(pos,
				math3d.Vec3{X: xOff, Y: 0, Z: 0},
				math3d.Vec3{X: xOff + 0.5, Y: 0, Z: 0},
				math3d.Vec3{X: xOff + 1, Y: 0, Z: 0},
				math3d.Vec3{X: 99, Y: 99, Z: 99}, // loose
			)
			nrm = append(nrm, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{}, math3d.Vec2{}, math3d.Vec2{}, math3d.Vec2{})
			idx = append(idx, base, base+1, base+2, 0, 0, 1)
		}
		return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
	}
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: xOff, Y: 0, Z: 0},
			{X: xOff, Y: 0, Z: 1},
			{X: xOff + 1, Y: 0, Z: 0},
			{X: xOff + 1, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 0}, {X: 1, Y: 1}},
		Indices: []uint32{0, 1, 2, 2, 1, 3},
	}
}

func makeOptTestBuilt(parts []scenemodel.Part, splitNodes bool) *scenemodel.Built {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	if splitNodes {
		for i, p := range parts {
			n := scene3d.NewNode("node_" + string(rune('a'+i)))
			n.SetParent(root, false)
			b.Objects[n.Name] = n
			d := &scenemodel.Drawable{
				Node:   n,
				Object: n.Name,
				Parts:  []scenemodel.Part{p},
			}
			b.Drawables = append(b.Drawables, d)
		}
	} else {
		n := scene3d.NewNode("mesh")
		n.SetParent(root, false)
		b.Objects["mesh"] = n
		b.Drawables = []*scenemodel.Drawable{{
			Node:   n,
			Object: "mesh",
			Parts:  parts,
		}}
	}
	return b
}

func TestOptimizeBuiltGLBMergeDedupStrip(t *testing.T) {
	matA1 := scenemodel.Material{
		Name:      "steel_copy_1",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
		Metallic:  0.8,
		Roughness: 0.3,
	}
	matA2 := scenemodel.Material{
		Name:      "steel_copy_2",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
		Metallic:  0.8,
		Roughness: 0.3,
	}
	parts := []scenemodel.Part{
		{MeshID: 1, MaterialID: 1, Material: matA1, Mesh: makeOptTestQuad(0, true, true)},
		{MeshID: 2, MaterialID: 2, Material: matA2, Mesh: makeOptTestQuad(2, true, true)},
		{MeshID: 3, MaterialID: 3, Material: matA1, Mesh: makeOptTestQuad(4, true, false)},
	}
	b := makeOptTestBuilt(parts, true)

	opts := DefaultGLBOptOptions()
	rep, err := OptimizeBuiltGLB(b, opts)
	if err != nil {
		t.Fatalf("OptimizeBuiltGLB: %v", err)
	}
	if rep.DrawCallsBefore != 3 || rep.DrawCallsAfter != 1 {
		t.Fatalf("drawCalls = %d->%d, want 3->1", rep.DrawCallsBefore, rep.DrawCallsAfter)
	}
	if rep.MaterialsBefore != 3 || rep.MaterialsAfter != 1 {
		t.Fatalf("materials = %d->%d, want 3->1", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	// 3 quads * 2 tris = 6 valid tris (4 degen tris removed).
	if rep.TrianglesBefore != 10 || rep.TrianglesAfter != 6 {
		t.Fatalf("triangles = %d->%d, want 10->6", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	// 3 disjoint quads * 4 unique verts = 12 verts.
	if rep.VerticesAfter != 12 {
		t.Fatalf("verticesAfter = %d, want 12 (before=%d)", rep.VerticesAfter, rep.VerticesBefore)
	}
	if len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 drawable with 1 part, got %d drawables", len(b.Drawables))
	}
}

func TestOptimizeBuiltGLBDedupPreservesHardEdgesAndUVSeams(t *testing.T) {
	// Two triangles meeting at x=1: same positions along the seam, but different normals on one pair
	// and different UVs on another pair. Neither seam should be welded across attributes.
	pos := []math3d.Vec3{
		// Tri 0 (normal +Y, UV u=0..0.5)
		{X: 0, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 0},
		// Tri 1 (normal +Z -> hard edge at (1,0,0), plus exact duplicate of (1,0,0) with same normal+UV)
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 1},
		{X: 2, Y: 0, Z: 0},
		// Tri 2 (normal +Y, same pos as Tri 0's (1,0,0) but UV seam u=0.9)
		{X: 1, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
	}
	nrm := []math3d.Vec3{
		{Y: 1}, {Y: 1}, {Y: 1},
		{Z: 1}, {Z: 1}, {Z: 1},
		{Y: 1}, {Y: 1}, {Y: 1},
	}
	uvs := []math3d.Vec2{
		{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0.5, Y: 0},
		{X: 0.5, Y: 0}, {X: 0.5, Y: 1}, {X: 1, Y: 0},
		{X: 0.9, Y: 0}, {X: 0, Y: 1}, {X: 0.9, Y: 1},
	}
	m := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8},
	}
	b := makeOptTestBuilt([]scenemodel.Part{{
		MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "m"}, Mesh: m,
	}}, false)

	opts := DefaultGLBOptOptions()
	opts.CacheOpt = false
	rep, err := OptimizeBuiltGLB(b, opts)
	if err != nil {
		t.Fatalf("OptimizeBuiltGLB: %v", err)
	}
	// Vertex 7 matches vertex 1 (same pos (0,0,1), normal +Y, UV (0,1)) -> welded!
	// Vertex 3 has different normal (+Z) -> NOT welded with vertex 2.
	// Vertex 6 has different UV (0.9,0) -> NOT welded with vertex 2.
	// So 9 vertices -> 8 vertices.
	if rep.VerticesAfter != 8 {
		t.Fatalf("verticesAfter = %d, want 8 (only matching pos+normal+uv should weld)", rep.VerticesAfter)
	}
}

func TestOptimizeBuiltGLBStripAttributesAndDistinctMaterials(t *testing.T) {
	q1 := makeOptTestQuad(0, false, false)
	q1.UV2s = []math3d.Vec2{{}, {}, {}, {}}
	q1.Colors = []core.Color{0xffffffff, 0xffffffff, 0xffffffff, 0xffffffff}
	q1.Tangents = []math3d.Vec4{{X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}}

	q2 := makeOptTestQuad(2, false, false)
	// q2 has NO UV2s, Colors, or Tangents; stripping them makes q1 & q2 attribute-compatible!

	mat1 := scenemodel.Material{Name: "a", BaseColor: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, Roughness: 0.5}
	mat2 := scenemodel.Material{Name: "b", BaseColor: math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}, Roughness: 0.5}

	q3 := makeOptTestQuad(4, false, false)
	b := makeOptTestBuilt([]scenemodel.Part{
		{MeshID: 1, MaterialID: 1, Material: mat1, Mesh: q1},
		{MeshID: 2, MaterialID: 2, Material: mat1, Mesh: q2},
		{MeshID: 3, MaterialID: 3, Material: mat2, Mesh: q3},
	}, false)

	opts := DefaultGLBOptOptions()
	opts.StripUV2 = true
	opts.StripColors = true
	opts.StripTangents = true
	rep, err := OptimizeBuiltGLB(b, opts)
	if err != nil {
		t.Fatalf("OptimizeBuiltGLB: %v", err)
	}
	if rep.DrawCallsAfter != 2 || rep.MaterialsAfter != 2 {
		t.Fatalf("got drawCalls=%d materials=%d, want 2 and 2", rep.DrawCallsAfter, rep.MaterialsAfter)
	}
	for _, p := range b.Drawables[0].Parts {
		if len(p.Mesh.UV2s) != 0 || len(p.Mesh.Colors) != 0 || len(p.Mesh.Tangents) != 0 {
			t.Fatalf("expected UV2, Colors and Tangents to be stripped")
		}
	}
}

func TestOptimizeBuiltGLBDeterminismAndBudget(t *testing.T) {
	buildScene := func() *scenemodel.Built {
		mat := scenemodel.Material{Name: "stone", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8}
		return makeOptTestBuilt([]scenemodel.Part{
			{MeshID: 1, MaterialID: 1, Material: mat, Mesh: makeOptTestQuad(0, true, true)},
			{MeshID: 2, MaterialID: 2, Material: mat, Mesh: makeOptTestQuad(2, true, false)},
		}, true)
	}

	opts := DefaultGLBOptOptions()
	b1 := buildScene()
	rep1, err := OptimizeBuiltGLB(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}

	b2 := buildScene()
	rep2, err := OptimizeBuiltGLB(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB output across deterministic runs")
	}
	if rep1.DrawCallsAfter != rep2.DrawCallsAfter || rep1.VerticesAfter != rep2.VerticesAfter || math.Abs(rep1.ACMRAfter-rep2.ACMRAfter) > 1e-9 {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	// Test EvaluateGLBOptBudget pass & fail.
	EvaluateGLBOptBudget(&rep1, 2000, 1000, GLBOptOptions{MaxDrawCalls: 1, MaxKB: 2.0})
	if !rep1.Passed || rep1.ByteSavingsPercent != 50 {
		t.Fatalf("expected pass with 50%% savings, got %+v", rep1)
	}
	EvaluateGLBOptBudget(&rep1, 2000, 3000, GLBOptOptions{MaxDrawCalls: 1, MaxKB: 1.0})
	if rep1.Passed || len(rep1.FailureReasons) != 1 {
		t.Fatalf("expected fail on max-kb, got %+v", rep1)
	}
}
