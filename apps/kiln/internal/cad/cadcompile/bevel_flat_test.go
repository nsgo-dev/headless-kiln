package cadcompile

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// assertClean fails unless m is closed, does not pass through itself and has no needle triangle.
func assertClean(t *testing.T, name string, m *cadcore.PolyMesh, genus int) cadcore.TopologyReport {
	t.Helper()
	rep := assertWatertight(t, name, m, genus)
	if n, at := m.SelfIntersections(); n != 0 {
		t.Fatalf("%s: %d self-intersections near %v", name, n, at)
	}
	for _, tri := range m.Triangles() {
		a, b, c := tri[1].Sub(tri[0]), tri[2].Sub(tri[1]), tri[0].Sub(tri[2])
		if h := a.Cross(b).Len() / max(a.Len(), b.Len(), c.Len()); !(h > 1e-6) {
			t.Fatalf("%s: triangle %v is %g high", name, tri, h)
		}
	}
	return rep
}

const boredPlate = `version: 1
parts:
  - name: body
    primitive: box
    size: [2, 0.4, 1.2]
    ops:
      - {op: union, part: {primitive: cylinder, radius: 0.35, height: 0.8, segments: 48, move: [0.4, 0.3, 0]}}
      - {op: subtract, part: {primitive: cylinder, radius: 0.2, height: 3, segments: 48, move: [0.4, 0, 0]}}
      - {op: subtract, part: {primitive: cylinder, radius: 0.1, height: 3, segments: 32, pattern: {kind: points, points: [[-0.75, 0, 0.4], [-0.75, 0, -0.4], [-0.2, 0, 0.4], [-0.2, 0, -0.4]]}}}
      - {op: subtract, part: {primitive: box, size: [0.5, 0.3, 0.5], move: [-0.45, 0.2, 0]}}
`

// TestBevelBoredPlate rounds every sharp edge of a plate with a boss, a bore, four holes and a pocket, whose flat faces the booleans leave in fans of thin pieces. The holes lie too near the pocket for two bevels 0.03 wide, so there the rims either side narrow and nothing else does.
func TestBevelBoredPlate(t *testing.T) {
	asm, ds := compileSrc(t, boredPlate)
	if len(ds) != 0 {
		t.Fatalf("diagnostics: %+v", ds)
	}
	uncut := asm.Parts[0].Topology.Volume
	for _, segs := range []int{1, 3, 4} {
		prev := 0.0
		for _, w := range []float64{0.01, 0.02, 0.03} {
			name := fmt.Sprintf("width %g in %d segments", w, segs)
			asm, ds := compileSrc(t, boredPlate+fmt.Sprintf("      - {op: bevel, edges: sharp, width: %g, segments: %d}\n", w, segs))
			if diag.HasErrors(ds) || asm == nil {
				t.Fatalf("%s: %+v", name, ds)
			}
			rep := assertClean(t, name, asm.Parts[0].Mesh, 5)
			off := math.Abs(rep.Volume - uncut)
			if off <= prev || off > 0.02 {
				t.Fatalf("%s: volume %.6f of %.6f, after %.6f off for the narrower width", name, rep.Volume, uncut, prev)
			}
			prev = off
			if w < 0.03 {
				if len(ds) != 0 {
					t.Fatalf("%s: %+v, want the full width", name, ds)
				}
				continue
			}
			if len(ds) != 1 || ds[0].Code != diag.CodeCADBevelClamped || !strings.Contains(ds[0].Message, "narrowed 140 of its 472 edges, down to 0.022") {
				t.Fatalf("%s: %+v, want the rims of the four holes on the pocket's side and the pocket's 12 edges narrowed", name, ds)
			}
		}
	}
}

// TestBevelWidthHoldsWhereThereIsRoom bevels the rims of a plate's bore and of a post too thin for the width asked for, whose top alone must take less.
func TestBevelWidthHoldsWhereThereIsRoom(t *testing.T) {
	src := `version: 1
parts:
  - name: plate
    primitive: box
    size: [4, 0.4, 2]
    ops:
      - {op: subtract, part: {primitive: cylinder, radius: 0.5, height: 1, segments: 32}}
      - {op: union, part: {primitive: box, size: [0.05, 0.5, 0.05], move: [1.5, 0.25, 0]}}
      - {op: bevel, edges: {kind: top_rim, minX: -1.9, maxX: 1.9, minZ: -0.9, maxZ: 0.9}, width: 0.05}
`
	asm, ds := compileSrc(t, src)
	if len(ds) != 1 || ds[0].Code != diag.CodeCADBevelClamped || !strings.Contains(ds[0].Message, "narrowed 4 of its 40 edges, down to 0.0225") {
		t.Fatalf("%+v, want the 4 edges of the post's top narrowed", ds)
	}
	rep := assertClean(t, "plate", asm.Parts[0].Mesh, 1)
	want := 4*0.4*2 - 0.4*regularPolygonArea(32, 0.5) - polygonPrismChamfer(32, 0.5, 0.05) + 0.05*0.05*0.3 - boxTopChamfer(0.05, 0.05, 0.0225) + polygonPrismChamfer(4, 0.05/math.Sqrt2, 0.05)
	if math.Abs(rep.Volume-want) > 1e-6 {
		t.Fatalf("volume %.6f, want %.6f", rep.Volume, want)
	}
}

// TestBevelNarrowsBesideTwoHoles bevels a plate whose two holes stand closer than two widths. The pieces the booleans cut its faces into hide that the rims' bevels cross, which failed the part as passing through itself.
func TestBevelNarrowsBesideTwoHoles(t *testing.T) {
	for _, segs := range []int{1, 3} {
		src := fmt.Sprintf(`version: 1
parts:
  - name: plate
    primitive: box
    size: [1, 0.2, 0.6]
    ops:
      - {op: subtract, part: {primitive: cylinder, radius: 0.1, height: 1, segments: 32, move: [-0.15, 0, 0]}}
      - {op: subtract, part: {primitive: cylinder, radius: 0.1, height: 1, segments: 32, move: [0.15, 0, 0]}}
      - {op: bevel, edges: sharp, width: 0.08, segments: %d}
`, segs)
		asm, ds := compileSrc(t, src)
		if diag.HasErrors(ds) || asm == nil {
			t.Fatalf("%d segments: %+v", segs, ds)
		}
		if len(ds) != 1 || ds[0].Code != diag.CodeCADBevelClamped || !strings.Contains(ds[0].Message, "narrowed 128 of its 140 edges, down to 0.04") {
			t.Fatalf("%d segments: %+v, want the rims of both holes narrowed", segs, ds)
		}
		assertClean(t, "plate", asm.Parts[0].Mesh, 2)
	}
}
