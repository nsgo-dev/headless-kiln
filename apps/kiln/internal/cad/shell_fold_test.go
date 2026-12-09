package cad

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestShellResolvesFolds shells a bevelled box and a bevelled cup at walls from thinner than their 2 mm bottom bevel to thicker than the box's 6 mm vertical rounds. Offsetting a rounded corner inward by more than its radius turns it inside out, so these shells used to fail, and before that came out crossing themselves. Each must now be one closed solid with exactly the volume of the part minus the intersection of its faces' offset half-spaces, which is the true shell of a convex part, and a wall at least as thick as asked; a wall thicker than the cup's radius still fails with a cad-geometry error naming the part, the place and a thickness that works.
func TestShellResolvesFolds(t *testing.T) {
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
	// Volumes in cubic metres from scipy's HalfspaceIntersection of the unshelled part's offset face planes, capped at its top.
	cases := []struct {
		name, src string
		th, vol   float64
	}{
		{"box", box, 1, 1.09472e-5},
		{"box", box, 1.5, 1.62079e-5},
		{"box", box, 2, 2.13288e-5},
		{"box", box, 3, 3.11214e-5},
		{"box", box, 4, 4.02835e-5},
		{"box", box, 6, 5.6788e-5},
		{"box", box, 10, 8.28025e-5},
		{"box", box, 12, 9.25945e-5},
		{"cup", cup, 1, 5.93497e-6},
		{"cup", cup, 1.5, 8.73999e-6},
		{"cup", cup, 2, 1.14388e-5},
		{"cup", cup, 3, 1.65075e-5},
		{"cup", cup, 4, 2.11304e-5},
		{"cup", cup, 6, 2.9113e-5},
		{"cup", cup, 10, 4.05542e-5},
		{"cup", cup, 15, 4.79334e-5},
		{"cup", cup, 25, 0},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s_%g", tc.name, tc.th), func(t *testing.T) {
			asm, ds := compileSrc(t, fmt.Sprintf(tc.src, tc.th))
			if tc.vol == 0 {
				if !diag.HasErrors(ds) {
					t.Fatalf("shell %g thicker than the part built", tc.th)
				}
				d := ds[0]
				if d.Code != diag.CodeCADGeometry || d.Object != tc.name || !strings.Contains(d.Message, "passes through itself") || !strings.Contains(d.Fix, "thickness: ") {
					t.Fatalf("diagnostic %+v", d)
				}
				return
			}
			if len(ds) != 0 {
				t.Fatalf("diagnostics: %+v", ds)
			}
			m := asm.Parts[0].Mesh
			rep := assertWatertight(t, tc.name, m, 0)
			if rep.Shells != 1 {
				t.Fatalf("%d shells, want 1", rep.Shells)
			}
			within(t, "shell volume", rep.Volume, tc.vol, 1e-5)
			if n, at := m.SelfIntersections(); n != 0 {
				t.Fatalf("%d self-intersections near %v", n, at)
			}
			w := SampleWallThickness(m)
			if want := tc.th * asm.UnitScale; w.Min < (1-0.02)*want {
				t.Fatalf("wall min %g, want at least %g", w.Min, want)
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
