package sceneclothedit2

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestQuadPairingCube(t *testing.T) {
	m := cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)
	res := scenemesh.PairTrisToQuads(m, scenemesh.DefaultQuadMaxAngleDeg)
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

func TestTopologyGameAudit(t *testing.T) {
	t.Run("clean_cube", func(t *testing.T) {
		m := cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1)
		gt := scenemesh.AuditGameTopology(m)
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
		gt := scenemesh.AuditGameTopology(m)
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
		if gt := scenemesh.AuditGameTopology(sliver); gt.SliverTriangles != 1 {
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
		gtCone := scenemesh.AuditGameTopology(cone)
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
		if gtNM := scenemesh.AuditGameTopology(nm); gtNM.NonManifoldEdges != 1 {
			t.Errorf("nonManifoldEdges = %d, want 1", gtNM.NonManifoldEdges)
		}

		// Two cubes that touch along an edge are each manifold, in one part or in two; so is a fin standing on another part.
		a, b := cubeMesh(render3d.Mesh{}, [3]float32{0, 0, 0}, 1), cubeMesh(render3d.Mesh{}, [3]float32{1, 1, 0}, 1)
		both := cubeMesh(a, [3]float32{1, 1, 0}, 1)
		if n := scenemesh.AuditGameTopology(both).NonManifoldEdges; n != 0 {
			t.Errorf("two touching cubes in one part: %d non-manifold edges, want 0", n)
		}
		if n := scenemesh.AuditGameTopologyParts([]render3d.Mesh{a, b}).NonManifoldEdges; n != 0 {
			t.Errorf("two touching cubes in two parts: %d non-manifold edges, want 0", n)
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
