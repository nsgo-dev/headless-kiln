package blendhair

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// curvesGolden is what testdata/gen/make_curves.py records of each Curves object Blender 5.2 evaluates, through Curve to Mesh: the evaluated points in the object's space, the edges between them, and the attributes there, probe_radius holding each point's radius and probe_curve the index of its curve.
type curvesGolden map[string]struct {
	Positions  []float64
	Edges      [][2]int
	Attributes map[string][]float64
}

// TestEvaluateMatchesBlender evaluates the Curves objects of testdata/curves_b52.blend and holds every curve kiln evaluates to Blender's: the same points within 1e-4, open or closed as Blender joins them, with the same radius and attributes, integers and booleans exactly. The Bézier and NURBS curves are skipped.
func TestEvaluateMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/curves_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want curvesGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/curves_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		w, ok := want[o.Name]
		if !ok {
			continue
		}
		seen++
		if o.Curves == nil {
			t.Errorf("%s: no curves read", o.Name)
			continue
		}
		e := Evaluate(o.Curves)
		// Blender's points by curve, in order, and the edges each curve has.
		byCurve := map[int][]int{}
		curveOf := w.Attributes["probe_curve"]
		for i, c := range curveOf {
			byCurve[int(c)] = append(byCurve[int(c)], i)
		}
		edges := map[int]int{}
		for _, ed := range w.Edges {
			edges[int(curveOf[ed[0]])]++
		}
		evaluated := map[int]bool{}
		for k, src := range e.Source {
			evaluated[src] = true
			lo, hi := int(e.Offsets[k]), int(e.Offsets[k+1])
			pts := byCurve[src]
			if hi-lo != len(pts) {
				t.Errorf("%s curve %d: %d evaluated points, Blender %d", o.Name, src, hi-lo, len(pts))
				continue
			}
			wantEdges := hi - lo - 1
			if e.Cyclic[k] && hi-lo > 2 {
				wantEdges = hi - lo
			}
			if edges[src] != wantEdges {
				t.Errorf("%s curve %d: Blender joins its points with %d edges, kiln %d", o.Name, src, edges[src], wantEdges)
			}
			for j, bi := range pts {
				i := lo + j
				for d := range 3 {
					if math.Abs(float64(e.Positions[i][d])-w.Positions[bi*3+d]) > 1e-4 {
						t.Fatalf("%s curve %d point %d: %v, Blender %v", o.Name, src, j, e.Positions[i], w.Positions[bi*3:bi*3+3])
					}
				}
				if math.Abs(float64(e.Radius[i])-w.Attributes["probe_radius"][bi]) > 1e-5 {
					t.Errorf("%s curve %d point %d: radius %v, Blender %v", o.Name, src, j, e.Radius[i], w.Attributes["probe_radius"][bi])
				}
				for _, a := range e.Attributes {
					bv, ok := w.Attributes[a.Name]
					if !ok {
						t.Fatalf("%s: Blender has no attribute %s", o.Name, a.Name)
					}
					n := a.Components
					tol := 1e-4
					if a.Type == "int32" || a.Type == "bool" {
						tol = 0
					}
					for comp := range n {
						if got, want := float64(a.Values[i*n+comp]), bv[bi*n+comp]; math.Abs(got-want) > tol {
							t.Errorf("%s curve %d point %d: %s[%d] %v, Blender %v", o.Name, src, j, a.Name, comp, got, want)
						}
					}
				}
			}
		}
		skipped := 0
		for src := range byCurve {
			if !evaluated[src] {
				skipped++
			}
		}
		wantSkipped := map[string]int{"Mixed": 2}[o.Name]
		if skipped != wantSkipped || e.Skipped[blend.CurveBezier]+e.Skipped[blend.CurveNURBS] != wantSkipped {
			t.Errorf("%s: %d curves of Blender's not evaluated, skipped %v, want %d", o.Name, skipped, e.Skipped, wantSkipped)
		}
	}
	if seen != len(want) {
		t.Errorf("%d of %d Curves objects found", seen, len(want))
	}
}
