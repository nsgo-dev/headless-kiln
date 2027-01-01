package cadcompile

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestNoTriangleWithoutArea cuts holes that graze the facets of a gear's web and bends a bar whose cut runs a hair beside a strip's edge: no triangle of either may lose its area when it is written in single precision, and both stay the closed solids they were.
func TestNoTriangleWithoutArea(t *testing.T) {
	for name, src := range map[string]string{
		"wheel": `version: 1
units: mm
parts:
  - name: wheel
    primitive: gear
    teeth: 24
    module: 1.15
    thickness: 2.4
    bore: 1.15
    boreSegments: 12
    flankSegments: 3
    rotDeg: [0, 4, 0]
    ops:
      - {op: subtract, part: {primitive: cylinder, radius: 3.174, height: 10, segments: 16, move: [7.176, 0, 0], pattern: {kind: radial, axis: y, count: 6}}}
`,
		"notch": `version: 1
units: m
parts:
  - name: notch
    primitive: box
    size: [.4, .05, .05]
    ops:
      - {op: subtract, part: {primitive: box, size: [.1, .05, .1], move: [0, .025, 0]}}
      - {op: subtract, part: {primitive: box, size: [.1, .05, .1], move: [.000004, .03, 0]}}
`,
	} {
		t.Run(name, func(t *testing.T) {
			doc, ds := cadcore.Parse(name+".cad.yaml", []byte(src))
			if diag.HasErrors(ds) {
				t.Fatal(ds)
			}
			asm, ds := Compile(doc)
			if diag.HasErrors(ds) {
				t.Fatal(ds)
			}
			m := asm.Parts[0].Mesh
			r := m.CheckTopology()
			if !r.Watertight || r.NonManifoldEdges > 0 || r.OrientationErrors > 0 {
				t.Errorf("no closed solid: %+v", r)
			}
			cell := func(x float64) float64 { return math.Round(float64(float32(x)) * 1e5) }
			for _, tri := range m.Triangles() {
				for k := range 3 {
					if a, b := tri[k], tri[(k+1)%3]; cell(a.X) == cell(b.X) && cell(a.Y) == cell(b.Y) && cell(a.Z) == cell(b.Z) {
						t.Fatalf("a triangle has two corners at %v", a)
					}
				}
				if area := tri[1].Sub(tri[0]).Cross(tri[2].Sub(tri[0])).Len() / 2; area < 1e-10 {
					t.Fatalf("the triangle at %v has an area of %g square metres", tri[0], area)
				}
			}
		})
	}
}
