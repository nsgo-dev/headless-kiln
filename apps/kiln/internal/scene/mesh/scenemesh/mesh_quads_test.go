package scenemesh

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestQuadPairingCoplanarGrid(t *testing.T) {
	// 2x2 grid of unit squares in XY plane (9 vertices, 8 triangles, all coplanar).
	var m render3d.Mesh
	for y := range 3 {
		for x := range 3 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: 0})
		}
	}
	for y := range 2 {
		for x := range 2 {
			i0 := uint32(y*3 + x)
			i1 := uint32(y*3 + x + 1)
			i2 := uint32((y+1)*3 + x + 1)
			i3 := uint32((y+1)*3 + x)
			m.Indices = append(m.Indices, i0, i1, i2, i0, i2, i3)
		}
	}
	res := PairTrisToQuads(m, 0)
	if res.Quads != 4 || res.RemainingTris != 0 || res.QuadCoverage != 1.0 {
		t.Fatalf("2x2 grid pairing = %+v, want 4 quads, 0 remaining, coverage 1.0", res)
	}
	// Verify every hidden diagonal edge in HiddenTriEdges has length sqrt(2), not a grid edge of length 1.
	for ti := range len(m.Indices) / 3 {
		mask := res.HiddenTriEdges[ti]
		if mask == 0 {
			t.Fatalf("tri %d has no hidden diagonal", ti)
		}
		idx := [3]uint32{m.Indices[ti*3], m.Indices[ti*3+1], m.Indices[ti*3+2]}
		for e := range 3 {
			if mask&(1<<e) == 0 {
				continue
			}
			pa, pb := m.Positions[idx[e]], m.Positions[idx[(e+1)%3]]
			dx, dy := float64(pb.X-pa.X), float64(pb.Y-pa.Y)
			dist := math.Sqrt(dx*dx + dy*dy)
			if math.Abs(dist-math.Sqrt2) > 1e-4 {
				t.Errorf("tri %d hidden edge %d has length %.4f, want sqrt(2) (diagonal)", ti, e, dist)
			}
		}
	}
}

func TestQuadPairingRejections(t *testing.T) {
	t.Run("dihedral_exceeds_max", func(t *testing.T) {
		// Two triangles meeting at 60 degrees along X axis.
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 0.5, Y: 1, Z: 0},
				{X: 0.5, Y: -0.5, Z: float32(math.Sqrt(3) / 2)},
			},
			Indices: []uint32{0, 1, 2, 1, 0, 3},
		}
		res40 := PairTrisToQuads(m, 40)
		if res40.Quads != 0 || res40.RemainingTris != 2 {
			t.Errorf("60-deg fold with max=40: got %+v, want 0 quads", res40)
		}
		res70 := PairTrisToQuads(m, 70)
		if res70.Quads != 1 || res70.RemainingTris != 0 {
			t.Errorf("60-deg fold with max=70: got %+v, want 1 quad", res70)
		}
	})

	t.Run("uv_seam", func(t *testing.T) {
		// Coplanar square split along diagonal with a UV seam.
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0},
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0}, {X: 0.4, Y: 0}, {X: 0.4, Y: 0.4},
				{X: 0.6, Y: 0.6}, {X: 1, Y: 1}, {X: 0.6, Y: 1},
			},
		}
		res := PairTrisToQuads(m, DefaultQuadMaxAngleDeg)
		if res.Quads != 0 {
			t.Errorf("UV seam quad should be rejected, got %+v", res)
		}
	})

	t.Run("sharp_normal_split", func(t *testing.T) {
		// Coplanar square with split normals differing by 90 degrees across the diagonal.
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0},
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
				{X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0},
			},
		}
		res := PairTrisToQuads(m, DefaultQuadMaxAngleDeg)
		if res.Quads != 0 {
			t.Errorf("sharp normal split should be rejected, got %+v", res)
		}
	})

	t.Run("non_convex_dart", func(t *testing.T) {
		// Dart (concave quad): shared diagonal (0,0)-(0.5,0.5), opposite vertices (1,0) and (0,1) -> wait, let's make a true reflex corner!
		// Shared diagonal from (0,0) to (0.3, 0.3), opposite vertices at (1, 0.2) and (0.2, 1):
		// Quad loop (0,0) -> (1, 0.2) -> (0.3, 0.3) -> (0.2, 1) has a reflex (>180°) corner at (0.3, 0.3).
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 0.3, Y: 0.3, Z: 0},
				{X: 0.2, Y: 1, Z: 0},
				{X: 1, Y: 0.2, Z: 0},
			},
			Indices: []uint32{0, 1, 2, 1, 0, 3},
		}
		res := PairTrisToQuads(m, DefaultQuadMaxAngleDeg)
		if res.Quads != 0 {
			t.Errorf("non-convex dart should be rejected, got %+v", res)
		}
	})
}

// TestQuadPairingIsTheSameEachTime pairs a surface whose many faces meet at angles about as far apart as the pairing tells them, where the pairs must not depend on the order a map gives the edges in.
func TestQuadPairingIsTheSameEachTime(t *testing.T) {
	const n = 40
	var m render3d.Mesh
	for j := range n + 1 {
		for i := range n + 1 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(i), Y: float32(3e-6 * math.Sin(float64(7*i*i+11*j*j+5*i*j))), Z: float32(j)})
		}
	}
	for j := range n {
		for i := range n {
			a := uint32(j*(n+1) + i)
			m.Indices = append(m.Indices, a, a+n+1, a+1, a+1, a+n+1, a+n+2)
		}
	}
	want := PairTrisToQuads(m, 40)
	for range 8 {
		if got := PairTrisToQuads(m, 40); got.Quads != want.Quads || !slices.Equal(got.HiddenTriEdges, want.HiddenTriEdges) {
			t.Fatalf("%d quads, then %d others", want.Quads, got.Quads)
		}
	}
}
