package scene

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestQuadPairingCube(t *testing.T) {
	m := cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)
	res := PairTrisToQuads(m, DefaultQuadMaxAngleDeg)
	if res.Quads != 6 || res.RemainingTris != 0 || res.QuadCoverage != 1.0 {
		t.Fatalf("cube pairing = %+v, want 6 quads, 0 remaining, coverage 1.0", res)
	}
	if len(res.PairedDiagonals) != 6 {
		t.Fatalf("len(PairedDiagonals) = %d, want 6", len(res.PairedDiagonals))
	}
	for ti, mask := range res.HiddenTriEdges {
		if mask == 0 {
			t.Errorf("tri %d has no hidden diagonal edge", ti)
		}
	}
}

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

func TestTopologyGameAudit(t *testing.T) {
	t.Run("clean_cube", func(t *testing.T) {
		m := cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)
		gt := AuditGameTopology(m)
		if gt.Quads != 6 || gt.RemainingTris != 0 || gt.QuadRatio != 1 {
			t.Errorf("cube quads = %+v", gt)
		}
		if gt.BoundaryEdges != 0 || gt.NonManifoldEdges != 0 || gt.HighValencePoles != 0 || gt.SliverTriangles != 0 {
			t.Errorf("cube health = %+v, want all 0", gt)
		}
		// 8 unique vertices all fit in the 16-entry FIFO cache -> 8 misses / 12 tris = 0.6667.
		if math.Abs(gt.ACMR-0.6667) > 1e-4 {
			t.Errorf("cube ACMR = %v, want 0.6667", gt.ACMR)
		}
	})

	t.Run("non_indexed_acmr", func(t *testing.T) {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0},
				{X: 0, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
			},
		}
		gt := AuditGameTopology(m)
		if gt.ACMR != 3 {
			t.Errorf("non-indexed ACMR = %v, want 3", gt.ACMR)
		}
		if gt.Quads != 1 || gt.BoundaryEdges != 4 {
			t.Errorf("non-indexed quad/boundary = %+v, want 1 quad, 4 boundary", gt)
		}
	})

	t.Run("sliver_and_pole_and_nonmanifold", func(t *testing.T) {
		// Sliver triangle: base 10, height 0.1 -> aspect = 100 > 10, minAngle < 5°.
		sliver := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 10, Y: 0, Z: 0},
				{X: 5, Y: 0.1, Z: 0},
			},
		}
		if gt := AuditGameTopology(sliver); gt.SliverTriangles != 1 {
			t.Errorf("sliver count = %d, want 1", gt.SliverTriangles)
		}

		// Steep 6-sided cone: apex has valence 6 and adjacent faces meet at > 40° so no quads pair.
		var cone render3d.Mesh
		cone.Positions = append(cone.Positions, math3d.Vec3{X: 0, Y: 4, Z: 0}) // apex 0
		for i := range 6 {
			a := float64(i) * 2 * math.Pi / 6
			cone.Positions = append(cone.Positions, math3d.Vec3{X: float32(math.Cos(a)), Y: 0, Z: float32(math.Sin(a))})
		}
		for i := range 6 {
			cone.Indices = append(cone.Indices, 0, uint32(1+(i+1)%6), uint32(1+i))
		}
		gtCone := AuditGameTopology(cone)
		if gtCone.HighValencePoles != 1 {
			t.Errorf("cone highValencePoles = %d, want 1", gtCone.HighValencePoles)
		}

		// Non-manifold edge: 3 triangles sharing edge (0, 1).
		nm := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 0.5, Y: 1, Z: 0},
				{X: 0.5, Y: -1, Z: 0},
				{X: 0.5, Y: 0, Z: 1},
			},
			Indices: []uint32{0, 1, 2, 1, 0, 3, 0, 1, 4},
		}
		if gtNM := AuditGameTopology(nm); gtNM.NonManifoldEdges != 1 {
			t.Errorf("nonManifoldEdges = %d, want 1", gtNM.NonManifoldEdges)
		}
	})

	t.Run("analyze_topology_exposes_game_topology", func(t *testing.T) {
		sc := WrapSculptAsScene("box", []scenemodel.Part{{Mesh: cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)}})
		topo := AnalyzeTopology(sc)["box"]
		if topo.GameTopology == nil {
			t.Fatalf("AnalyzeTopology did not populate GameTopology")
		}
		if topo.GameTopology.Quads != 6 || topo.GameTopology.QuadRatio != 1 || topo.GameTopology.HighValencePoles != 0 {
			t.Errorf("GameTopology = %+v, want 6 quads, ratio 1, 0 poles", topo.GameTopology)
		}
	})
}
