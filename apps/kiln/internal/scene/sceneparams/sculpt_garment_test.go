package sceneparams

import (
	"math"
	"math/rand/v2"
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

// TestSculptGarmentFoldsAndHem writes the folds and the hem of a shirt in each of their forms. The hem follows the cloth as a part of its own, in its own material.
func TestSculptGarmentFoldsAndHem(t *testing.T) {
	gold := strings.Replace(bear, "primitives:", "materials:\n- {name: gold, color: '#d9a441'}\nprimitives:", 1)
	plain := primNamed(t, compileSculptYAML(t, gold+"- {name: top, shape: garment, style: shirt}\n"), "top").Lay.(*scenelay.Garment)
	for _, c := range []struct {
		keys     string
		folded   bool
		hem      bool
		material string
	}{
		{"folds: true", true, false, ""},
		{"folds: 12", true, false, ""},
		{"folds: {count: 12, depth: .006, seed: 3}", true, false, ""},
		{"folds: false, hem: false", false, false, ""},
		{"hem: true", false, true, ""},
		{"hem: .02", false, true, ""},
		{"folds: true, hem: {width: .02, material: gold}", true, true, "gold"},
	} {
		f := compileSculptYAML(t, gold+"- {name: top, shape: garment, style: shirt, "+c.keys+"}\n- {name: belt, shape: band, on: top, pos: [0, .25, 0], width: .03, thickness: .006}\n")
		at := slices.IndexFunc(f.Prims, func(p scenesculpt.CompiledPrim) bool { _, ok := p.Lay.(*scenelay.Garment); return ok })
		cloth := f.Prims[at].Lay.(*scenelay.Garment)
		differs := false
		for _, a := range []float64{.3, .7, 1.1, 2.4, 2.9, 3.3} {
			s, c := math.Sincos(a)
			for r := .15; r < .3; r += .01 {
				q := [3]float64{r * s, .15, r * c}
				differs = differs || cloth.Dist(q) != plain.Dist(q)
			}
		}
		if differs != c.folded {
			t.Errorf("%s: the cloth is folded: %v", c.keys, differs)
		}
		strip, ok := f.Prims[at+1].Lay.(*scenelay.Strip)
		if ok != c.hem {
			t.Errorf("%s: the cloth has a hem: %v", c.keys, ok)
		}
		if !ok {
			continue
		}
		if strip.Garment != cloth || f.Prims[at+1].Group != f.Prims[at].Group || !slices.Contains(f.Groups[f.Prims[at].Group].Members, int32(at+1)) {
			t.Errorf("%s: the hem is no part of the garment's surface", c.keys)
		}
		if got := f.Prims[at+1].Mat != f.Prims[at].Mat; got != (c.material != "") {
			t.Errorf("%s: the hem is of another material: %v", c.keys, got)
		}
	}
	for _, c := range []struct{ line, want string }{
		{"- {shape: garment, style: shirt, folds: true, cut: {folds: .5}}", "drop cut.folds"},
		{"- {shape: garment, style: shirt, folds: 2}", "folds"},
		{"- {shape: garment, style: shirt, hem: {material: lead}}", "lead"},
		{"- {shape: garment, style: shirt, hem: {wide: .1}}", "wide"},
		{"- {shape: sphere, radius: .1, folds: true}", "only a garment or a panel has folds"},
		{"- {shape: sphere, radius: .1, hem: true}", "only a garment or a panel has hem"},
	} {
		if got := compileSculptErr(t, gold+c.line+"\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want it to name %q", c.line, got, c.want)
		}
	}
}

// TestSculptPanelFolds hangs a flag and a skirt in folds with a hem: the bounds hold, the cloth stands out, and the hem lies round it.
func TestSculptPanelFolds(t *testing.T) {
	const head = "version: 1\nresolution: 64\nprimitives:\n"
	flag := "- {name: cloth, shape: panel, outline: [[-.3, -.4], [.3, -.4], [.3, .4], [-.3, .4]], thickness: .012"
	skirt := "- {name: cloth, shape: panel, outline: [[-2, 0], [2, 0], [2, .4], [-2, .4]], wrap: [[.15, .4], [.3, 0]], thickness: .012"
	for _, line := range []string{flag, skirt} {
		flat := compileSculptYAML(t, head+line+"}\n")
		f := compileSculptYAML(t, head+line+", folds: true, hem: .03}\n")
		if len(f.Prims) != 2 {
			t.Fatalf("%d parts, want the cloth and its hem", len(f.Prims))
		}
		rng := rand.New(rand.NewPCG(7, 7))
		for k := range f.Prims {
			cp := &f.Prims[k]
			lo, hi := scenesculpt.PrimBounds(cp)
			inside := 0
			for range 20000 {
				var q [3]float64
				for c := range 3 {
					q[c] = lo[c] + rng.Float64()*(hi[c]-lo[c])
				}
				r := .03 * rng.Float64()
				least, _ := scenesculpt.PrimInterval(cp, q[0], q[1], q[2], r)
				d := scenesculpt.EvalPrim(cp, q[0]+r*(rng.Float64()-.5), q[1]+r*(rng.Float64()-.5), q[2]+r*(rng.Float64()-.5))
				if d < least-1e-9 {
					t.Fatalf("part %d: the bound %.4f at %v radius %.3f exceeds the distance %.4f", k, least, q, r, d)
				}
				if d < 0 {
					inside++
				}
			}
			if inside == 0 {
				t.Errorf("part %d is empty", k)
			}
		}
		_, a := scenesculpt.PrimBounds(&flat.Prims[0])
		_, b := scenesculpt.PrimBounds(&f.Prims[0])
		if b[2] <= a[2]+.005 {
			t.Errorf("the folds stand out from %.3f to %.3f", a[2], b[2])
		}
	}
	for _, c := range []struct{ keys, want string }{
		{"folds: 200", "folds"},
		{"folds: {count: 4, depth: .2}", "depth"},
		{"hem: .5", "hem"},
	} {
		if got := compileSculptErr(t, head+flag+", "+c.keys+"}\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want it to name %q", c.keys, got, c.want)
		}
	}
}
