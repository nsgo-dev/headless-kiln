package sceneparams

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const legBody = `version: 1
resolution: 64
mirror: x
primitives:
- {name: trunk, shape: capsule, a: [0, .5, -.3], b: [0, .5, .3], radius: .12}
`

func TestSculptLeg(t *testing.T) {
	f := compileSculptYAML(t, legBody+"- {name: fore, shape: leg, a: [.08, .5, .25], b: [.08, 0, .26]}\n- {name: back, shape: leg, a: [.08, .52, -.25], b: [.08, 0, -.25]}\n")
	feet, horn := map[int]int{}, 0
	legLow, footHigh := math.Inf(1), math.Inf(-1)
	for i := range f.Prims {
		p := &f.Prims[i]
		if f.Materials[p.Mat].Name == "claw" {
			horn++
		}
		if p.Group < 0 {
			lo, _ := scenesculpt.PrimBounds(p)
			if lo[1] < .03 {
				t.Errorf("%s reaches the ground outside its foot", f.Names[f.Srcs[i]])
			}
			legLow = math.Min(legLow, lo[1])
			continue
		}
		g := &f.Groups[p.Group]
		if !g.Separate || !g.Foot || g.Hand == nil || *g.Hand != 0 {
			t.Fatalf("the foot %q is no surface of its own with no fillet to its leg", g.Name)
		}
		feet[int(p.Group)]++
		if _, hi := scenesculpt.PrimBounds(p); p.Op != "subtract" {
			footHigh = math.Max(footHigh, hi[1])
		}
	}
	// Leg and foot run over a stretch of each other, on which they share their surface.
	if footHigh-legLow < .015 {
		t.Errorf("the leg ends at %.3f and the foot at %.3f", legLow, footHigh)
	}
	if len(feet) != 2 || horn == 0 {
		t.Errorf("%d feet and %d solids of horn", len(feet), horn)
	}
	// The dewclaw and the fifth toe are a foreleg's alone, and a hind leg has a cord at its heel.
	if f.Groups[0].Name != "foreFoot" || feet[0] <= feet[1] {
		t.Errorf("the forefoot has %d solids and the hind foot %d", feet[0], feet[1])
	}
}

// TestSculptLegStandsFlat cuts the sole of every style level with the ground.
func TestSculptLegStandsFlat(t *testing.T) {
	for _, style := range []string{"paw", "cat", "bear", "cloven", "hoof", "hare", "bird", "lizard"} {
		f := compileSculptYAML(t, legBody+"- {shape: leg, style: "+style+", a: [.08, .5, .25], b: [.08, 0, .25]}\n")
		pieces, _, err := f.PolygonizeShells(scenesculpt.SculptMaxSampledTriangles)
		if err != nil {
			t.Fatal(err)
		}
		low, sole := math.Inf(1), 0.0
		for _, p := range pieces {
			if p.Tag == 0 {
				continue
			}
			m := p.Mesh
			for k := 0; k+2 < len(m.Indices); k += 3 {
				a, b, c := m.Positions[m.Indices[k]], m.Positions[m.Indices[k+1]], m.Positions[m.Indices[k+2]]
				low = min(low, float64(a.Y), float64(b.Y), float64(c.Y))
				if max(a.Y, b.Y, c.Y) < .0015 {
					sole += float64(b.Sub(a).Cross(c.Sub(a)).Len()) / 2
				}
			}
		}
		if low < -.001 || low > .001 || sole < 1e-4 {
			t.Errorf("%s: the foot ends at %.4f and stands on %.1f cm²", style, low, 1e4*sole)
		}
	}
}

func TestSculptLegErrors(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"- {shape: leg, style: wheel, a: [.1, .5, 0], b: [.1, 0, 0]}", "wheel"},
		{"- {shape: leg, a: [.1, 0, 0], b: [.1, .5, 0]}", "ground"},
		{"- {shape: leg, a: [.1, .5, 0], b: [.1, 0, 0], leg: {foot: 9}}", "foot"},
		{"- {shape: leg, a: [.1, .5, 0], b: [.1, 0, 0], leg: {claw: ivory}}", "ivory"},
		{"- {shape: leg, a: [.1, .5, 0], b: [.1, 0, 0], leg: {sock: blackish}}", "sock"},
		{"- {shape: leg, a: [.1, .5, 0], b: [.1, 0, 0], radius: .1}", "radius"},
		{"- {shape: leg, a: [.1, .5, 0], b: [.1, 0, 0], op: subtract}", "op"},
		{"- {shape: sphere, radius: .1, leg: {foot: 1}}", "only a leg"},
		{"- {shape: paw, a: [.1, .5, 0], b: [.1, 0, 0]}", "unknown shape"},
	} {
		if err := compileSculptErr(t, legBody+c.line+"\n"); !strings.Contains(err, c.want) {
			t.Errorf("%s: %v", c.line, err)
		}
	}
}

// TestSculptLegGrows makes the same leg at twice the size from the same words.
func TestSculptLegGrows(t *testing.T) {
	top := func(s string) float64 {
		f := compileSculptYAML(t, "version: 1\nresolution: 64\nprimitives:\n- {shape: leg, a: [0, "+s+", 0], b: [0, 0, 0]}\n")
		wide := 0.0
		for i := range f.Prims {
			if p := &f.Prims[i]; p.Op == "union" && p.Group >= 0 {
				_, hi := scenesculpt.PrimBounds(p)
				wide = math.Max(wide, hi[2])
			}
		}
		return wide
	}
	if a, b := top(".5"), top("1"); math.Abs(b-2*a) > 1e-6 {
		t.Errorf("the toes reach %g on a leg of .5 and %g on one of 1", a, b)
	}
}
