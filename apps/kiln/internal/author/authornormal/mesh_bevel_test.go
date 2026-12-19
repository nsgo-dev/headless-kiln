package authornormal

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeSharpTestCube(size float32) render3d.Mesh {
	h := size * 0.5
	corners := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h}, // 0
		{X: h, Y: -h, Z: -h},  // 1
		{X: h, Y: h, Z: -h},   // 2
		{X: -h, Y: h, Z: -h},  // 3
		{X: -h, Y: -h, Z: h},  // 4
		{X: h, Y: -h, Z: h},   // 5
		{X: h, Y: h, Z: h},    // 6
		{X: -h, Y: h, Z: h},   // 7
	}
	faces := []struct {
		v [4]int
		n math3d.Vec3
	}{
		{[4]int{0, 3, 2, 1}, math3d.Vec3{Z: -1}}, // -Z
		{[4]int{4, 5, 6, 7}, math3d.Vec3{Z: 1}},  // +Z
		{[4]int{0, 1, 5, 4}, math3d.Vec3{Y: -1}}, // -Y
		{[4]int{3, 7, 6, 2}, math3d.Vec3{Y: 1}},  // +Y
		{[4]int{0, 4, 7, 3}, math3d.Vec3{X: -1}}, // -X
		{[4]int{1, 2, 6, 5}, math3d.Vec3{X: 1}},  // +X
	}
	uvQuad := [4]math3d.Vec2{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 1, Y: 1},
		{X: 0, Y: 1},
	}
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		off := uint32(len(pos))
		for k, ci := range f.v {
			pos = append(pos, corners[ci])
			nrm = append(nrm, f.n)
			uvs = append(uvs, uvQuad[k])
		}
		idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func makeFlatTestQuad(w, d float32) render3d.Mesh {
	hw, hd := w*0.5, d*0.5
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -hw, Y: 0, Z: -hd},
			{X: -hw, Y: 0, Z: hd},
			{X: hw, Y: 0, Z: hd},
			{X: hw, Y: 0, Z: -hd},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 0, Y: 1},
			{X: 1, Y: 1},
			{X: 1, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func bevelSignedVolume(m render3d.Mesh) float64 {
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

func meshPosManifoldStats(m render3d.Mesh) (boundary, nonManifold int) {
	posID := authormeshchair.BuildPositionIDs(m.Positions)
	counts := make(map[[2]uint32]int)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		t := [3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]}
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa != pb {
				counts[authormeshchair.U32EdgeKey(pa, pb)]++
			}
		}
	}
	for _, c := range counts {
		if c == 1 {
			boundary++
		} else if c > 2 {
			nonManifold++
		}
	}
	return boundary, nonManifold
}

func TestBevelSharpCubeChamfer(t *testing.T) {
	cube := makeSharpTestCube(1.0)
	out, rep, err := authorsolidify.BevelMesh(cube, authorsolidify.BevelOptions{
		Width:           0.1,
		Segments:        1,
		AngleDeg:        30,
		ClampOverlap:    true,
		WeightedNormals: true,
	})
	if err != nil {
		t.Fatalf("BevelMesh: %v", err)
	}
	if rep.BeveledEdges != 12 {
		t.Fatalf("BeveledEdges = %d, want 12", rep.BeveledEdges)
	}
	if rep.BeveledCorners != 8 {
		t.Fatalf("BeveledCorners = %d, want 8", rep.BeveledCorners)
	}
	if rep.After.Triangles != 44 {
		t.Fatalf("After.Triangles = %d, want 44 (12 face + 24 strip + 8 corner)", rep.After.Triangles)
	}
	if rep.After.Triangles <= rep.Before.Triangles {
		t.Fatalf("expected strictly more triangles after bevel (%d -> %d)", rep.Before.Triangles, rep.After.Triangles)
	}

	// Bounding box must be preserved at [-0.5, 0.5]^3.
	for axis := range 3 {
		if math.Abs(rep.After.BoundsMin[axis]-(-0.5)) > 1e-5 || math.Abs(rep.After.BoundsMax[axis]-0.5) > 1e-5 {
			t.Fatalf("axis %d bounds = [%v, %v], want [-0.5, 0.5]", axis, rep.After.BoundsMin[axis], rep.After.BoundsMax[axis])
		}
	}

	// Watertight manifold check.
	boundary, nonManifold := meshPosManifoldStats(out)
	if boundary != 0 || nonManifold != 0 {
		t.Fatalf("beveled cube not watertight manifold: boundary=%d nonManifold=%d", boundary, nonManifold)
	}

	vol := bevelSignedVolume(out)
	if vol <= 0.85 || vol >= 1.0 {
		t.Fatalf("beveled cube volume = %v, want in (0.85, 1.0)", vol)
	}
}

func TestBevelCubeSegmentsRoundedProfile(t *testing.T) {
	cube := makeSharpTestCube(1.0)
	var prevTris int
	var prevVol float64

	for _, segs := range []int{1, 2, 3, 4} {
		out, rep, err := authorsolidify.BevelMesh(cube, authorsolidify.BevelOptions{
			Width:           0.15,
			Segments:        segs,
			AngleDeg:        30,
			ClampOverlap:    true,
			WeightedNormals: true,
		})
		if err != nil {
			t.Fatalf("segments=%d: BevelMesh: %v", segs, err)
		}
		wantTris := 12 + 12*2*segs + 8*segs*segs
		if rep.After.Triangles != wantTris {
			t.Fatalf("segments=%d: triangles = %d, want %d", segs, rep.After.Triangles, wantTris)
		}
		if segs > 1 && rep.After.Triangles <= prevTris {
			t.Fatalf("segments=%d: expected more triangles than previous (%d <= %d)", segs, rep.After.Triangles, prevTris)
		}
		boundary, nonManifold := meshPosManifoldStats(out)
		if boundary != 0 || nonManifold != 0 {
			t.Fatalf("segments=%d: not watertight manifold: boundary=%d nonManifold=%d", segs, boundary, nonManifold)
		}
		vol := bevelSignedVolume(out)
		// Rounded circular arc bevel preserves strictly more volume than a flat chamfer chord.
		if segs == 2 && vol <= prevVol {
			t.Fatalf("segments=2 volume (%v) should exceed segments=1 flat chamfer volume (%v)", vol, prevVol)
		}
		for axis := range 3 {
			if math.Abs(rep.After.BoundsMin[axis]-(-0.5)) > 1e-5 || math.Abs(rep.After.BoundsMax[axis]-0.5) > 1e-5 {
				t.Fatalf("segments=%d axis %d bounds = [%v, %v], want [-0.5, 0.5]", segs, axis, rep.After.BoundsMin[axis], rep.After.BoundsMax[axis])
			}
		}
		prevTris = rep.After.Triangles
		prevVol = vol
	}
}

func TestBevelClampOverlap(t *testing.T) {
	cube := makeSharpTestCube(1.0)
	out, rep, err := authorsolidify.BevelMesh(cube, authorsolidify.BevelOptions{
		Width:           0.9, // exceeds 0.5 half-edge
		Segments:        2,
		AngleDeg:        30,
		ClampOverlap:    true,
		WeightedNormals: true,
	})
	if err != nil {
		t.Fatalf("BevelMesh: %v", err)
	}
	if rep.ClampedWidth <= 0 || rep.ClampedWidth >= 0.5 {
		t.Fatalf("expected ClampedWidth in (0, 0.5), got %v", rep.ClampedWidth)
	}
	boundary, nonManifold := meshPosManifoldStats(out)
	if boundary != 0 || nonManifold != 0 {
		t.Fatalf("clamped cube not watertight manifold: boundary=%d nonManifold=%d", boundary, nonManifold)
	}
	if vol := bevelSignedVolume(out); vol <= 0.4 {
		t.Fatalf("clamped cube volume = %v, want > 0.4", vol)
	}
}

func TestBevelWeightedNormalsFlatFacesExact(t *testing.T) {
	cube := makeSharpTestCube(1.0)
	out, _, err := authorsolidify.BevelMesh(cube, authorsolidify.BevelOptions{
		Width:           0.08,
		Segments:        1,
		AngleDeg:        30,
		ClampOverlap:    true,
		WeightedNormals: true,
	})
	if err != nil {
		t.Fatalf("BevelMesh: %v", err)
	}
	if len(out.Normals) != len(out.Positions) {
		t.Fatalf("normals length %d != positions length %d", len(out.Normals), len(out.Positions))
	}

	// Find all triangles lying strictly on the +Y face (all 3 vertices have Y == 0.5).
	topFaceTris := 0
	for i := 0; i+2 < len(out.Indices); i += 3 {
		i0, i1, i2 := out.Indices[i], out.Indices[i+1], out.Indices[i+2]
		p0, p1, p2 := out.Positions[i0], out.Positions[i1], out.Positions[i2]
		if math.Abs(float64(p0.Y)-0.5) < 1e-4 && math.Abs(float64(p1.Y)-0.5) < 1e-4 && math.Abs(float64(p2.Y)-0.5) < 1e-4 {
			topFaceTris++
			for _, vi := range []uint32{i0, i1, i2} {
				n := out.Normals[vi]
				if math.Abs(float64(n.X)) > 1e-4 || math.Abs(float64(n.Y)-1.0) > 1e-4 || math.Abs(float64(n.Z)) > 1e-4 {
					t.Fatalf("flat +Y face vertex %d normal = %+v, want exact (0, 1, 0)", vi, n)
				}
			}
		}
	}
	if topFaceTris != 2 {
		t.Fatalf("expected 2 triangles on flat +Y face, got %d", topFaceTris)
	}
}

func TestSolidifyFlatQuadToWatertightBox(t *testing.T) {
	quad := makeFlatTestQuad(2.0, 1.0)
	out, rep, err := authorsolidify.BevelMesh(quad, authorsolidify.BevelOptions{
		Width:           0,
		Segments:        1,
		AngleDeg:        30,
		WeightedNormals: true,
		Solidify:        0.2,
		Offset:          -1.0,
		FillRim:         true,
	})
	if err != nil {
		t.Fatalf("BevelMesh solidify: %v", err)
	}
	if rep.RimQuads != 4 {
		t.Fatalf("RimQuads = %d, want 4", rep.RimQuads)
	}
	if rep.After.Triangles != 12 {
		t.Fatalf("After.Triangles = %d, want 12", rep.After.Triangles)
	}
	boundary, nonManifold := meshPosManifoldStats(out)
	if boundary != 0 || nonManifold != 0 {
		t.Fatalf("solidified quad not watertight manifold: boundary=%d nonManifold=%d", boundary, nonManifold)
	}
	vol := bevelSignedVolume(out)
	wantVol := 2.0 * 1.0 * 0.2
	if math.Abs(vol-wantVol) > 1e-4 {
		t.Fatalf("solidified box volume = %v, want %v", vol, wantVol)
	}
	if math.Abs(rep.After.BoundsMin[1]-(-0.2)) > 1e-5 || math.Abs(rep.After.BoundsMax[1]-0.0) > 1e-5 {
		t.Fatalf("offset=-1 Y bounds = [%v, %v], want [-0.2, 0]", rep.After.BoundsMin[1], rep.After.BoundsMax[1])
	}
	if len(out.UVs) != len(out.Positions) {
		t.Fatalf("UVs length %d != positions length %d", len(out.UVs), len(out.Positions))
	}
}

func TestSolidifyAndBevelCombined(t *testing.T) {
	quad := makeFlatTestQuad(1.0, 1.0)
	out, rep, err := authorsolidify.BevelMesh(quad, authorsolidify.BevelOptions{
		Width:           0.02,
		Segments:        2,
		AngleDeg:        30,
		ClampOverlap:    true,
		WeightedNormals: true,
		Solidify:        0.1,
		Offset:          0.0,
		FillRim:         true,
	})
	if err != nil {
		t.Fatalf("BevelMesh combined: %v", err)
	}
	if rep.RimQuads != 4 {
		t.Fatalf("RimQuads = %d, want 4", rep.RimQuads)
	}
	if rep.BeveledEdges != 12 || rep.BeveledCorners != 8 {
		t.Fatalf("expected 12 beveled edges and 8 corners on solidified plate, got edges=%d corners=%d", rep.BeveledEdges, rep.BeveledCorners)
	}
	boundary, nonManifold := meshPosManifoldStats(out)
	if boundary != 0 || nonManifold != 0 {
		t.Fatalf("combined solidify+bevel not watertight manifold: boundary=%d nonManifold=%d", boundary, nonManifold)
	}
	if vol := bevelSignedVolume(out); vol <= 0.05 || vol >= 0.1 {
		t.Fatalf("combined volume = %v, want in (0.05, 0.1)", vol)
	}
	if math.Abs(rep.After.BoundsMin[1]-(-0.05)) > 1e-5 || math.Abs(rep.After.BoundsMax[1]-0.05) > 1e-5 {
		t.Fatalf("offset=0 Y bounds = [%v, %v], want [-0.05, 0.05]", rep.After.BoundsMin[1], rep.After.BoundsMax[1])
	}
}

func TestBevelDeterminism(t *testing.T) {
	cube := makeSharpTestCube(1.0)
	opts := authorsolidify.BevelOptions{
		Width:           0.05,
		Segments:        3,
		AngleDeg:        30,
		ClampOverlap:    true,
		WeightedNormals: true,
	}
	a, repA, err := authorsolidify.BevelMesh(cube, opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	b, repB, err := authorsolidify.BevelMesh(cube, opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if repA != repB {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}
	if len(a.Positions) != len(b.Positions) || len(a.Indices) != len(b.Indices) {
		t.Fatalf("mesh sizes differ: (%d,%d) vs (%d,%d)", len(a.Positions), len(a.Indices), len(b.Positions), len(b.Indices))
	}
	for i := range a.Positions {
		if a.Positions[i] != b.Positions[i] || a.Normals[i] != b.Normals[i] || a.UVs[i] != b.UVs[i] {
			t.Fatalf("vertex %d differs between runs", i)
		}
	}
	for i := range a.Indices {
		if a.Indices[i] != b.Indices[i] {
			t.Fatalf("index %d differs: %d vs %d", i, a.Indices[i], b.Indices[i])
		}
	}
}
