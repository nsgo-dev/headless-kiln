package authorbuild

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// scalyFish is a fish of bronze under scales that are one surface with it; lift is what its cover says of their lift.
func scalyFish(lift string) string {
	return `version: 1
name: fish
resolution: 320
triangles: 3000
smoothness: .004
color: '#7a5230'
primitives:
- {name: body, shape: tube, up: [0,0,1], points: [{pos: [.118,.1,0], radius: .004, width: .002},{pos: [.06,.117,0], radius: .0155, width: .011},{pos: [0,.12,0], radius: .016, width: .012},{pos: [-.06,.11,0], radius: .01, width: .0073},{pos: [-.1,.094,0], radius: .005, width: .0032}]}
- {name: tail, shape: tube, up: [0,0,1], points: [{pos: [-.095,.096,0], radius: .0035, width: .005},{pos: [-.125,.099,.002], radius: .0028, width: .01},{pos: [-.15,.107,.006], radius: .0022, width: .004}]}
- {name: fin, shape: tube, up: [0,0,1], points: [{pos: [.05,.139,0], radius: .0025, width: .004},{pos: [.03,.147,0], radius: .0025, width: .011},{pos: [-.03,.137,0], radius: .0022, width: .006}]}
- {name: scales, k: 0, shape: panel, thickness: .003, cover: {on: body, form: scale, along: -x, size: .015, from: .2, to: .93` + lift + `}}
`
}

// TestFullBuildKeepsParts checks that a build on the full grid keeps every part that the draft an agent judges by shows, whether the scales close down to the body or stand open over tunnels, and that only what costs more than the budget is told.
func TestFullBuildKeepsParts(t *testing.T) {
	for _, c := range []struct {
		name, lift string
		tunnels    int
		most       int
	}{
		{"closed", "", 12, 3090},
		{"open", ", lift: .9", math.MaxInt, 12000},
	} {
		t.Run(c.name, func(t *testing.T) {
			build := func(draft bool) ([3]float64, [3]float64, int, int) {
				o := DefaultSculptOptions()
				o.Draft = draft
				var rep SculptReport
				b, err := BuildSculpt(context.Background(), "fish.sculpt.yaml", []byte(scalyFish(c.lift)), o, &rep)
				if err != nil {
					t.Fatal(err)
				}
				m := &b.Scene.Built.Drawables[0].Parts[0].Mesh
				lo, hi := [3]float64{1, 1, 1}, [3]float64{-1, -1, -1}
				at := map[[3]float32]int{}
				vert := func(k int) int {
					p := m.Positions[m.Indices[k]]
					for a, x := range []float32{p.X, p.Y, p.Z} {
						lo[a], hi[a] = min(lo[a], float64(x)), max(hi[a], float64(x))
					}
					key := [3]float32{p.X, p.Y, p.Z}
					if _, ok := at[key]; !ok {
						at[key] = len(at)
					}
					return at[key]
				}
				edges := map[[2]int]bool{}
				for k := 0; k < len(m.Indices); k += 3 {
					a, b, c := vert(k), vert(k+1), vert(k+2)
					for _, e := range [][2]int{{a, b}, {b, c}, {c, a}} {
						edges[[2]int{min(e[0], e[1]), max(e[0], e[1])}] = true
					}
				}
				tris := len(m.Indices) / 3
				told := 0
				for _, d := range rep.Diagnostics {
					if d.Code == diag.CodeSculptPartLost {
						told++
						t.Log(d.Message)
						if !strings.Contains(d.Message, "mm") || d.Line == 0 {
							t.Errorf("the warning says %q on line %d", d.Message, d.Line)
						}
					}
				}
				if told > 0 && tris <= 3060 {
					t.Errorf("draft %v: %d triangles of 3000, told %d times", draft, tris, told)
				}
				return lo, hi, tris, 1 - (len(at)-len(edges)+tris)/2
			}
			dlo, dhi, _, _ := build(true)
			lo, hi, tris, tunnels := build(false)
			t.Logf("draft %v to %v, full %v to %v, %d triangles, %d tunnels", dlo, dhi, lo, hi, tris, tunnels)
			for a := range 3 {
				if lo[a] > dlo[a]+.003 || hi[a] < dhi[a]-.003 {
					t.Errorf("axis %d: the full build reaches from %.4f to %.4f, its draft from %.4f to %.4f", a, lo[a], hi[a], dlo[a], dhi[a])
				}
			}
			if tunnels > c.tunnels {
				t.Errorf("%d tunnels are left under the scales", tunnels)
			}
			if tris > c.most {
				t.Errorf("%d triangles", tris)
			}
		})
	}
}

// TestCoveredVesselKeepsItsInside checks that scales fused with a closed vessel leave its inner wall, which shows through a glass, while the pockets they enclose themselves are gone.
func TestCoveredVesselKeepsItsInside(t *testing.T) {
	const vessel = `version: 1
name: vessel
resolution: 160
primitives:
- {name: body, shape: sphere, pos: [0,.1,0], radius: .1}
- {name: inside, shape: sphere, op: subtract, pos: [0,.1,0], radius: .085}
- {name: scales, k: 0, shape: panel, thickness: .004, cover: {on: body, form: scale, size: .03}}
`
	b, err := BuildSculpt(context.Background(), "vessel.sculpt.yaml", []byte(vessel), DefaultSculptOptions(), new(SculptReport))
	if err != nil {
		t.Fatal(err)
	}
	m := b.Scene.Built.Drawables[0].Parts[0].Mesh
	islands := scenescatter.MeshLooseIslands(m)
	if len(islands) != 2 {
		t.Errorf("%d pieces, want the outside and the inside", len(islands))
	}
	inner := 0
	for _, p := range m.Positions {
		if r := math.Hypot(math.Hypot(float64(p.X), float64(p.Y)-.1), float64(p.Z)); r < .0875 {
			inner++
		}
	}
	if inner < 1000 {
		t.Errorf("%d vertices are left of the inner wall", inner)
	}
}
