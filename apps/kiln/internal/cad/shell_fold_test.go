package cad

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestShellFoldIsAnError shells a bevelled box and a bevelled cup at walls thinner and thicker than their 2 mm bottom bevel. Offsetting a rounded corner inward by more than its radius turns it inside out, so the inner wall passed through the floor while kiln cad reported ok and watertight. Every shell must now either keep the wall it asked for, with a surface that never crosses itself, or fail with a cad-geometry error naming the part, the place and a thickness that works.
func TestShellFoldIsAnError(t *testing.T) {
	box := `version: 1
units: mm
parts:
  - name: box
    primitive: box
    size: [80, 30, 50]
    ops:
      - {op: bevel, edges: vertical, width: 6, segments: 6}
      - {op: bevel, edges: bottom_rim, width: 2, segments: 4}
      - {op: shell, thickness: %g, openTop: true}
`
	cup := `version: 1
units: mm
parts:
  - name: cup
    primitive: cylinder
    radius: 20
    height: 40
    ops:
      - {op: bevel, edges: bottom_rim, width: 2, segments: 4}
      - {op: shell, thickness: %g, openTop: true}
`
	cases := []struct {
		name, src string
		th        float64
		fold      bool
	}{
		{"box", box, 1, false},
		{"box", box, 1.5, false},
		{"box", box, 3, true},
		{"cup", cup, 1, false},
		{"cup", cup, 1.5, false},
		{"cup", cup, 3, true},
		{"cup", cup, 4, true},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s_%g", tc.name, tc.th), func(t *testing.T) {
			asm, ds := compileSrc(t, fmt.Sprintf(tc.src, tc.th))
			if !tc.fold {
				if len(ds) != 0 {
					t.Fatalf("diagnostics: %+v", ds)
				}
				m := asm.Parts[0].Mesh
				if n, at := m.SelfIntersections(); n != 0 {
					t.Fatalf("%d self-intersections near %v", n, at)
				}
				w := SampleWallThickness(m)
				want := tc.th * asm.UnitScale
				if math.Abs(w.Min-want) > 0.02*want {
					t.Fatalf("wall min %g, want %g", w.Min, want)
				}
				return
			}
			if !diag.HasErrors(ds) {
				t.Fatalf("shell %g folded without an error", tc.th)
			}
			d := ds[0]
			if d.Code != diag.CodeCADGeometry || d.Object != tc.name || !strings.Contains(d.Message, "passes through itself") || !strings.Contains(d.Fix, "thickness: ") {
				t.Fatalf("diagnostic %+v", d)
			}
		})
	}
}

// TestSelfIntersectionsSeesOverlappingShells checks the detector on two overlapping cubes in one mesh, which cross along a loop, and on a single cube, which never crosses itself.
func TestSelfIntersectionsSeesOverlappingShells(t *testing.T) {
	a, _ := Box(1, 1, 1)
	if n, _ := a.SelfIntersections(); n != 0 {
		t.Fatalf("cube: %d self-intersections", n)
	}
	b, _ := Box(1, 1, 1)
	b.Transform(Mat4Translate(Vec3{0.5, 0.3, 0.2}))
	a.Merge(b)
	n, at := a.SelfIntersections()
	if n == 0 {
		t.Fatal("overlapping cubes: no self-intersection")
	}
	if at.X < 0 || at.X > 0.5 {
		t.Fatalf("crossing at %v, want inside the overlap", at)
	}
}

// TestInsetFoldIsAnError insets the top of a bevelled box: top also selects the bevel's 3 cm strips, and a 14 cm inset turns each inside out. kiln cad reported it watertight; it must now fail on the inset, while the same inset limited to the flat top by a region builds.
func TestInsetFoldIsAnError(t *testing.T) {
	src := `version: 1
parts:
  - name: plate
    primitive: box
    size: [0.8, 0.24, 0.8]
    ops:
      - {op: bevel, edges: all, width: 0.03, segments: 2}
      - {op: inset, faces: %s, amount: 0.14, depth: -0.04}
`
	_, ds := compileSrc(t, fmt.Sprintf(src, "top"))
	if len(ds) != 1 || ds[0].Code != diag.CodeCADGeometry || ds[0].Field != "ops[1]" || !strings.Contains(ds[0].Message, "inset on part \"plate\" made it pass through itself") {
		t.Fatalf("diagnostics: %+v", ds)
	}
	asm, ds := compileSrc(t, fmt.Sprintf(src, "{kind: top, region: {minX: -0.3, maxX: 0.3, minZ: -0.3, maxZ: 0.3}}"))
	if len(ds) != 0 {
		t.Fatalf("diagnostics: %+v", ds)
	}
	assertWatertight(t, "plate", asm.Parts[0].Mesh, 0)
}
