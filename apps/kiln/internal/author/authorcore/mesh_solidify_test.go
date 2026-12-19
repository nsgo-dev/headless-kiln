package authorcore

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func msldTestQuadBuilt() *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("sheet")
	root.AddChild(node)

	// Flat 1x1 horizontal quad on Y=0 with CCW upward (+Y) normal.
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 1, Y: 0, Z: 1},
			{X: 1, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 0, Y: 1},
			{X: 1, Y: 1},
			{X: 1, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sheet": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "sheet",
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "cloth",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.2, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func msldCountOpenBoundaryEdges(m *render3d.Mesh) int {
	keyToSpatial := make(map[msldPosKey]int, len(m.Positions))
	spatialIDs := make([]int, len(m.Positions))
	nextID := 0
	for i, p := range m.Positions {
		k := msldQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		id, ok := keyToSpatial[k]
		if !ok {
			id = nextID
			keyToSpatial[k] = id
			nextID++
		}
		spatialIDs[i] = id
	}

	tris := msldExtractTriangles(m)
	counts := make(map[msldEdgeKey]int, len(tris)*3)
	for _, tri := range tris {
		s0, s1, s2 := spatialIDs[tri[0]], spatialIDs[tri[1]], spatialIDs[tri[2]]
		counts[msldEdgeKey{s0, s1}]++
		counts[msldEdgeKey{s1, s2}]++
		counts[msldEdgeKey{s2, s0}]++
	}

	open := 0
	for e, c := range counts {
		if counts[msldEdgeKey{e.B, e.A}] != c {
			open++
		}
	}
	return open
}

func TestMeshSolidifyQuadOffsetsAndWatertight(t *testing.T) {
	const thickness = 0.08
	cases := []struct {
		name     string
		offset   float64
		wantMinY float64
		wantMaxY float64
	}{
		{name: "inward", offset: -1.0, wantMinY: -0.08, wantMaxY: 0.0},
		{name: "centered", offset: 0.0, wantMinY: -0.04, wantMaxY: 0.04},
		{name: "outward", offset: 1.0, wantMinY: 0.0, wantMaxY: 0.08},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := msldTestQuadBuilt()
			opts := DefaultMeshSolidifyOptions()
			opts.Thickness = thickness
			opts.Offset = tc.offset
			opts.FillRim = true

			rep, err := SolidifyMeshBuilt(built, opts)
			if err != nil {
				t.Fatalf("SolidifyMeshBuilt(%s): %v", tc.name, err)
			}

			if rep.PrimitivesProcessed != 1 || rep.VerticesBefore != 4 || rep.VerticesAfter != 24 ||
				rep.TrianglesBefore != 2 || rep.TrianglesAfter != 12 ||
				rep.BoundaryEdgesStitched != 4 || rep.RimTrianglesAdded != 8 {
				t.Fatalf("unexpected report for %s: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]-tc.wantMinY) > 1e-5 || math.Abs(rep.BoundsMax[1]-tc.wantMaxY) > 1e-5 {
				t.Fatalf("%s Y bounds = [%v, %v], want [%v, %v]",
					tc.name, rep.BoundsMin[1], rep.BoundsMax[1], tc.wantMinY, tc.wantMaxY)
			}
			extentY := rep.BoundsMax[1] - rep.BoundsMin[1]
			if math.Abs(extentY-thickness) > 1e-5 {
				t.Fatalf("%s Y extent = %v, want %v", tc.name, extentY, thickness)
			}

			m := &built.Drawables[0].Parts[0].Mesh
			if open := msldCountOpenBoundaryEdges(m); open != 0 {
				t.Fatalf("%s expected watertight mesh with 0 open boundary edges, got %d", tc.name, open)
			}
			if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
				t.Fatalf("%s attribute lengths mismatch: pos=%d norm=%d uv=%d",
					tc.name, len(m.Positions), len(m.Normals), len(m.UVs))
			}
		})
	}
}

func TestMeshSolidifyNoRimAndFlipNormals(t *testing.T) {
	builtNoRim := msldTestQuadBuilt()
	opts := DefaultMeshSolidifyOptions()
	opts.Thickness = 0.05
	opts.FillRim = false

	rep, err := SolidifyMeshBuilt(builtNoRim, opts)
	if err != nil {
		t.Fatalf("SolidifyMeshBuilt(FillRim=false): %v", err)
	}
	if rep.TrianglesBefore != 2 || rep.TrianglesAfter != 4 ||
		rep.BoundaryEdgesStitched != 0 || rep.RimTrianglesAdded != 0 ||
		rep.VerticesAfter != 8 {
		t.Fatalf("unexpected no-rim report: %+v", rep)
	}

	builtFlip := msldTestQuadBuilt()
	optsFlip := DefaultMeshSolidifyOptions()
	optsFlip.Thickness = 0.05
	optsFlip.FlipNormals = true

	repFlip, err := SolidifyMeshBuilt(builtFlip, optsFlip)
	if err != nil {
		t.Fatalf("SolidifyMeshBuilt(FlipNormals=true): %v", err)
	}
	if repFlip.TrianglesAfter != 12 {
		t.Fatalf("expected 12 tris with FlipNormals=true, got %d", repFlip.TrianglesAfter)
	}
	m := &builtFlip.Drawables[0].Parts[0].Mesh
	if open := msldCountOpenBoundaryEdges(m); open != 0 {
		t.Fatalf("expected watertight flipped shell, got %d open edges", open)
	}
	// Outer shell vertices (indices 0..3) had +Y normal; with FlipNormals they must point -Y.
	if m.Normals[0].Y >= -0.99 {
		t.Fatalf("expected flipped outer normal Y <= -0.99, got %+v", m.Normals[0])
	}
}

func TestMeshSolidifyUVSplitSeamWelding(t *testing.T) {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("split")
	root.AddChild(node)

	// Two triangles forming the same 1x1 quad, but vertices along the diagonal are duplicated (UV split).
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 1, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 0}, // duplicate of 0
			{X: 1, Y: 0, Z: 1}, // duplicate of 2
			{X: 1, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"split": node},
		Drawables: []*scenemodel.Drawable{
			{Node: node, Object: "split", Parts: []scenemodel.Part{{Mesh: mesh}}},
		},
		Meshes: 1,
	}

	rep, err := SolidifyMeshBuilt(built, DefaultMeshSolidifyOptions())
	if err != nil {
		t.Fatalf("SolidifyMeshBuilt(UV split): %v", err)
	}
	if rep.BoundaryEdgesStitched != 4 || rep.RimTrianglesAdded != 8 {
		t.Fatalf("expected 4 outer boundary edges (diagonal seam welded), got %+v", rep)
	}
	if open := msldCountOpenBoundaryEdges(&built.Drawables[0].Parts[0].Mesh); open != 0 {
		t.Fatalf("expected 0 open boundary edges on UV-split solidified quad, got %d", open)
	}
}

func TestMeshSolidifyEvenThicknessCorner(t *testing.T) {
	makeBracket := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("bracket")
		root.AddChild(node)
		// 90-degree L-bracket: horizontal top face on Y=1 (x in [0,1]) and vertical side face on X=1 (y in [0,1]).
		mesh := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 1, Z: 0}, // 0
				{X: 0, Y: 1, Z: 1}, // 1
				{X: 1, Y: 1, Z: 1}, // 2 (corner)
				{X: 1, Y: 1, Z: 0}, // 3 (corner)
				{X: 1, Y: 0, Z: 1}, // 4
				{X: 1, Y: 0, Z: 0}, // 5
			},
			Indices: []uint32{
				0, 1, 2, 0, 2, 3, // top (+Y)
				3, 2, 4, 3, 4, 5, // side (+X)
			},
		}
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"bracket": node},
			Drawables: []*scenemodel.Drawable{
				{Node: node, Object: "bracket", Parts: []scenemodel.Part{{Mesh: mesh}}},
			},
			Meshes: 1,
		}
	}

	bEven := makeBracket()
	optsEven := DefaultMeshSolidifyOptions()
	optsEven.Thickness = 0.1
	optsEven.Offset = -1.0
	optsEven.EvenThickness = true
	if _, err := SolidifyMeshBuilt(bEven, optsEven); err != nil {
		t.Fatalf("SolidifyMeshBuilt(even=true): %v", err)
	}
	// Inner corner vertex is at origN + 2 = 6 + 2 = 8; with even thickness miter sqrt(2),
	// corner (1, 1, 1) moves by (-0.1, -0.1, 0) to (0.9, 0.9, 1).
	cEven := bEven.Drawables[0].Parts[0].Mesh.Positions[8]
	if math.Abs(float64(cEven.X)-0.9) > 1e-4 || math.Abs(float64(cEven.Y)-0.9) > 1e-4 {
		t.Fatalf("even corner = %+v, want (0.9, 0.9, 1)", cEven)
	}

	bUneven := makeBracket()
	optsUneven := optsEven
	optsUneven.EvenThickness = false
	if _, err := SolidifyMeshBuilt(bUneven, optsUneven); err != nil {
		t.Fatalf("SolidifyMeshBuilt(even=false): %v", err)
	}
	cUneven := bUneven.Drawables[0].Parts[0].Mesh.Positions[8]
	// Without even thickness, corner only moves by -0.1/sqrt(2) ~= -0.0707 along X and Y.
	if float64(cUneven.X) <= 0.92 || float64(cUneven.Y) <= 0.92 {
		t.Fatalf("expected uneven corner to thin (~0.929), got %+v", cUneven)
	}
}

func TestMeshSolidifyDeterminismAndValidation(t *testing.T) {
	b1 := msldTestQuadBuilt()
	b2 := msldTestQuadBuilt()
	opts := DefaultMeshSolidifyOptions()

	r1, err := SolidifyMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := SolidifyMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("non-deterministic reports: %+v vs %+v", r1, r2)
	}
	m1 := &b1.Drawables[0].Parts[0].Mesh
	m2 := &b2.Drawables[0].Parts[0].Mesh
	if len(m1.Positions) != len(m2.Positions) || len(m1.Indices) != len(m2.Indices) {
		t.Fatalf("non-deterministic geometry sizes")
	}
	for i := range m1.Positions {
		if m1.Positions[i] != m2.Positions[i] || m1.Normals[i] != m2.Normals[i] {
			t.Fatalf("non-deterministic vertex %d: (%+v,%+v) vs (%+v,%+v)",
				i, m1.Positions[i], m1.Normals[i], m2.Positions[i], m2.Normals[i])
		}
	}
	for i := range m1.Indices {
		if m1.Indices[i] != m2.Indices[i] {
			t.Fatalf("non-deterministic index %d: %d vs %d", i, m1.Indices[i], m2.Indices[i])
		}
	}

	// Validation errors.
	if _, err := SolidifyMeshBuilt(nil, opts); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	badCases := []MeshSolidifyOptions{
		{Thickness: 0, Offset: -1},
		{Thickness: -0.05, Offset: -1},
		{Thickness: math.NaN(), Offset: -1},
		{Thickness: math.Inf(1), Offset: -1},
		{Thickness: 0.05, Offset: -1.5},
		{Thickness: 0.05, Offset: 1.5},
		{Thickness: 0.05, Offset: math.NaN()},
	}
	for _, bc := range badCases {
		if _, err := SolidifyMeshBuilt(msldTestQuadBuilt(), bc); err == nil {
			t.Fatalf("expected validation error for %+v", bc)
		}
	}
}
