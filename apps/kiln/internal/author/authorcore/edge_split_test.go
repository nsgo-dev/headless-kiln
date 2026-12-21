package authorcore

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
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

// esplitTestWeldedCube builds a closed unit cube with 8 shared vertices and 12 CCW outward triangles.
func esplitTestWeldedCube() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5}, // 0
		{X: 0.5, Y: -0.5, Z: -0.5},  // 1
		{X: 0.5, Y: 0.5, Z: -0.5},   // 2
		{X: -0.5, Y: 0.5, Z: -0.5},  // 3
		{X: -0.5, Y: -0.5, Z: 0.5},  // 4
		{X: 0.5, Y: -0.5, Z: 0.5},   // 5
		{X: 0.5, Y: 0.5, Z: 0.5},    // 6
		{X: -0.5, Y: 0.5, Z: 0.5},   // 7
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: p.X + 0.5, Y: p.Y + 0.5}
	}
	idx := []uint32{
		// +Z front
		4, 5, 6, 4, 6, 7,
		// -Z back
		1, 0, 3, 1, 3, 2,
		// +X right
		5, 1, 2, 5, 2, 6,
		// -X left
		0, 4, 7, 0, 7, 3,
		// +Y top
		7, 6, 2, 7, 2, 3,
		// -Y bottom
		0, 1, 5, 0, 5, 4,
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   idx,
	}
}

// esplitTestWeldedCylinder builds a closed welded cylinder with sides radial segments,
// 15-degree side steps (for sides=24), and 90-degree top/bottom cap rims.
func esplitTestWeldedCylinder(sides int, radius, height float64) render3d.Mesh {
	halfH := height * 0.5
	// Vertices: 0..sides-1 = bottom ring, sides..2*sides-1 = top ring,
	// 2*sides = bottom center, 2*sides+1 = top center.
	nVerts := 2*sides + 2
	pos := make([]math3d.Vec3, nVerts)
	nrm := make([]math3d.Vec3, nVerts)
	for i := range sides {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		x := float32(radius * math.Cos(ang))
		z := float32(radius * math.Sin(ang))
		pos[i] = math3d.Vec3{X: x, Y: float32(-halfH), Z: z}
		pos[sides+i] = math3d.Vec3{X: x, Y: float32(halfH), Z: z}
		nrm[i] = math3d.Vec3{X: float32(math.Cos(ang)), Y: 0, Z: float32(math.Sin(ang))}
		nrm[sides+i] = nrm[i]
	}
	botCenter := uint32(2 * sides)
	topCenter := uint32(2*sides + 1)
	pos[botCenter] = math3d.Vec3{X: 0, Y: float32(-halfH), Z: 0}
	pos[topCenter] = math3d.Vec3{X: 0, Y: float32(halfH), Z: 0}
	nrm[botCenter] = math3d.Vec3{Y: -1}
	nrm[topCenter] = math3d.Vec3{Y: 1}

	var idx []uint32
	for i := range sides {
		next := (i + 1) % sides
		b0, b1 := uint32(i), uint32(next)
		t0, t1 := uint32(sides+i), uint32(sides+next)
		// Side wall quad (CCW outward when viewed from outside)
		idx = append(idx, b0, t0, t1, b0, t1, b1)
		// Top cap (+Y outward)
		idx = append(idx, topCenter, t1, t0)
		// Bottom cap (-Y outward)
		idx = append(idx, botCenter, b0, b1)
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		Indices:   idx,
	}
}

func TestEdgeSplitWeldedCube30Deg(t *testing.T) {
	cube := esplitTestWeldedCube()
	out, rep, err := EdgeSplitMesh(cube, EdgeSplitOptions{
		AngleDeg: 30,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("EdgeSplitMesh: %v", err)
	}
	if rep.VerticesBefore != 8 {
		t.Fatalf("VerticesBefore = %d, want 8", rep.VerticesBefore)
	}
	if rep.VerticesAfter != 24 || len(out.Positions) != 24 {
		t.Fatalf("VerticesAfter = %d (len=%d), want 24", rep.VerticesAfter, len(out.Positions))
	}
	if rep.SharpEdges != 12 {
		t.Fatalf("SharpEdges = %d, want 12", rep.SharpEdges)
	}
	if rep.SmoothEdges != 6 {
		t.Fatalf("SmoothEdges = %d, want 6", rep.SmoothEdges)
	}
	if rep.BoundaryEdges != 0 {
		t.Fatalf("BoundaryEdges = %d, want 0", rep.BoundaryEdges)
	}
	if rep.Triangles != 12 {
		t.Fatalf("Triangles = %d, want 12", rep.Triangles)
	}
	if len(out.Normals) != 24 {
		t.Fatalf("len(Normals) = %d, want 24", len(out.Normals))
	}
	if len(out.Tangents) != 24 {
		t.Fatalf("len(Tangents) = %d, want 24", len(out.Tangents))
	}

	// Verify every triangle's vertex normals match its exact geometric face normal (dot == 1.0).
	for ti := range len(out.Indices) / 3 {
		i0, i1, i2 := out.Indices[3*ti], out.Indices[3*ti+1], out.Indices[3*ti+2]
		fn, area := esplitTriangleNormalArea(
			esplitVec3To64(out.Positions[i0]),
			esplitVec3To64(out.Positions[i1]),
			esplitVec3To64(out.Positions[i2]),
		)
		if area <= 0 {
			t.Fatalf("triangle %d has zero area", ti)
		}
		for _, vi := range []uint32{i0, i1, i2} {
			n := out.Normals[vi]
			dot := float64(n.X)*fn[0] + float64(n.Y)*fn[1] + float64(n.Z)*fn[2]
			if math.Abs(dot-1.0) > 1e-5 {
				t.Fatalf("tri %d vert %d normal %v disagrees with face normal %v (dot=%v)", ti, vi, n, fn, dot)
			}
		}
	}
}

func TestEdgeSplitWeldedCube100DegSmooth(t *testing.T) {
	cube := esplitTestWeldedCube()
	out, rep, err := EdgeSplitMesh(cube, EdgeSplitOptions{
		AngleDeg: 100,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("EdgeSplitMesh: %v", err)
	}
	if rep.SharpEdges != 0 {
		t.Fatalf("SharpEdges = %d, want 0", rep.SharpEdges)
	}
	if rep.SmoothEdges != 18 {
		t.Fatalf("SmoothEdges = %d, want 18", rep.SmoothEdges)
	}
	if rep.VerticesAfter != 8 || len(out.Positions) != 8 {
		t.Fatalf("VerticesAfter = %d (len=%d), want 8", rep.VerticesAfter, len(out.Positions))
	}
	// Every corner normal should be unit length and point radially outward along (±1, ±1, ±1)/sqrt(3).
	for i, n := range out.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-5 {
			t.Fatalf("vert %d normal not unit length: %v (len=%v)", i, n, l)
		}
		p := out.Positions[i]
		pl := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		dot := (float64(n.X)*float64(p.X) + float64(n.Y)*float64(p.Y) + float64(n.Z)*float64(p.Z)) / pl
		if dot < 0.999 {
			t.Fatalf("vert %d smooth cube normal %v not aligned with corner direction %v (dot=%v)", i, n, p, dot)
		}
	}
}

func TestEdgeSplitReweldBehavior(t *testing.T) {
	// Start from a cube split into 24 vertices (identical UVs per spatial corner).
	cube := esplitTestWeldedCube()
	split, _, err := EdgeSplitMesh(cube, EdgeSplitOptions{AngleDeg: 30, AngleSet: true})
	if err != nil {
		t.Fatalf("initial split: %v", err)
	}
	if len(split.Positions) != 24 {
		t.Fatalf("expected 24 split verts, got %d", len(split.Positions))
	}

	// With Reweld=true and angle=100, it re-smooths back to 8 vertices.
	rewelded, repReweld, err := EdgeSplitMesh(split, EdgeSplitOptions{
		AngleDeg:  100,
		AngleSet:  true,
		Reweld:    true,
		ReweldSet: true,
	})
	if err != nil {
		t.Fatalf("reweld: %v", err)
	}
	if repReweld.VerticesAfter != 8 || len(rewelded.Positions) != 8 {
		t.Fatalf("reweld=true VerticesAfter = %d, want 8", repReweld.VerticesAfter)
	}

	// With Reweld=false and angle=100, already-split vertices stay separate (24).
	noReweld, repNoReweld, err := EdgeSplitMesh(split, EdgeSplitOptions{
		AngleDeg:  100,
		AngleSet:  true,
		Reweld:    false,
		ReweldSet: true,
	})
	if err != nil {
		t.Fatalf("no-reweld: %v", err)
	}
	if repNoReweld.VerticesAfter != 24 || len(noReweld.Positions) != 24 {
		t.Fatalf("reweld=false VerticesAfter = %d, want 24", repNoReweld.VerticesAfter)
	}
}

func TestEdgeSplitCylinder24Sides(t *testing.T) {
	const sides = 24
	cyl := esplitTestWeldedCylinder(sides, 1.0, 2.0)
	out, rep, err := EdgeSplitMesh(cyl, EdgeSplitOptions{
		AngleDeg: 30,
		AngleSet: true,
	})
	if err != nil {
		t.Fatalf("EdgeSplitMesh cylinder: %v", err)
	}
	// Only the 24 top rim edges and 24 bottom rim edges exceed 30 deg (90 deg vs 15 deg wall steps).
	if rep.SharpEdges != 2*sides {
		t.Fatalf("SharpEdges = %d, want %d", rep.SharpEdges, 2*sides)
	}
	if rep.BoundaryEdges != 0 {
		t.Fatalf("BoundaryEdges = %d, want 0", rep.BoundaryEdges)
	}
	// Expected vertices: 24 bottom wall + 24 top wall + 24 bottom cap rim + 24 top cap rim + 2 centers = 98.
	wantVerts := 4*sides + 2
	if rep.VerticesAfter != wantVerts {
		t.Fatalf("VerticesAfter = %d, want %d", rep.VerticesAfter, wantVerts)
	}

	// Check every triangle: cap triangles must have exact (0, ±1, 0) normals;
	// side wall triangles must have purely radial smooth normals (|ny| < 1e-5, dot(n, radial) > 0.9999).
	for ti := range len(out.Indices) / 3 {
		i0, i1, i2 := out.Indices[3*ti], out.Indices[3*ti+1], out.Indices[3*ti+2]
		fn, _ := esplitTriangleNormalArea(
			esplitVec3To64(out.Positions[i0]),
			esplitVec3To64(out.Positions[i1]),
			esplitVec3To64(out.Positions[i2]),
		)
		if math.Abs(fn[1]) > 0.9 {
			// Top or bottom cap triangle.
			for _, vi := range []uint32{i0, i1, i2} {
				n := out.Normals[vi]
				if math.Abs(float64(n.Y)-fn[1]) > 1e-5 || math.Abs(float64(n.X)) > 1e-5 || math.Abs(float64(n.Z)) > 1e-5 {
					t.Fatalf("cap tri %d vert %d normal = %v, want (0, %v, 0)", ti, vi, n, fn[1])
				}
			}
		} else {
			// Cylindrical side wall triangle.
			for _, vi := range []uint32{i0, i1, i2} {
				p := out.Positions[vi]
				n := out.Normals[vi]
				if math.Abs(float64(n.Y)) > 1e-4 {
					t.Fatalf("wall tri %d vert %d normal has vertical bleed: %v", ti, vi, n)
				}
				r := math.Sqrt(float64(p.X*p.X + p.Z*p.Z))
				rx, rz := float64(p.X)/r, float64(p.Z)/r
				dot := float64(n.X)*rx + float64(n.Z)*rz
				if dot < 0.999 {
					t.Fatalf("wall tri %d vert %d normal %v not radial (%v, 0, %v), dot=%v", ti, vi, n, rx, rz, dot)
				}
			}
		}
	}
}

func TestEdgeSplitUVSeamsAndAttributePreservation(t *testing.T) {
	// Two coplanar triangles sharing spatial edge (1, 2), with discontinuous UVs across the shared edge.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 1, Y: 0, Z: 0}, // coincident with 1, different UV
			{X: 2, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0}, // coincident with 2, different UV
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0.25, Y: 0}, {X: 0.25, Y: 1},
			{X: 0.75, Y: 0}, {X: 1, Y: 0}, {X: 0.75, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 3, 4, 5},
	}

	// Without -split-uv-seams: coplanar edge is smooth (sharpEdges == 0).
	_, repNoUV, err := EdgeSplitMesh(m, EdgeSplitOptions{
		AngleDeg:     30,
		AngleSet:     true,
		SplitUVSeams: false,
	})
	if err != nil {
		t.Fatalf("without uv seams: %v", err)
	}
	if repNoUV.SharpEdges != 0 || repNoUV.SmoothEdges != 1 {
		t.Fatalf("without uv seams: sharp=%d smooth=%d, want 0/1", repNoUV.SharpEdges, repNoUV.SmoothEdges)
	}

	// With -split-uv-seams: shared edge is classified as sharp (sharpEdges == 1).
	_, repUV, err := EdgeSplitMesh(m, EdgeSplitOptions{
		AngleDeg:     30,
		AngleSet:     true,
		SplitUVSeams: true,
	})
	if err != nil {
		t.Fatalf("with uv seams: %v", err)
	}
	if repUV.SharpEdges != 1 || repUV.SmoothEdges != 0 {
		t.Fatalf("with uv seams: sharp=%d smooth=%d, want 1/0", repUV.SharpEdges, repUV.SmoothEdges)
	}

	// Verify skinning, vertex colors, and GLB round-trip + byte determinism on a Built scene.
	cube := esplitTestWeldedCube()
	vcols := make([]math3d.Vec4, len(cube.Positions))
	joints := make([][4]uint16, len(cube.Positions))
	weights := make([]math3d.Vec4, len(cube.Positions))
	for i := range cube.Positions {
		vcols[i] = math3d.Vec4{X: float32(i) * 0.1, Y: 0.5, Z: 1.0, W: 1.0}
		joints[i] = [4]uint16{uint16(i % 2), 0, 0, 0}
		weights[i] = math3d.Vec4{X: 1}
	}

	makeBuilt := func() *scenemodel.Built {
		node := scene3d.NewNode("cube")
		root := scene3d.NewNode("root")
		root.AddChild(node)
		d := &scenemodel.Drawable{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh:         cube,
				VertexColors: vcols,
				Skin:         &scenemodel.PartSkin{Joints: joints, Weights: weights},
			}},
		}
		return &scenemodel.Built{
			Layers:    map[string]*scene3d.Node{"main": root},
			Objects:   map[string]*scene3d.Node{"cube": node},
			Drawables: []*scenemodel.Drawable{d},
		}
	}

	b1 := makeBuilt()
	rep1, err := EdgeSplitBuilt(b1, DefaultEdgeSplitOptions())
	if err != nil {
		t.Fatalf("EdgeSplitBuilt 1: %v", err)
	}
	p1 := b1.Drawables[0].Parts[0]
	if rep1.VerticesAfter != 24 || len(p1.VertexColors) != 24 || p1.Skin == nil || len(p1.Skin.Joints) != 24 || len(p1.Skin.Weights) != 24 {
		t.Fatalf("attributes not preserved after split: verts=%d vcols=%d skin=%v", rep1.VerticesAfter, len(p1.VertexColors), p1.Skin != nil)
	}

	// Export to GLB twice and verify gltf.Load round-trip and byte determinism.
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	b2 := makeBuilt()
	if _, err := EdgeSplitBuilt(b2, DefaultEdgeSplitOptions()); err != nil {
		t.Fatalf("EdgeSplitBuilt 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not deterministic across identical runs (%d vs %d bytes)", len(glb1), len(glb2))
	}

	loaded, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB has no mesh primitives")
	}
	if got := len(loaded.Meshes[0].Primitives[0].Positions); got != 24 {
		t.Fatalf("round-trip GLB vertex count = %d, want 24", got)
	}
}

func TestEdgeSplitSharpMarks(t *testing.T) {
	// The four edges round the top face (y = 0.5) are marked sharp; at 180 degrees no edge splits by angle.
	top := [][2][3]float64{
		{{-0.5, 0.5, -0.5}, {0.5, 0.5, -0.5}},
		{{0.5, 0.5, -0.5}, {0.5, 0.5, 0.5}},
		{{0.5, 0.5, 0.5}, {-0.5, 0.5, 0.5}},
		{{-0.5, 0.5, 0.5}, {-0.5, 0.5, -0.5}},
	}
	var marks []edgemarks.Edge
	for _, e := range top {
		marks = append(marks, edgemarks.Edge{A: e[0], B: e[1], Mark: edgemarks.Mark{Sharp: true}})
	}
	opts := EdgeSplitOptions{AngleDeg: 180, AngleSet: true, Marks: marks}
	out, rep, err := EdgeSplitMesh(esplitTestWeldedCube(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SharpEdges != 4 || rep.MarkedEdges != 4 {
		t.Fatalf("sharp %d marked %d edges, want 4 and 4", rep.SharpEdges, rep.MarkedEdges)
	}
	// Each top corner splits into the flat top fan and the smooth side fan.
	if rep.VerticesAfter != 12 {
		t.Fatalf("vertices after = %d, want 12", rep.VerticesAfter)
	}
	up := 0
	for i, p := range out.Positions {
		if p.Y == 0.5 && out.Normals[i] == (math3d.Vec3{Y: 1}) {
			up++
		}
	}
	if up != 4 {
		t.Fatalf("%d top vertices shade flat up, want 4", up)
	}

	again, _, err := EdgeSplitMesh(esplitTestWeldedCube(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out.Positions, again.Positions) || !slices.Equal(out.Normals, again.Normals) || !slices.Equal(out.Indices, again.Indices) {
		t.Fatal("edge split with sharp marks differs between runs")
	}

	_, plain, err := EdgeSplitMesh(esplitTestWeldedCube(), EdgeSplitOptions{AngleDeg: 180, AngleSet: true})
	if err != nil {
		t.Fatal(err)
	}
	if plain.SharpEdges != 0 {
		t.Fatalf("unmarked cube at 180 degrees split %d edges", plain.SharpEdges)
	}
}

func TestEdgeSplitWeightAndWeldUVSeams(t *testing.T) {
	// Uniform weighting counts each triangle corner once, so a cube corner shared by one triangle of one face and two of another leans off the diagonal that area-angle weighting gives.
	cube := esplitTestWeldedCube()
	out, rep, err := EdgeSplitMesh(cube, EdgeSplitOptions{AngleDeg: 100, AngleSet: true, Weight: EdgeSplitWeightUniform})
	if err != nil {
		t.Fatalf("EdgeSplitMesh(uniform): %v", err)
	}
	if rep.Weight != EdgeSplitWeightUniform {
		t.Fatalf("report weight = %q, want uniform", rep.Weight)
	}
	offDiagonal := false
	for i, n := range out.Normals {
		if l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)); math.Abs(l-1) > 1e-5 {
			t.Fatalf("uniform vert %d normal not unit length: %v", i, n)
		}
		p := out.Positions[i]
		pl := math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z))
		if (float64(n.X)*float64(p.X)+float64(n.Y)*float64(p.Y)+float64(n.Z)*float64(p.Z))/pl < 0.999 {
			offDiagonal = true
		}
	}
	if !offDiagonal {
		t.Fatal("uniform weighting matched area-angle on every cube corner")
	}
	_, def, err := EdgeSplitMesh(cube, EdgeSplitOptions{AngleDeg: 100, AngleSet: true, Weight: EdgeSplitWeightAreaAngle})
	if err != nil || def.Weight != "" {
		t.Fatalf("area-angle weight: err=%v report weight %q, want it left out", err, def.Weight)
	}

	// Two coplanar triangles whose shared edge is a UV seam: kept apart by default, welded into 4 vertices on request.
	seam := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 0.5, Y: 0}, {X: 0.5, Y: 1}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0.5, Y: 1}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
	}
	_, keep, err := EdgeSplitMesh(seam, DefaultEdgeSplitOptions())
	if err != nil || keep.VerticesAfter != 6 {
		t.Fatalf("default UV seam: err=%v vertices %d, want 6", err, keep.VerticesAfter)
	}
	opts := DefaultEdgeSplitOptions()
	opts.WeldUVSeams = true
	_, weld, err := EdgeSplitMesh(seam, opts)
	if err != nil || weld.VerticesAfter != 4 || !weld.WeldUVSeams {
		t.Fatalf("welded UV seam: err=%v report %+v, want 4 vertices", err, weld)
	}

	for _, bad := range []EdgeSplitOptions{{Weight: "cotangent"}, {WeldUVSeams: true, SplitUVSeams: true}} {
		if _, _, err := EdgeSplitMesh(seam, bad); err == nil {
			t.Fatalf("EdgeSplitMesh(%+v) succeeded, want an error", bad)
		}
	}
}
