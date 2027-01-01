package sceneparams

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func glowField(t *testing.T, body string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := ParseSculpt("glow.sculpt.yaml", []byte("version: 1\nresolution: 24\n"+body))
	if doc == nil || len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// colorAndLight are the linear colour and the light of f's surface at p.
func colorAndLight(f *sceneclothedit2.SculptField, x, y, z float64) (c, l [3]float64) {
	w, room := make([]float64, len(f.Prims)), make([]float64, len(f.Prims))
	p := [3]float64{x, y, z}
	l = f.LightAt(f, nil, p, w, room)
	return f.BlendColorAt(w, x, y, z), l
}

func nearColor(a, b [3]float64, tol float64) bool {
	for c := range 3 {
		if !(math.Abs(a[c]-b[c]) <= tol) {
			return false
		}
	}
	return true
}

func TestSculptGradientPlaces(t *testing.T) {
	// Red at one end, white at the other: green is how far along p is.
	stops := "stops: [[0, '#ff0000'], [1, '#ffffff']]"
	for _, tc := range []struct {
		name, body string
		// at are points and the t each should have.
		at [][4]float64
	}{
		{"axis over the part", "primitives:\n- {shape: box, pos: [0, 1, 0], size: [1, 2, 1], gradient: {" + stops + "}}\n",
			[][4]float64{{.5, 0, 0, 0}, {.5, 1, 0, .5}, {.5, 2, 0, 1}}},
		{"a negative axis", "primitives:\n- {shape: capsule, a: [0, 0, 0], b: [2, 0, 0], radius: .5, gradient: {axis: -x, " + stops + "}}\n",
			[][4]float64{{2.5, 0, 0, 0}, {1, .5, 0, .5}, {-.5, 0, 0, 1}}},
		{"the axis turns with the part", "primitives:\n- {shape: ellipsoid, radii: [.2, 1, .2], rot: [0, 0, 1.5707963267948966], gradient: {" + stops + "}}\n",
			[][4]float64{{1, 0, 0, 0}, {0, .2, 0, .5}, {-1, 0, 0, 1}}},
		{"between points", "primitives:\n- {shape: box, size: [4, 1, 1], gradient: {from: [-1, 0, 0], to: [1, 0, 0], " + stops + "}}\n",
			[][4]float64{{-2, 0, .5, 0}, {0, 0, .5, .5}, {.5, 0, .5, .75}, {2, 0, .5, 1}}},
		{"outwards", "primitives:\n- {shape: box, size: [4, 1, 1], gradient: {from: [-2, 0, 0], radius: 2, " + stops + "}}\n",
			[][4]float64{{-2, 0, 0, 0}, {-1, 0, 0, .5}, {1, 0, 0, 1}}},
		{"each copy its own", "primitives:\n- {shape: box, size: [1, 1, 1], gradient: {" + stops + "}, repeat: {count: 2, offset: [3, 5, 0]}}\n",
			[][4]float64{{.5, 0, 0, .5}, {3.5, 4.5, 0, 0}, {3.5, 5.5, 0, 1}}},
		{"on the reflection, reflected", "mirror: x\nprimitives:\n- {shape: box, pos: [2, 0, 0], size: [2, 1, 1], gradient: {axis: x, " + stops + "}}\n",
			[][4]float64{{1, 0, .5, 0}, {3, 0, .5, 1}, {-1, 0, .5, 0}, {-2.5, 0, .5, .75}}},
		{"a material over all that wears it", "materials: [{name: m, gradient: {" + stops + "}}]\nprimitives:\n- {shape: sphere, pos: [0, 1, 0], radius: 1, material: m}\n- {shape: sphere, pos: [0, 5, 0], radius: 1, material: m}\n- {shape: sphere, pos: [0, 9, 0], radius: 1}\n",
			[][4]float64{{0, 0, 0, 0}, {0, 2, 0, 2. / 6}, {0, 6, 0, 1}}},
		{"along a tube", "primitives:\n- {shape: tube, points: [{pos: [0, 0, 0], radius: .1}, {pos: [0, 2, 0], radius: .1}], gradient: {from: [0, 0, 0], to: [0, 2, 0], " + stops + "}}\n",
			[][4]float64{{.1, .5, 0, .25}, {.1, 1.5, 0, .75}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := glowField(t, tc.body)
			if _, uniform := f.UniformColor(); uniform {
				t.Error("the colour counts as uniform")
			}
			for _, a := range tc.at {
				if c, _ := colorAndLight(f, a[0], a[1], a[2]); !nearColor(c, [3]float64{1, a[3], a[3]}, 1e-6) {
					t.Errorf("at %v: colour %v, want t %v", a[:3], c, a[3])
				}
			}
			if f.HasLight() {
				t.Error("colours alone give off light")
			}
		})
	}
}

// TestSculptGradientHasNoEdge checks the curve through the stops: it passes through each, stays between its neighbours and turns without a jump in slope, where straight runs would show a band at every stop.
func TestSculptGradientHasNoEdge(t *testing.T) {
	f := glowField(t, "primitives:\n- {shape: box, pos: [0, .5, 0], size: [1, 1, 1], gradient: {stops: [{t: 0, color: '#100000', strength: 0}, {t: .3, color: '#ffffff', strength: 4}, {t: .6, color: '#800000', strength: 1}, {t: .9, color: '#400000', strength: 0}]}}\n")
	light := func(y float64) float64 { _, l := colorAndLight(f, .5, y, 0); return l[0] }
	for _, s := range [][2]float64{{0, 0}, {.3, 4}, {.9, 0}, {1, 0}} {
		if got := light(s[0]); math.Abs(got-s[1]) > 1e-6 {
			t.Errorf("light at %v is %v, want %v", s[0], got, s[1])
		}
	}
	const h = 1. / 512
	prev := math.NaN()
	for y := h; y < 1-h; y += h {
		v := light(y)
		if v < 0 || v > 4 {
			t.Fatalf("light at %v is %v, outside its stops", y, v)
		}
		slope := (light(y+h) - v) / h
		if math.Abs(slope-prev) > 1.2 {
			t.Fatalf("the slope jumps from %v to %v at %v", prev, slope, y)
		}
		prev = slope
	}
}

func TestSculptGlowShinesThroughPaint(t *testing.T) {
	const body = `materials:
- {name: paper, color: '#c02010', glow: {color: '#ffffff', strength: 2}}
- {name: dark, color: '#202020', emissive: '#000000'}
- {name: lamp, emissive: '#00ff00', emissiveStrength: 3}
primitives:
- {shape: ellipsoid, radii: [1, 2, 1], material: paper}
- {op: paint, shape: sphere, pos: [1, 0, 0], radius: .3, color: '#000000', colorBlend: 0}
- {op: paint, shape: sphere, pos: [-1, 0, 0], radius: .3, color: '#ffffff', colorBlend: 0}
- {op: paint, shape: sphere, pos: [0, 0, 1], radius: .3, material: dark, colorBlend: 0}
- {op: paint, shape: sphere, pos: [0, 0, -1], radius: .3, material: lamp, colorBlend: 0}
- {op: paint, shape: sphere, pos: [0, 2, 0], radius: .3, gradient: {stops: [{t: 0, color: '#0000ff', strength: 1}]}, colorBlend: 0}
`
	f := glowField(t, body)
	// The lamp hangs in the middle and reaches half the bounds' diagonal, sqrt(6).
	lamp := func(d2 float64) float64 { return 2 * (1 - d2/6) * (1 - d2/6) }
	side := [3]float64{math.Sqrt(.75), 1, 0}
	for _, tc := range []struct {
		what string
		p    [3]float64
		want [3]float64
	}{
		{"bare paper", side, [3]float64{lamp(1.75), lamp(1.75), lamp(1.75)}},
		{"black ink", [3]float64{1, 0, 0}, [3]float64{}},
		{"white paint", [3]float64{-1, 0, 0}, [3]float64{lamp(1), lamp(1), lamp(1)}},
		{"a material that gives off nothing", [3]float64{0, 0, 1}, [3]float64{}},
		{"a material with a light of its own", [3]float64{0, 0, -1}, [3]float64{0, 3, 0}},
		{"a paint with a light of its own", [3]float64{0, 2, 0}, [3]float64{0, 0, 1}},
	} {
		if _, l := colorAndLight(f, tc.p[0], tc.p[1], tc.p[2]); !nearColor(l, tc.want, 1e-5) {
			t.Errorf("%s gives off %v, want %v", tc.what, l, tc.want)
		}
	}
	if f := glowField(t, "materials: [{name: lamp, emissive: '#00ff00'}]\nprimitives:\n- {shape: sphere, radius: 1, material: lamp}\n"); f.HasGradients() || f.HasLight() {
		t.Error("an emissive material alone counts as a gradient, which changes how existing sculpts bake")
	}
}

func TestSculptGradientReadsExpressions(t *testing.T) {
	f := glowField(t, "params: {mid: .25, power: 3}\nprimitives:\n- {shape: box, size: [1, 1, 1], gradient: {stops: [[0, 'ff0000'], ['mid*2', '#00ff00'], {t: 1, color: '#0000ff', strength: power}]}}\n")
	if c, l := colorAndLight(f, .5, 0, 0); !nearColor(c, [3]float64{0, 1, 0}, 1e-6) || !nearColor(l, [3]float64{0, 0, 3}, 1e-6) {
		t.Errorf("colour %v and light %v", c, l)
	}
}

func TestSculptGradientErrors(t *testing.T) {
	ball := func(keys string) string { return "primitives:\n- {shape: sphere, radius: 1, " + keys + "}\n" }
	for _, tc := range []struct{ body, field, msg, fix string }{
		{ball("gradient: {axis: y}"), "primitives[0].gradient.stops", "needs stops", "add stops"},
		{ball("gradient: {axis: up, stops: [[0, '#ffffff']]}"), "primitives[0].gradient.axis", "unknown axis", ""},
		{ball("gradient: {axis: y, radius: 1, stops: [[0, '#ffffff']]}"), "primitives[0].gradient.axis", "not both", "keep axis"},
		{ball("gradient: {from: [0, 0, 0], stops: [[0, '#ffffff']]}"), "primitives[0].gradient.from", "needs from with to or radius", "add to"},
		{ball("gradient: {from: [0, 0, 0], to: [0, 0, 0], stops: [[0, '#ffffff']]}"), "primitives[0].gradient.to", "where the gradient starts", ""},
		{ball("gradient: {stops: [[0, '#ffffff'], [0, '#000000']]}"), "primitives[0].gradient.stops[1]", "increasing t", ""},
		{ball("gradient: {stops: [[2, '#ffffff']]}"), "primitives[0].gradient.stops[0]", "between 0 and 1", "give t"},
		{ball("gradient: {stops: [{t: 0}]}"), "primitives[0].gradient.stops[0]", "no color and no light", "give it a color"},
		{ball("gradient: {stops: [{t: 0, color: '#ffffff', strength: -1}]}"), "primitives[0].gradient.stops[0].strength", "between 0 and", ""},
		{ball("gradient: [[0, '#ffffff'], [1, '#000000']]"), "primitives[0].gradient", "runs along a tube", "write gradient: {axis: y"},
		{ball("glow: {strength: 2}"), "primitives[0].glow.color", "needs a color", "add color"},
		{ball("glow: {color: '#ffffff', radius: 0}"), "primitives[0].glow.radius", "must be positive", ""},
		{"materials: [{name: m, emissive: '#ffffff', gradient: {stops: [{t: 0, color: '#ffffff', strength: 1}]}}]\n" + ball("material: m"), "materials[0].emissive", "says what light", "drop emissive"},
		{"materials: [{name: m, gradient: [[0, '#ffffff']]}]\n" + ball("material: m"), "materials[0].gradient", "not over a material", "write gradient"},
		{"primitives:\n- {shape: tube, points: [{pos: [0, 0, 0], radius: .1, color: '#ffffff'}, {pos: [0, 1, 0], radius: .1}], gradient: {stops: [[0, '#ffffff']]}}\n", "primitives[0].gradient", "points set colours", "drop the other"},
	} {
		doc, ds := ParseSculpt("glow.sculpt.yaml", []byte("version: 1\nresolution: 24\n"+tc.body))
		if len(ds) > 0 {
			t.Errorf("%s: parse: %v", tc.body, ds)
			continue
		}
		_, err := sceneclothedit2.CompileSculpt(doc, 0)
		fe, ok := err.(*scenesculpt.SculptFieldError)
		if !ok || fe.Field != tc.field || !strings.Contains(fe.Msg, tc.msg) || !strings.Contains(fe.Fix, tc.fix) {
			t.Errorf("%s\ngot %#v, want field %s, %q, fix %q", tc.body, err, tc.field, tc.msg, tc.fix)
		}
	}
	for body, want := range map[string]string{
		ball("gradient: {stop: [[0, '#ffffff']]}"):             "stops",
		ball("gradient: {stops: [{t: 0, colour: '#ffffff'}]}"): "color",
		ball("gradient: red"):                                  "a gradient is a mapping",
		ball("gradient: {stops: [[0]]}"):                       "a stop is [t, color]",
		ball("glow: {colour: '#ffffff'}"):                      "color",
	} {
		_, ds := ParseSculpt("glow.sculpt.yaml", []byte("version: 1\n"+body))
		if len(ds) == 0 || !strings.Contains(ds[0].Message+ds[0].Fix, want) {
			t.Errorf("%s: %v, want %q", body, ds, want)
		}
	}
}

// TestCoverTouched checks that a sliver between the texels' centres, which RasterizeAtlas marks at its middle alone, owns every texel it crosses, each read from a point of its own.
func TestCoverTouched(t *testing.T) {
	const size = 64
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}},
		UVs:       []math3d.Vec2{{X: 10.25 / size, Y: 20.1 / size}, {X: 39.75 / size, Y: 20.1 / size}, {X: 39.75 / size, Y: 20.3 / size}},
		Indices:   []uint32{0, 1, 2},
	}
	meshes := []render3d.Mesh{m}
	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)
	scenesculpt.CoverTouched(size, meshes, owner, tris)
	for x := range size {
		bw, _, ok := scenesculpt.AtlasPointBary(size, meshes, tris, owner[20*size+x], x, 20, 0, 0)
		if want := x >= 10 && x < 40; ok != want {
			t.Fatalf("texel %d is covered: %v", x, ok)
		}
		if at := 10.25*bw[0] + 39.75*bw[1] + 39.75*bw[2]; ok && owner[20*size+x] >= 0 && math.Abs(at-float64(x)-.5) > .01 {
			t.Errorf("texel %d reads the triangle at %v", x, at)
		}
		if owner[21*size+x] != scenesculpt.AtlasUncovered || owner[19*size+x] != scenesculpt.AtlasUncovered {
			t.Errorf("a texel beside the sliver at %d is covered", x)
		}
	}
}
