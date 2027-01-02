package cadcompile

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// brushTurn returns the sections of a flat stroke 0.2 wide that turns half round within the radius r.
func brushTurn(r float64) string {
	var secs []string
	for i := range 13 {
		a := math.Pi * float64(i) / 12
		var pts []string
		for _, p := range [][2]float64{{-0.1, 0}, {-0.1, 0.01}, {-0.07, 0.015}, {0.07, 0.015}, {0.1, 0.01}, {0.1, 0}} {
			pts = append(pts, fmt.Sprintf("[%.4f, %.4f, %.4f]", (r+p[0])*math.Cos(a), (r+p[0])*math.Sin(a), p[1]))
		}
		secs = append(secs, "["+strings.Join(pts, ", ")+"]")
	}
	return "[" + strings.Join(secs, ", ") + "]"
}

// TestCrossingStripsBuild lays strokes that double back in a bend. Alone they are built with one warning each, whatever the count, and stay errors for an output of solids and where an op works on one.
func TestCrossingStripsBuild(t *testing.T) {
	tight := "primitive: loft, sections: " + brushTurn(0.08)
	asm, ds := compileSrc(t, "version: 1\nunits: m\nedges: true\nparts:\n  - {name: one, "+tight+"}\n  - {name: wide, primitive: loft, sections: "+brushTurn(0.3)+"}\n  - {name: two, "+tight+", move: [1, 0, 0]}\n")
	if asm == nil || len(asm.Parts) != 3 || len(ds) != 2 {
		t.Fatalf("built %+v with %+v", asm, ds)
	}
	for i, name := range []string{"one", "two"} {
		if d := ds[i]; d.Severity != diag.Warning || d.Code != diag.CodeCADGeometry || d.Object != name || !strings.Contains(d.Message, "it is built and renders") || !strings.Contains(d.Fix, "sections[0] and sections[1] cut into each other") || !strings.Contains(d.Fix, "narrow the sections") {
			t.Errorf("stroke %s: %+v", name, d)
		}
	}
	if asm.Watertight {
		t.Error("the model counts as solid")
	}
	asm.RequireSolids(ds, "a .stl")
	for _, d := range ds {
		if d.Severity != diag.Error || !strings.Contains(d.Message, "bounds no solid, as a .stl needs") {
			t.Errorf("for a slicer: %+v", d)
		}
	}
	if _, ds := compileSrc(t, "version: 1\nunits: m\nparts:\n  - {name: one, "+tight+", ops: [{op: union, part: {primitive: box, size: [0.1, 0.1, 0.1], move: [0.05, 0, 0]}}]}\n"); !diag.HasErrors(ds) {
		t.Errorf("a union with a stroke that crosses itself gave %+v", ds)
	}
}

// TestFoldedClothNamesItsSection hangs a cloth over an edge with the upper points of the turn outside the bend: the warning names the section to change.
func TestFoldedClothNamesItsSection(t *testing.T) {
	_, ds := compileSrc(t, `version: 1
units: m
parts:
  - name: cloth
    primitive: loft
    sections:
      - [[0, 0.6, 0.2], [0.15, 0.6, 0.2], [0.15, 0.6, 0.21], [0, 0.6, 0.21]]
      - [[0, 0.69, 0.2], [0.15, 0.69, 0.2], [0.15, 0.69, 0.21], [0, 0.69, 0.21]]
      - [[0, 0.75, 0.212], [0.15, 0.75, 0.212], [0.15, 0.762, 0.225], [0, 0.762, 0.225]]
      - [[0, 0.748, 0.262], [0.15, 0.748, 0.262], [0.15, 0.758, 0.262], [0, 0.758, 0.262]]
`)
	if len(ds) != 1 || ds[0].Severity != diag.Warning || !strings.Contains(ds[0].Fix, "bends at sections[2]") || !strings.Contains(ds[0].Fix, "past sections[1] or sections[3]") {
		t.Errorf("a folded cloth gave %+v", ds)
	}
}
