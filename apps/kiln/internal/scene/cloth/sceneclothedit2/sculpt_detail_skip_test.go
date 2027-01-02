package sceneclothedit2

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptDetailSkip checks that leaving out the detail of the primitives and groups that lose the fold gives exactly the field that evaluating every detail does, with and without the normal layers.
func TestSculptDetailSkip(t *testing.T) {
	doc, ds := sceneparams.ParseSculpt("skip.sculpt.yaml", []byte(`version: 1
resolution: 40
mirror: x
groups:
  - {name: hat, op: union, k: 0.03, detail: [{type: voronoi, amplitude: 0.02, scale: 0.09}]}
  - {name: bite, op: subtract, k: 0.02, detail: [{type: fbm, amplitude: 0.01, scale: 0.05, layer: normal}]}
primitives:
  - {shape: sphere, radius: 0.4, detail: [{type: fbm, amplitude: 0.02, scale: 0.1}, {type: cracks, amplitude: 0.01, scale: 0.08, layer: normal}]}
  - {shape: box, pos: [0.35, 0.1, 0], size: [0.3, 0.2, 0.2], k: 0.05, detail: [{type: ridged, amplitude: 0.015, scale: 0.07}]}
  - {shape: capsule, op: subtract, a: [0, 0, 0.3], b: [0, 0.2, 0.5], radius: 0.08, k: 0.03, detail: [{type: voronoi, amplitude: 0.02, scale: 0.06}]}
  - {shape: ellipsoid, group: hat, pos: [0, 0.4, 0], radii: [0.3, 0.1, 0.3]}
  - {shape: sphere, group: hat, pos: [0.1, 0.5, 0], radius: 0.1, k: 0.04, detail: [{type: stripes, amplitude: 0.01, scale: 0.05, dir: [0, 1, 0]}]}
  - {shape: sphere, group: bite, pos: [0.3, -0.2, 0.2], radius: 0.12}
  - {shape: box, op: intersect, size: [1.2, 1.1, 0.7], k: 0.02, detail: [{type: fbm, amplitude: 0.01, scale: 0.1}]}
`))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The cuts leave a wall thinner than the grid, which the fold below does not hold.
	f.edges, f.groupEdges, f.held = nil, nil, false
	full := func(x, y, z float64) float64 {
		d, gd := 0.0, 0.0
		for n := range f.foldLen(nil) {
			i, _ := f.foldItem(nil, n)
			cp := &f.Prims[i]
			dp, _ := f.PrimDistance(i, x, y, z)
			switch {
			case i == 0:
				d = dp
			case cp.Group < 0:
				d = scenesculpt.SculptCombine(d, dp, cp.Op, cp.K)
			default:
				g := &f.Groups[cp.Group]
				if int32(i) == g.Members[0] {
					gd = dp
				} else {
					gd = scenesculpt.SculptCombine(gd, dp, cp.Op, cp.K)
				}
				if f.groupEnds(nil, n) {
					d = scenesculpt.SculptCombine(d, f.groupDetail(g, gd, x, y, z), g.Op, g.K)
				}
			}
		}
		return d
	}
	rng := rand.New(rand.NewPCG(3, 5))
	for _, normals := range []bool{false, true} {
		f.NormalLayers = normals
		skipped := 0
		for range 20000 {
			x, y, z := rng.Float64()*1.6-0.8, rng.Float64()*1.6-0.8, rng.Float64()*1.6-0.8
			if got, want := f.SDF(x, y, z), full(x, y, z); got != want {
				t.Fatalf("normal layers %v: the field at (%v, %v, %v) is %v; want %v", normals, x, y, z, got, want)
			}
			raw := scenesculpt.EvalPrim(&f.Prims[1], x, y, z)
			if d0, _ := f.PrimDistance(0, x, y, z); f.detailLoses(f.Prims[1].Detail, raw, losesAbove(d0, f.Prims[1].Op, f.Prims[1].K)) {
				skipped++
			}
		}
		if skipped == 0 {
			t.Error("no detail lost the fold anywhere")
		}
	}
	if !math.IsInf(losesAbove(1, "intersect", 0.1), 1) {
		t.Error("an intersect's detail may not be left out: a larger operand wins it")
	}
}
