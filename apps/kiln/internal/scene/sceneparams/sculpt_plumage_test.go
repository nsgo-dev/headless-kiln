package sceneparams

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestPlumageOverJoins covers a body that flows into a neck and two thighs: the feathers lie on the surface the parts make together, so that no seam between them is bare and no feather is under it.
func TestPlumageOverJoins(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
mirror: x
primitives:
- {name: body, shape: ellipsoid, pos: [0, .3, 0], radii: [.1, .11, .2]}
- {name: neck, shape: tube, k: .05, points: [{pos: [0, .62, .2], radius: .03}, {pos: [0, .5, .19], radius: .035}, {pos: [0, .38, .13], radius: .05}, {pos: [0, .33, .06], radius: .05}]}
- {name: thigh, shape: tube, k: .04, points: [{pos: [.05, .28, -.02], radius: .045}, {pos: [.06, .17, 0], radius: .035}, {pos: [.06, .1, 0], radius: .02}]}
- {name: bodyCoat, shape: plumage, on: body, feathers: {size: [.05, .07]}}
- {name: neckCoat, shape: plumage, on: neck, feathers: {size: [.04, .05]}}
- {name: thighCoat, shape: plumage, on: thigh, feathers: {size: [.04, .05]}}
`)
	var coats []*sceneplume.Plumage
	for _, name := range []string{"bodyCoat", "neckCoat", "thighCoat"} {
		coats = append(coats, primNamed(t, f, name).Lay.(*sceneplume.Plumage))
	}
	sdf := func(p [3]float64) float64 { return f.SdfOf(nil, p[0], p[1], p[2]) }
	under, points := 0, 0
	for _, c := range coats {
		pos, _, _ := c.Mesh()
		for _, p := range pos {
			points++
			if sdf(p) < -.002 {
				under++
			}
		}
	}
	if share := float64(under) / float64(points); share > .01 {
		t.Errorf("%.1f%% of the feathers' points are under the skin", 100*share)
	}
	// Rays from a place well outside find the skin all round, away from the ends of the parts.
	bare, n := 0, 0
	for y := .16; y < .56; y += .008 {
		for a := 0.; a < 2*math.Pi; a += .06 {
			in := [3]float64{-math.Sin(a), 0, -math.Cos(a)}
			q := [3]float64{math.Sin(a), y, math.Cos(a)}
			d := sdf(q)
			for k := 0; k < 200 && d > 1e-5 && d < 2; k++ {
				for c := range q {
					q[c] += .7 * d * in[c]
				}
				d = sdf(q)
			}
			if d > 1e-4 || math.Abs(q[2]) > .17 && y < .45 {
				continue
			}
			g := [3]float64{}
			for c := range g {
				lo, hi := q, q
				lo[c] -= 1e-4
				hi[c] += 1e-4
				g[c] = sdf(hi) - sdf(lo)
			}
			g = scenesculpt.Unit3(g)
			n++
			covered := false
			for _, side := range []float64{1, -1} {
				p, o := q, g
				p[0], o[0] = side*p[0], side*o[0]
				for _, c := range coats {
					covered = covered || c.Covers(p, o, .03)
				}
			}
			if !covered {
				bare++
			}
		}
	}
	if share := float64(bare) / float64(n); n < 1000 || share > .03 {
		t.Errorf("%.1f%% of %d places on the skin are bare", 100*share, n)
	}
}
