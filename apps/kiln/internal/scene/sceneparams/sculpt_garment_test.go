package sceneparams

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// bear is a stout body without clothes.
const bear = `version: 1
resolution: 64
mirror: x
primitives:
- {name: torso, shape: ellipsoid, pos: [0, .25, 0], radii: [.16, .19, .145]}
- {name: foot, shape: ellipsoid, pos: [.085, .04, .055], radii: [.055, .044, .095]}
- {name: arm, shape: tube, points: [{pos: [.1, .37, 0], radius: .046}, {pos: [.2, .29, .02], radius: .042}, {pos: [.27, .19, .06], radius: .04}]}
- {name: head, shape: ellipsoid, mirror: false, pos: [0, .53, .01], radii: [.16, .145, .145]}
`

func TestSculptGarment(t *testing.T) {
	f := compileSculptYAML(t, bear+`- {shape: garment, trim: {width: .012, color: '#e3b04a'}, cut: {buttons: 3, back: cloud, hemBand: wave}}
`)
	vest := primNamed(t, f, "waistcoat")
	g, ok := vest.Lay.(*scenelay.Garment)
	if !ok {
		t.Fatalf("the waistcoat is laid as %T", vest.Lay)
	}
	if vest.MirrorAxis != "" {
		t.Error("the waistcoat is made twice")
	}
	if vest.Group < 0 || !f.Groups[vest.Group].Separate {
		t.Error("the waistcoat is no surface of its own")
	}
	if lo, hi := g.Bounds(); math.Abs(lo[0]+hi[0]) > .01 || lo[1] < .05 || hi[1] > .46 {
		t.Errorf("the waistcoat fills %v to %v", lo, hi)
	}
	// Its buttons and ornaments are paints after it: the band, the medallion and its ring, and the buttons.
	paints := 0
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" && f.Srcs[i] == f.Srcs[slices.IndexFunc(f.Prims, func(p scenesculpt.CompiledPrim) bool { return p.Lay == vest.Lay })] {
			paints++
		}
	}
	if paints < 4 {
		t.Errorf("%d paints follow the waistcoat, want its hem band, medallion, ring and buttons", paints)
	}
}

// TestSculptGarmentOrder writes the garment before the head, whose neck it is cut for all the same.
func TestSculptGarmentOrder(t *testing.T) {
	line := "- {name: coat, shape: garment, style: jacket}\n"
	at := strings.Index(bear, "- {name: head")
	after, before := compileSculptYAML(t, bear+line), compileSculptYAML(t, bear[:at]+line+bear[at:])
	a, b := primNamed(t, after, "coat"), primNamed(t, before, "coat")
	for _, q := range [][3]float64{{.02, .43, .06}, {.1, .4, .1}, {0, .2, .15}, {.2, .3, .05}} {
		if x, y := scenesculpt.EvalPrim(a, q[0], q[1], q[2]), scenesculpt.EvalPrim(b, q[0], q[1], q[2]); x != y {
			t.Errorf("at %v the coat is %g off written last and %g written before the head", q, x, y)
		}
	}
}

// TestSculptGarmentLayers wears a waistcoat over a shirt, which stays inside it.
func TestSculptGarmentLayers(t *testing.T) {
	f := compileSculptYAML(t, bear+"- {shape: garment, style: shirt}\n- {shape: garment, style: waistcoat}\n")
	shirt, vest := primNamed(t, f, "shirt"), primNamed(t, f, "waistcoat")
	in := 0
	for _, a := range []float64{2.6, 2.9, 3.14, 3.4, 3.7} {
		s, c := math.Sincos(a)
		outer := func(cp *scenesculpt.CompiledPrim) float64 {
			for r := .3; r > .05; r -= .0005 {
				if scenesculpt.EvalPrim(cp, r*s, .27, r*c) < 0 {
					return r
				}
			}
			return 0
		}
		if x, y := outer(shirt), outer(vest); x < y {
			in++
		}
	}
	if in < 5 {
		t.Errorf("the shirt lies inside the waistcoat at %d of 5 places round the back", in)
	}
}

func TestSculptGarmentErrors(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"- {shape: garment, style: tutu}", "tutu"},
		{"- {shape: garment, cut: {collar: ruff}}", "ruff"},
		{"- {shape: garment, pos: [0, 1, 0]}", "pos"},
		{"- {shape: garment, op: subtract}", "cloth of its own"},
		{"- {shape: garment, on: nobody}", "nobody"},
		{"- {shape: garment, ornament: wave}", "ornament"},
		{"- {shape: sphere, radius: .1, cut: {hem: .2}}", "only a garment has cut"},
	} {
		if got := compileSculptErr(t, bear+c.line+"\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want it to name %q", c.line, got, c.want)
		}
	}
	if got := compileSculptErr(t, "version: 1\nprimitives:\n- {name: rock, shape: sphere, radius: .2}\n- {shape: garment}\n"); !strings.Contains(got, "no part before it") {
		t.Errorf("a garment without a body: %q", got)
	}
}
