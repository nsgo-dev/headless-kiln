package authorseamrepair

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeUnitCubeIndexed() render3d.Mesh {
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
	// Outward CCW triangles for all 6 faces.
	idx := []uint32{
		// -Z
		0, 3, 2, 0, 2, 1,
		// +Z
		4, 5, 6, 4, 6, 7,
		// -Y
		0, 1, 5, 0, 5, 4,
		// +Y
		3, 7, 6, 3, 6, 2,
		// -X
		0, 4, 7, 0, 7, 3,
		// +X
		1, 2, 6, 1, 6, 5,
	}
	return render3d.Mesh{Positions: pos, Indices: idx}
}

func meshSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		vol6 += ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)
	}
	return vol6 / 6.0
}

func TestSeamWeldCrackedCube(t *testing.T) {
	base := makeUnitCubeIndexed()
	// Split every face into its own 4 vertices and crack corners slightly (0.0004m).
	var pos []math3d.Vec3
	var idx []uint32
	for f := range 6 {
		baseOff := uint32(len(pos))
		t0 := base.Indices[f*6 : f*6+3]
		t1 := base.Indices[f*6+3 : f*6+6]
		faceVerts := []uint32{t0[0], t0[1], t0[2], t1[2]}
		jitter := float32(f) * 0.00005
		for _, v := range faceVerts {
			p := base.Positions[v]
			pos = append(pos, math3d.Vec3{X: p.X + jitter, Y: p.Y - jitter, Z: p.Z + jitter})
		}
		idx = append(idx,
			baseOff+0, baseOff+1, baseOff+2,
			baseOff+0, baseOff+2, baseOff+3,
		)
	}
	cracked := render3d.Mesh{Positions: pos, Indices: idx}

	repaired, rep, err := RepairMeshSeams(cracked, authormeshchair.SeamRepairOptions{
		Weld:        true,
		WeldEpsilon: 0.002,
	})
	if err != nil {
		t.Fatalf("RepairMeshSeams failed: %v", err)
	}
	if rep.Before.Vertices != 24 || rep.Before.BoundaryEdges != 24 {
		t.Fatalf("unexpected before metrics: %+v", rep.Before)
	}
	if rep.WeldedVertices != 16 {
		t.Fatalf("want 16 welded vertices, got %d", rep.WeldedVertices)
	}
	if rep.After.Vertices != 8 || rep.After.Triangles != 12 {
		t.Fatalf("want 8 verts / 12 tris after weld, got %+v", rep.After)
	}
	if rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 {
		t.Fatalf("expected watertight cube after weld, got %+v", rep.After)
	}
	if vol := meshSignedVolume(repaired); math.Abs(vol-1.0) > 1e-2 {
		t.Fatalf("expected unit volume ~1.0, got %v", vol)
	}
}

func TestSeamWeldKeepUVSeams(t *testing.T) {
	// Two triangles meeting along edge (1,0,0)-(1,1,0) with different UVs on each side.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0},
			{X: 1.0001, Y: 0, Z: 0}, {X: 2, Y: 0, Z: 0}, {X: 1.0001, Y: 1, Z: 0},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0.2, Y: 0}, {X: 0.2, Y: 0.2},
			{X: 0.8, Y: 0}, {X: 1.0, Y: 0}, {X: 0.8, Y: 0.2},
		},
		Indices: []uint32{0, 1, 2, 3, 5, 4},
	}

	_, repKeep, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{
		Weld:        true,
		WeldEpsilon: 0.01,
		KeepUVSeams: true,
	})
	if err != nil {
		t.Fatalf("keep-uv-seams failed: %v", err)
	}
	if repKeep.WeldedVertices != 0 || repKeep.After.Vertices != 6 {
		t.Fatalf("expected UV seam vertices preserved, got welded=%d verts=%d", repKeep.WeldedVertices, repKeep.After.Vertices)
	}

	_, repMerge, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{
		Weld:        true,
		WeldEpsilon: 0.01,
		KeepUVSeams: false,
	})
	if err != nil {
		t.Fatalf("weld without keep-uv-seams failed: %v", err)
	}
	if repMerge.WeldedVertices != 2 || repMerge.After.Vertices != 4 {
		t.Fatalf("expected 2 vertices welded when KeepUVSeams=false, got welded=%d verts=%d", repMerge.WeldedVertices, repMerge.After.Vertices)
	}
}

func TestSeamCleanDegenerateDuplicateLoose(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},       // 0
			{X: 1, Y: 0, Z: 0},       // 1
			{X: 0, Y: 1, Z: 0},       // 2
			{X: 0.5, Y: 0, Z: 0},     // 3 (collinear with 0,1)
			{X: 10, Y: 10, Z: 10},    // 4 (loose)
			{X: -10, Y: -10, Z: -10}, // 5 (loose)
		},
		Indices: []uint32{
			0, 1, 2, // valid
			0, 1, 2, // exact duplicate
			0, 2, 1, // reversed duplicate
			0, 1, 3, // collinear zero-area degenerate
			0, 0, 1, // repeated index degenerate
		},
	}

	cleaned, rep, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{Clean: true})
	if err != nil {
		t.Fatalf("Clean failed: %v", err)
	}
	if rep.DegenerateRemoved != 2 {
		t.Fatalf("want 2 degenerate triangles removed, got %d", rep.DegenerateRemoved)
	}
	if rep.DuplicateFacesRemoved != 2 {
		t.Fatalf("want 2 duplicate faces removed, got %d", rep.DuplicateFacesRemoved)
	}
	if rep.LooseVerticesRemoved != 3 {
		t.Fatalf("want 3 loose vertices removed (collinear + 2 unreferenced), got %d", rep.LooseVerticesRemoved)
	}
	if len(cleaned.Positions) != 3 || len(cleaned.Indices) != 3 {
		t.Fatalf("want 3 verts / 1 tri left, got %d verts / %d indices", len(cleaned.Positions), len(cleaned.Indices))
	}
}

func TestSeamFillCubeHoleWatertight(t *testing.T) {
	cube := makeUnitCubeIndexed()
	// Remove the +X face (last 2 triangles = 6 indices), leaving a 4-edge boundary hole.
	openCube := render3d.Mesh{
		Positions: slices.Clone(cube.Positions),
		Indices:   slices.Clone(cube.Indices[:len(cube.Indices)-6]),
	}

	repaired, rep, err := RepairMeshSeams(openCube, authormeshchair.SeamRepairOptions{
		FillHoles:     true,
		MaxHoleEdges:  32,
		RecalcNormals: true,
	})
	if err != nil {
		t.Fatalf("FillHoles failed: %v", err)
	}
	if rep.Before.BoundaryEdges != 4 {
		t.Fatalf("want 4 boundary edges before fill, got %d", rep.Before.BoundaryEdges)
	}
	if rep.HolesFilled != 1 || rep.FillTriangles != 2 {
		t.Fatalf("want 1 hole filled with 2 tris, got holes=%d fillTris=%d", rep.HolesFilled, rep.FillTriangles)
	}
	if rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 {
		t.Fatalf("expected watertight mesh after hole fill, got %+v", rep.After)
	}
	if vol := meshSignedVolume(repaired); math.Abs(vol-1.0) > 1e-4 {
		t.Fatalf("expected positive unit volume 1.0, got %v", vol)
	}
}

func TestSeamFillHoleMaxEdgeLimit(t *testing.T) {
	cube := makeUnitCubeIndexed()
	openCube := render3d.Mesh{
		Positions: slices.Clone(cube.Positions),
		Indices:   slices.Clone(cube.Indices[:len(cube.Indices)-6]),
	}

	// Limit to 3 edges: the 4-edge hole should be skipped.
	_, rep, err := RepairMeshSeams(openCube, authormeshchair.SeamRepairOptions{
		FillHoles:    true,
		MaxHoleEdges: 3,
	})
	if err != nil {
		t.Fatalf("FillHoles failed: %v", err)
	}
	if rep.HolesFilled != 0 || rep.After.BoundaryEdges != 4 {
		t.Fatalf("expected 4-edge hole skipped when MaxHoleEdges=3, got holes=%d boundary=%d", rep.HolesFilled, rep.After.BoundaryEdges)
	}
}

func TestSeamRecalcOutwardWinding(t *testing.T) {
	t.Run("fully inverted cube", func(t *testing.T) {
		cube := makeUnitCubeIndexed()
		for i := 0; i < len(cube.Indices); i += 3 {
			cube.Indices[i+1], cube.Indices[i+2] = cube.Indices[i+2], cube.Indices[i+1]
		}
		if vol := meshSignedVolume(cube); vol >= 0 {
			t.Fatalf("precondition failed: expected negative volume, got %v", vol)
		}

		fixed, rep, err := RepairMeshSeams(cube, authormeshchair.SeamRepairOptions{RecalcNormals: true})
		if err != nil {
			t.Fatalf("RecalcNormals failed: %v", err)
		}
		if rep.FlippedFaces != 12 {
			t.Fatalf("want 12 flipped faces, got %d", rep.FlippedFaces)
		}
		if vol := meshSignedVolume(fixed); math.Abs(vol-1.0) > 1e-4 {
			t.Fatalf("want positive unit volume 1.0, got %v", vol)
		}
	})

	t.Run("mixed winding cube", func(t *testing.T) {
		cube := makeUnitCubeIndexed()
		// Flip 4 triangles (faces 0 and 2).
		for _, ti := range []int{0, 1, 4, 5} {
			cube.Indices[ti*3+1], cube.Indices[ti*3+2] = cube.Indices[ti*3+2], cube.Indices[ti*3+1]
		}

		fixed, rep, err := RepairMeshSeams(cube, authormeshchair.SeamRepairOptions{RecalcNormals: true})
		if err != nil {
			t.Fatalf("RecalcNormals failed: %v", err)
		}
		if rep.FlippedFaces != 4 {
			t.Fatalf("want 4 flipped faces, got %d", rep.FlippedFaces)
		}
		if vol := meshSignedVolume(fixed); math.Abs(vol-1.0) > 1e-4 {
			t.Fatalf("want positive unit volume 1.0, got %v", vol)
		}
	})
}

func TestSeamWeightedNormalsFavorsLargeFlatFace(t *testing.T) {
	// Large horizontal quad on Y=0 (area = 4.0, normal = +Y) meeting a thin 30-degree bevel strip (area ~ 0.1).
	slope := float32(math.Tan(30.0 * math.Pi / 180.0))
	bevelW := float32(0.05)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},                        // 0
			{X: 0, Y: 0, Z: 2},                        // 1
			{X: 2, Y: 0, Z: 2},                        // 2 (shared bevel edge)
			{X: 2, Y: 0, Z: 0},                        // 3 (shared bevel edge)
			{X: 2 + bevelW, Y: -bevelW * slope, Z: 2}, // 4
			{X: 2 + bevelW, Y: -bevelW * slope, Z: 0}, // 5
		},
		Indices: []uint32{
			// Large flat face (+Y normal)
			0, 1, 2,
			0, 2, 3,
			// Thin 30-degree bevel strip
			3, 2, 4,
			3, 4, 5,
		},
	}

	// Area-weighted with power 2 should push vertex 2 & 3 normals almost purely to +Y.
	weighted, rep, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{
		WeightedNormals: true,
		HardAngleDeg:    45,
		WeightMode:      authormeshchair.SeamWeightArea,
		WeightPower:     2.0,
	})
	if err != nil {
		t.Fatalf("WeightedNormals failed: %v", err)
	}
	if rep.HardEdgesSplit != 0 {
		t.Fatalf("expected 30-deg bevel not split at 45-deg hard angle, got %d", rep.HardEdgesSplit)
	}
	// Vertices 2 and 3 lie on the shared bevel edge.
	for _, vi := range []int{2, 3} {
		n := weighted.Normals[vi]
		if n.Y < 0.995 {
			t.Fatalf("vertex %d area-weighted normal should strongly favor large flat +Y face, got %+v", vi, n)
		}
	}

	// Compare with angle-only weighting (power 1), where the bevel has a much larger share.
	angleOnly, _, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{
		WeightedNormals: true,
		HardAngleDeg:    45,
		WeightMode:      authormeshchair.SeamWeightAngle,
		WeightPower:     1.0,
	})
	if err != nil {
		t.Fatalf("angle-weighted failed: %v", err)
	}
	if !(weighted.Normals[2].Y > angleOnly.Normals[2].Y+0.01) {
		t.Fatalf("expected area-weighted normal Y (%v) > angle-only normal Y (%v)", weighted.Normals[2].Y, angleOnly.Normals[2].Y)
	}
}

func TestSeamWeightedNormalsSplitsHardEdges(t *testing.T) {
	cube := makeUnitCubeIndexed()
	out, rep, err := RepairMeshSeams(cube, authormeshchair.SeamRepairOptions{
		WeightedNormals: true,
		HardAngleDeg:    45,
		WeightMode:      authormeshchair.SeamWeightCombined,
		WeightPower:     1.0,
	})
	if err != nil {
		t.Fatalf("WeightedNormals on cube failed: %v", err)
	}
	if rep.HardEdgesSplit != 12 {
		t.Fatalf("want 12 sharp cube edges split, got %d", rep.HardEdgesSplit)
	}
	if len(out.Positions) != 24 {
		t.Fatalf("want 24 split vertices on 90-deg cube, got %d", len(out.Positions))
	}
	for i, n := range out.Normals {
		maxAbs := math.Max(math.Abs(float64(n.X)), math.Max(math.Abs(float64(n.Y)), math.Abs(float64(n.Z))))
		if math.Abs(maxAbs-1.0) > 1e-4 {
			t.Fatalf("vertex %d normal should be axis-aligned flat face normal, got %+v", i, n)
		}
	}
}

func TestSeamRepairDeterministic(t *testing.T) {
	base := makeUnitCubeIndexed()
	// Build a messy mesh: split vertices, missing face, flipped face, duplicate face, loose vertex.
	var pos []math3d.Vec3
	var idx []uint32
	for f := range 5 { // omit 6th face to leave a hole
		off := uint32(len(pos))
		t0 := base.Indices[f*6 : f*6+3]
		t1 := base.Indices[f*6+3 : f*6+6]
		for _, v := range []uint32{t0[0], t0[1], t0[2], t1[2]} {
			p := base.Positions[v]
			pos = append(pos, math3d.Vec3{X: p.X + float32(f)*1e-5, Y: p.Y, Z: p.Z})
		}
		if f%2 == 0 {
			idx = append(idx, off+0, off+2, off+1, off+0, off+3, off+2) // flipped
		} else {
			idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
		}
	}
	// Add duplicate & loose vertex.
	idx = append(idx, idx[0], idx[1], idx[2])
	pos = append(pos, math3d.Vec3{X: 9, Y: 9, Z: 9})
	messy := render3d.Mesh{Positions: pos, Indices: idx}

	opts := authormeshchair.SeamRepairOptions{
		Weld:            true,
		WeldEpsilon:     1e-3,
		Clean:           true,
		FillHoles:       true,
		MaxHoleEdges:    32,
		RecalcNormals:   true,
		WeightedNormals: true,
		HardAngleDeg:    45,
		WeightMode:      authormeshchair.SeamWeightCombined,
		WeightPower:     1.5,
	}

	out1, rep1, err := RepairMeshSeams(messy, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	out2, rep2, err := RepairMeshSeams(messy, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ between runs:\n1: %+v\n2: %+v", rep1, rep2)
	}
	if !slices.Equal(out1.Positions, out2.Positions) ||
		!slices.Equal(out1.Normals, out2.Normals) ||
		!slices.Equal(out1.Indices, out2.Indices) {
		t.Fatalf("output mesh buffers differ between identical runs")
	}
}

// TestSeamRepairKeepsClosedBoxOfParts repairs a box of two materials, split at every hard edge and UV seam, as kiln lodpack does: nothing of it is open, so nothing is added.
func TestSeamRepairKeepsClosedBoxOfParts(t *testing.T) {
	b := hfillSplitParts(makeHFillCubeMesh(false), math3d.TransformIdentity(), func(tri int) bool { return tri >= 4 })
	rep, err := RepairBuiltSeams(b, authormeshchair.SeamRepairOptions{
		Weld: true, WeldEpsilon: 1e-4, KeepUVSeams: true, Clean: true, FillHoles: true, MaxHoleEdges: 64,
		RecalcNormals: true, WeightedNormals: true, HardAngleDeg: 30, WeightMode: authormeshchair.SeamWeightArea, WeightPower: 1,
	})
	if err != nil || rep.HolesFilled != 0 || rep.After.Triangles != 12 {
		t.Fatalf("report %+v, %v; want 12 triangles and no hole", rep, err)
	}
	// Each part by itself is open where the other one goes on: 6 edges round two faces that meet, and as many round the four others.
	if rep.Before.BoundaryEdges != 12 || rep.Before.NonManifoldEdges != 0 {
		t.Errorf("before: %+v, want the 12 border edges and no UV seam counted", rep.Before)
	}
}

// TestSeamRepairLeavesSheets fills the hole in a wall but does not double a flat card.
func TestSeamRepairLeavesSheets(t *testing.T) {
	card := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	_, rep, err := RepairMeshSeams(card, authormeshchair.SeamRepairOptions{FillHoles: true, MaxHoleEdges: 64})
	if err != nil || rep.HolesFilled != 0 || rep.After.Triangles != 2 {
		t.Fatalf("report %+v, %v; want the card as it was", rep, err)
	}
}

// TestSeamWeldSnapsUVSeams closes a crack narrower than the weld distance along a UV seam, whose vertices stay apart.
func TestSeamWeldSnapsUVSeams(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {X: 0.00004}, {X: 1.00004, Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {X: 0.5}, {X: 0.6, Y: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
	}
	out, rep, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{Weld: true, WeldEpsilon: 1e-4, KeepUVSeams: true})
	if err != nil || len(out.Positions) != 6 || rep.WeldedVertices != 0 {
		t.Fatalf("%d vertices, report %+v, %v; want all 6 kept", len(out.Positions), rep, err)
	}
	if out.Positions[3] != out.Positions[0] || out.Positions[4] != out.Positions[2] || rep.After.BoundaryEdges != 4 {
		t.Errorf("positions %v, %d open edges; want the crack closed and 4 open edges", out.Positions, rep.After.BoundaryEdges)
	}
}

// The pole of a noisy ball whose triangles each have a tip of their own, at different heights of one line, is a loop without area: it closes into a point, and no crumb or vertex is left.
func TestRepairPinchesTornPole(t *testing.T) {
	const around, rings = 24, 12
	at := func(i, j int) math3d.Vec3 {
		a, b := 2*math.Pi*float64(i%around)/around, math.Pi*float64(j)/rings
		r := 1.0
		if j == 0 || j == rings {
			r += 0.01 * math.Sin(float64(7*(i%around)+j))
			return math3d.Vec3{Y: float32(r * math.Cos(b))}
		}
		return math3d.Vec3{X: float32(math.Sin(b) * math.Cos(a)), Y: float32(math.Cos(b)), Z: float32(math.Sin(b) * math.Sin(a))}
	}
	var m render3d.Mesh
	for j := range rings {
		for i := range around {
			a, b, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			m.Positions = append(m.Positions, a, b, c, a, c, d)
		}
	}
	for i := range m.Positions {
		m.Indices = append(m.Indices, uint32(i))
	}
	m.Normals = make([]math3d.Vec3, len(m.Positions))
	out, rep, err := RepairMeshSeams(m, authormeshchair.SeamRepairOptions{Weld: true, WeldEpsilon: -1, Clean: true, CleanAreaEps: math.SmallestNonzeroFloat64, FillHoles: true, MaxHoleEdges: 64, RecalcNormals: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Before.BoundaryEdges < 2*around || rep.After.BoundaryEdges != 0 || rep.After.NonManifoldEdges != 0 || rep.HolesSkipped != 0 {
		t.Fatalf("poles stay torn: %+v", rep)
	}
	if want := 2 * around * (rings - 1); rep.After.Triangles != want || rep.After.Vertices != around*(rings-1)+2 {
		t.Fatalf("got %d triangles and %d vertices, want %d and %d: %+v", rep.After.Triangles, rep.After.Vertices, want, around*(rings-1)+2, rep)
	}
	if rep.FlippedFaces != 0 && rep.FlippedFaces != rep.After.Triangles {
		t.Fatalf("%d of %d faces flipped", rep.FlippedFaces, rep.After.Triangles)
	}
	for _, p := range out.Positions {
		if r := p.Len(); r < 0.985 || r > 1.015 {
			t.Fatalf("a vertex left the ball: %v", p)
		}
	}
}
