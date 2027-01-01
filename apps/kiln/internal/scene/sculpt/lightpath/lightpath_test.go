package lightpath

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestSurfaceSamplesWhatItEvaluates holds Sample to Eval for each lobe: the light scattered evenly from all sides comes to the same whether directions are drawn from the whole sphere or by Sample, the density adds up to at most one, and no surface gives back more light than it gets.
func TestSurfaceSamplesWhatItEvaluates(t *testing.T) {
	const n = 400000
	for _, c := range []struct {
		name                         string
		rough, metal, transmit, tilt float64
		thin, inside                 bool
	}{
		{"matte", 1, 0, 0, 0.3, true, false},
		{"plastic", 0.5, 0, 0, 1.1, true, false},
		{"metal", 0.4, 1, 0, 0.9, true, false},
		{"frosted pane", 0.6, 0, 1, 0.7, true, false},
		{"into frosted glass", 0.6, 0, 1, 0.7, false, false},
		{"out of frosted glass", 0.6, 0, 1, 0.4, false, true},
		{"half clear plastic", 0.5, 0.2, 0.5, 0.5, false, false},
	} {
		s := NewSurface(vec{0, 0, 1}, unit(vec{math.Sin(c.tilt), 0, math.Cos(c.tilt)}), vec{0.9, 0.6, 0.3}, c.rough, c.metal, c.transmit, 1.5, c.thin, c.inside, AllLobes)
		r := Seed(7)
		var even, drawn vec
		var density float64
		for range n {
			z := 2*r.Float() - 1
			sin, cos := math.Sincos(2 * math.Pi * r.Float())
			w := math.Sqrt(1 - z*z)
			f, pdf := s.Eval(vec{w * cos, w * sin, z})
			even = add(even, scale(f, 4*math.Pi/n))
			density += pdf * 4 * math.Pi / n
			if l, weight, pdf, _, ok := s.Sample([3]float64{r.Float(), r.Float(), r.Float()}); ok {
				if _, again := s.Eval(l); math.Abs(again-pdf) > 1e-9*pdf {
					t.Fatalf("%s: Sample gives density %v, Eval %v", c.name, pdf, again)
				}
				drawn = add(drawn, scale(weight, 1.0/n))
			}
		}
		for k := range 3 {
			if math.Abs(even[k]-drawn[k]) > 0.02 {
				t.Errorf("%s: channel %d gives back %.3f evaluated and %.3f sampled", c.name, k, even[k], drawn[k])
			}
			if drawn[k] > 1.001 || drawn[k] <= 0 {
				t.Errorf("%s: channel %d gives back %.3f of the light", c.name, k, drawn[k])
			}
		}
		// Microfacets that reflect all the light inside the glass let none of the samples picked for passing out.
		if density > 1.03 || density < 0.75 {
			t.Errorf("%s: the density adds up to %.3f", c.name, density)
		}
	}
}

func testLight(kind sceneformat.LightKind, edit func(*sceneformat.LightDoc)) Light {
	node := scene3d.NewNode("")
	node.SetPosition(math3d.Vec3{X: 0.5, Y: 4, Z: -1})
	intensity := float32(3)
	doc := sceneformat.LightDoc{Kind: kind, Intensity: &intensity, Size: [2]float32{2, 1}}
	if edit != nil {
		edit(&doc)
	}
	l, ok := NewLight(&scenemodel.Light{Node: node, Doc: doc})
	if !ok {
		panic("no light")
	}
	return l
}

// TestLightSamplesWhatRaysHit aims at each light with a size from a point and traces the ray back: it must see the light it was told, as densely as it was told. Summed up, the light must be what the light gives without a size.
func TestLightSamplesWhatRaysHit(t *testing.T) {
	p := vec{0.2, 0, -5}
	plain := testLight(sceneformat.LightPoint, nil)
	_, _, want, _, _ := plain.Sample(p, [2]float64{})
	for _, c := range []struct {
		name string
		l    Light
		sum  float64
	}{
		{"bulb", testLight(sceneformat.LightPoint, func(d *sceneformat.LightDoc) { d.Radius = 0.7 }), want[0]},
		{"sun", testLight(sceneformat.LightDirectional, func(d *sceneformat.LightDoc) { d.Angle = 20 }), 3},
		{"panel", testLight(sceneformat.LightArea, nil), 0},
		{"disk", testLight(sceneformat.LightArea, func(d *sceneformat.LightDoc) { d.Shape = sceneformat.AreaDisk }), 0},
	} {
		if !c.l.Sized() {
			t.Fatalf("%s has no size", c.name)
		}
		r := Seed(3)
		const n = 20000
		sum := 0.0
		for range n {
			dir, dist, light, pdf, ok := c.l.Sample(p, [2]float64{r.Float(), r.Float()})
			if !ok {
				t.Fatalf("%s: no light", c.name)
			}
			seen, back, at := c.l.Hit(p, dir, math.Inf(1))
			if back == 0 {
				// The rim of a disc may be missed by a rounding error.
				continue
			}
			if math.Abs(back-pdf) > 1e-5*pdf || math.Abs(seen[0]-light[0]*pdf) > 1e-5*seen[0] || !math.IsInf(dist, 1) && math.Abs(at-dist) > 1e-4*dist {
				t.Fatalf("%s: sampled %v at %v with density %v, hit %v at %v with density %v", c.name, scale(light, pdf), dist, pdf, seen, at, back)
			}
			if _, blocked, _ := c.l.Hit(p, dir, 0.5*min(dist, 1)); blocked != 0 {
				t.Fatalf("%s: seen behind a surface", c.name)
			}
			sum += light[0] * math.Abs(dot(dir, unit(c.l.towards(p)))) / n
		}
		if c.sum > 0 && math.Abs(sum-c.sum) > 0.01*c.sum {
			t.Errorf("%s: a surface facing it receives %.4f, want %.4f", c.name, sum, c.sum)
		}
	}
}

func (l *Light) towards(p vec) vec {
	if l.kind == sun {
		return scale(l.dir, -1)
	}
	return sub(l.pos, p)
}

func TestRandIsRepeatableAndSpread(t *testing.T) {
	a, b := Seed(1, 2), Seed(2, 1)
	if a == b {
		t.Error("the order of the key does not matter")
	}
	sum := 0.0
	for range 10000 {
		x := a.Float()
		if x < 0 || x >= 1 {
			t.Fatalf("%v is not in [0, 1)", x)
		}
		sum += x
	}
	if sum < 4800 || sum > 5200 {
		t.Errorf("10000 numbers add up to %v", sum)
	}
	if c := Seed(1, 2); c.Float() != func() float64 { d := Seed(1, 2); return d.Float() }() {
		t.Error("the same key gives different numbers")
	}
}
