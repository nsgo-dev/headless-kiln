package cadcompile

import (
	"fmt"
	"testing"
)

// TestBevelRoundsCurvedSeams fillets the seam a union leaves between a pipe and its branch, which is concave, and the rims a cross hole leaves in a pipe, which are convex. The region leaves out the branch's end. Both seams border face fragments of all sizes, on which a per-edge bevel clamped its width to almost nothing and then left non-manifold corners. Each must now come out closed and manifold, with material added along the concave seam and removed along the convex rims, more of it the wider the fillet.
func TestBevelRoundsCurvedSeams(t *testing.T) {
	tee := `version: 1
parts:
  - name: tee
    primitive: cylinder
    radius: 0.6
    height: 4
    segments: 32
    ops:
      - op: union
        part: {primitive: cylinder, radius: 0.5, height: 2, segments: 32, rotDeg: [0, 0, -90], move: [1, 0, 0]}
%s`
	hole := `version: 1
parts:
  - name: pipe
    primitive: cylinder
    radius: 0.6
    height: 4
    segments: 32
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.3, height: 2, segments: 32, rotDeg: [0, 0, -90]}
%s`
	bevel := "      - {op: bevel, edges: {kind: sharp, region: {minY: -1, maxY: 1, maxX: 1}}, width: %g, segments: 3}\n"
	for _, tc := range []struct {
		name, src string
		genus     int
		grows     bool
	}{
		{"tee", tee, 0, true},
		{"pipe", hole, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asm, ds := compileSrc(t, fmt.Sprintf(tc.src, ""))
			if len(ds) != 0 {
				t.Fatalf("diagnostics: %+v", ds)
			}
			prev := asm.Parts[0].Topology.Volume
			for _, w := range []float64{0.04, 0.08, 0.12} {
				asm, ds := compileSrc(t, fmt.Sprintf(tc.src, fmt.Sprintf(bevel, w)))
				if len(ds) != 0 {
					t.Fatalf("width %g: diagnostics: %+v", w, ds)
				}
				m := asm.Parts[0].Mesh
				rep := assertWatertight(t, fmt.Sprintf("%s width %g", tc.name, w), m, tc.genus)
				if n, at := m.SelfIntersections(); n != 0 {
					t.Fatalf("width %g: %d self-intersections near %v", w, n, at)
				}
				if grew := rep.Volume > prev; grew != tc.grows {
					t.Fatalf("width %g: volume %g after %g, want it to grow: %v", w, rep.Volume, prev, tc.grows)
				}
				prev = rep.Volume
			}
		})
	}
}
