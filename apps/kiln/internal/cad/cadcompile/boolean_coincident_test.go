package cadcompile

import (
	"fmt"
	"math"
	"testing"
)

// teeSrc is a pipe tee whose run has outer radius 0.6 and bore 0.4, with a branch of outer radius rb and bore rbi, every cylinder at segs sides.
func teeSrc(segs int, rb, rbi float64) string {
	return fmt.Sprintf(`version: 1
name: tee
up: z
parts:
  - name: tee
    primitive: cylinder
    axis: x
    radius: 0.6
    height: 4
    segments: %[1]d
    ops:
      - op: union
        part: {primitive: cylinder, radius: %[2]g, segments: %[1]d, height: 2, move: [0, 0, 1]}
      - op: subtract
        parts:
          - {primitive: cylinder, axis: x, radius: 0.4, segments: %[1]d, height: 4.4}
          - {primitive: cylinder, radius: %[3]g, segments: %[1]d, height: 2.4, move: [0, 0, 1.2]}
`, segs, rb, rbi)
}

// TestNearCoincidentTeesStayManifold builds tees whose branch radii are within 1e-5 to 1e-4 of the run's, so the seams graze facets and leave slivers thinner than the boolean's tolerances. Each was non-manifold before: a T-junction pass that split edges the mesh already paired, and slivers along nearly tangent faces kept as coplanar or classified by a centroid that rounding put on the wrong side. Each must be watertight with genus 2 and a volume within 0.1% of the same tee with equal radii.
func TestNearCoincidentTeesStayManifold(t *testing.T) {
	cases := []struct {
		segs    int
		rb, rbi float64
	}{
		{64, 0.6, 0.3999},
		{64, 0.5, 0.40001},
		{128, 0.6, 0.39999},
		{128, 0.59999, 0.4},
		{128, 0.5999, 0.40001},
		{192, 0.59999, 0.4},
		{192, 0.5, 0.39999},
		{256, 0.59999, 0.39999},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%d_%g_%g", c.segs, c.rb, c.rbi), func(t *testing.T) {
			got := mustCompile(t, teeSrc(c.segs, c.rb, c.rbi))
			rep := assertWatertight(t, "tee", got.Parts[0].Mesh, 2)
			ref := mustCompile(t, teeSrc(c.segs, math.Round(c.rb*10)/10, 0.4))
			want := ref.Parts[0].Topology.Volume
			if math.Abs(rep.Volume-want) > 1e-3*want {
				t.Fatalf("volume %.6f, want %.6f within 0.1%%", rep.Volume, want)
			}
		})
	}
}
