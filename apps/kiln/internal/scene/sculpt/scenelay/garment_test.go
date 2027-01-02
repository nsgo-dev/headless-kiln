package scenelay

import (
	"errors"
	"math"
	"math/rand/v2"
	"sync/atomic"
	"testing"
)

// limbOf is a limb as thick as r along a line.
func limbOf(r float64, line ...Vec) Limb {
	l := Limb{Line: line, Lo: line[0], Hi: line[0]}
	for range line {
		l.Radius = append(l.Radius, r)
	}
	for _, p := range line {
		for k := range 3 {
			l.Lo[k], l.Hi[k] = min(l.Lo[k], p[k]-r), max(l.Hi[k], p[k]+r)
		}
	}
	l.Solid = func(p Vec) float64 {
		d := math.Inf(1)
		for i := 1; i < len(line); i++ {
			a, b := line[i-1], line[i]
			ab := sub(b, a)
			t := clamp01(dot(sub(p, a), ab) / dot(ab, ab))
			d = min(d, norm(sub(p, add(a, mul(ab, t))))-r)
		}
		return d
	}
	return l
}

// dummy is a figure whose trunk is an ellipsoid of radii r about its middle, h over the ground: a stout one on stubs, or a slender one on legs.
func dummy(r Vec, h float64) *Figure {
	at := func(s Solid, c Vec) Solid { return func(p Vec) float64 { return s(sub(p, c)) } }
	c := Vec{0, h, 0}
	f := &Figure{Trunk: at(egg(r), c), Lo: sub(c, r), Hi: add(c, r), Resolution: 200}
	top := h + r[1]
	f.Head = at(ball(.9*r[0]), Vec{0, top + .6*r[0], 0})
	for _, s := range []float64{1, -1} {
		f.Arms = append(f.Arms, limbOf(.24*r[0], Vec{s * .6 * r[0], h + .62*r[1], 0}, Vec{s * 1.25 * r[0], h + .2*r[1], 0}, Vec{s * 1.6 * r[0], h - .3*r[1], .1}))
		f.Legs = append(f.Legs, limbOf(.34*r[0], Vec{s * .45 * r[0], h - .7*r[1], 0}, Vec{s * .5 * r[0], .34 * r[0], 0}))
	}
	return f
}

var figures = map[string]func() *Figure{
	"stout":   func() *Figure { return dummy(Vec{.165, .2, .15}, .25) },
	"slender": func() *Figure { return dummy(Vec{.13, .26, .09}, 1.0) },
}

func TestGarmentCoversTheBody(t *testing.T) {
	for name, figure := range figures {
		for _, style := range GarmentStyles {
			g, err := NewGarment(figure(), style, nil, Cloth{})
			if err != nil {
				t.Fatalf("%s %s: %v", name, style, err)
			}
			f, p := figure(), &g.plan
			if !(p.thick > 0) || p.thick > .15*p.half {
				t.Errorf("%s %s is %.4f thick on a body %.3f wide", name, style, p.thick, 2*p.half)
			}
			rng := rand.New(rand.NewPCG(3, 9))
			lo, hi := g.Bounds()
			covered, shown := 0, 0
			for range 4000 {
				q := Vec{}
				for k := range 3 {
					q[k] = lo[k] + rng.Float64()*(hi[k]-lo[k])
				}
				// The bounds Interval gives hold in a ball about q.
				r := .02 * p.half * (1 + 20*rng.Float64())
				least, most := g.Interval(q, r)
				for range 3 {
					o := Vec{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}
					at := add(q, mul(o, r*rng.Float64()/max(norm(o), 1e-9)))
					if d := g.Dist(at); d < least-1e-6 || d > most+1e-6 {
						t.Fatalf("%s %s: %.5f at %v is outside %.5f to %.5f", name, style, d, at, least, most)
					}
				}
				// Cloth lies over the trunk well inside its edges.
				k := skin{solid: f.Trunk, reach: 1}
				s, ok := k.settle(q, 1)
				if !ok {
					continue
				}
				pl, ok := g.find(s)
				if !ok || g.read(g.e, &pl) < .12*p.half {
					continue
				}
				n := k.slope(s)
				covered++
				if g.Dist(add(s, mul(n, p.ease+.5*p.thick))) > 0 && g.read(g.h, &pl) > -p.ease {
					shown++
				}
			}
			if style != "cape" && style != "apron" && covered < 50 {
				t.Errorf("%s %s lies over %d of 4000 places", name, style, covered)
			}
			if shown > covered/50 {
				t.Errorf("%s %s: the body shows at %d of %d places", name, style, shown, covered)
			}
		}
	}
}

// TestGarmentFrontIsEven measures the gap of an open front, which stays as wide as open says from the hem's corners up to where the neckline leaves it, and is the same on both sides.
func TestGarmentFrontIsEven(t *testing.T) {
	for name, figure := range figures {
		open := .1
		g, err := NewGarment(figure(), "waistcoat", &CutSpec{Open: &open}, Cloth{})
		if err != nil {
			t.Fatal(err)
		}
		p := &g.plan
		f := figure()
		for _, y := range []float64{p.hem + 1.2*p.corner, (p.hem + 1.2*p.corner + p.v) / 2} {
			var at [2]float64
			for side, s := range []float64{1, -1} {
				at[side] = math.Inf(1)
				for x := 0.0; x < p.half; x += .0005 {
					// The cloth's middle before the body at x.
					z := p.c[2]
					for f.Trunk(Vec{s * x, y, z}) < p.ease+.5*p.thick {
						z += .0005
					}
					if g.Dist(Vec{s * x, y, z}) < 0 {
						at[side] = x
						break
					}
				}
			}
			if math.Abs(at[0]-at[1]) > .002 || math.Abs(at[0]-open/2) > .006 {
				t.Errorf("%s: at height %.3f the front's edges stand %.4f and %.4f off the middle, want %.4f", name, y, at[0], at[1], open/2)
			}
		}
	}
}

func TestGarmentIsTheSameEveryTime(t *testing.T) {
	knots := 4
	sewn := func() *Garment {
		g, err := NewGarment(figures["stout"](), "robe", &CutSpec{Buttons: &knots, ButtonStyle: "knot", Collar: "stand", Pockets: "patch"}, Cloth{Roll: .003})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	a, b := sewn(), sewn()
	lo, hi := a.Bounds()
	if l, h := b.Bounds(); l != lo || h != hi {
		t.Fatalf("bounds %v %v, then %v %v", lo, hi, l, h)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		q := Vec{lo[0] + rng.Float64()*(hi[0]-lo[0]), lo[1] + rng.Float64()*(hi[1]-lo[1]), lo[2] + rng.Float64()*(hi[2]-lo[2])}
		if x, y := a.Dist(q), b.Dist(q); x != y {
			t.Fatalf("%g, then %g at %v", x, y, q)
		}
	}
}

func TestGarmentRefusesWhatItCannotCut(t *testing.T) {
	high, much, half := 9.0, 3.0, .5
	for _, c := range []struct {
		style, key string
		cut        CutSpec
	}{
		{"tutu", "style", CutSpec{}},
		{"jacket", "collar", CutSpec{Collar: "ruff"}},
		{"jacket", "sleeves", CutSpec{Sleeves: &much}},
		{"skirt", "sleeves", CutSpec{Sleeves: &half}},
		{"shirt", "hem", CutSpec{Hem: &high}},
	} {
		_, err := NewGarment(figures["slender"](), c.style, &c.cut, Cloth{})
		var e *Error
		if !errors.As(err, &e) || e.Key != c.key || e.Fix == "" {
			t.Errorf("%s with a wrong %s: %v", c.style, c.key, err)
		}
	}
}

// TestNearStud checks that leaving out the buttons too far off to matter changes no distance.
func TestNearStud(t *testing.T) {
	knots, rng := 4, rand.New(rand.NewPCG(1, 2))
	for _, style := range []string{"round", "knot"} {
		g, err := NewGarment(figures["stout"](), "robe", &CutSpec{Buttons: &knots, ButtonStyle: style}, Cloth{Roll: .003})
		if err != nil {
			t.Fatal(err)
		}
		if len(g.studs) < 2 {
			t.Fatalf("%s: %d buttons", style, len(g.studs))
		}
		size := g.studs[0].size
		for range 20000 {
			s := &g.studs[rng.IntN(len(g.studs))]
			var p Vec
			for c := range p {
				p[c] = s.at[c] + 8*size*(rng.Float64()-.5)
			}
			d := []float64{math.Inf(1), size * (rng.Float64() - .3)}[rng.IntN(2)]
			want := d
			for k := range g.studs {
				want = min(want, g.studs[k].dist(p))
			}
			if got := nearStud(g.studs, p, d); got != want {
				t.Fatalf("%s: %v lies %v from the buttons, want %v", style, p, got, want)
			}
		}
	}
}

// TestGarmentFolds lays a shirt in folds under a belt: it lies flat where the belt holds it, and over and under that it goes in and out round the body, over the seam at the back as well.
func TestGarmentFolds(t *testing.T) {
	for name, figure := range figures {
		cloth := Cloth{Folds: &Folds{Name: "tunic"}}
		f := figure()
		belt := &Belt{At: f.Lo[1] + .4*(f.Hi[1]-f.Lo[1]), Half: .08 * (f.Hi[1] - f.Lo[1])}
		cloth.Belt = belt
		g, err := NewGarment(f, "shirt", nil, cloth)
		if err != nil {
			t.Fatal(err)
		}
		p := &g.plan
		if p.waist != belt.At || p.pleats.Count != 18 || !(p.pleats.Depth > 0) {
			t.Fatalf("%s: gathered at %.3f in %d folds %.4f deep", name, p.waist, p.pleats.Count, p.pleats.Depth)
		}
		// The folds alone, without the body's own shape under them.
		round := func(y float64) (least, most, turns float64) {
			least, most = math.Inf(1), math.Inf(-1)
			up, last := false, 0.0
			const steps = 720
			for k := range steps + 1 {
				s, c := math.Sincos(math.Pi + 2*math.Pi*float64(k)/steps)
				v := g.gathered(Vec{p.c[0] + .1*s, y, p.c[2] + .1*c}, .5*p.half)
				if k > 0 {
					if math.Abs(v-last) > .25*p.pleats.Depth {
						t.Errorf("%s: a step of %.4f in the folds at height %.3f", name, v-last, y)
					}
					if (v > last) != up {
						up, turns = !up, turns+.5
					}
				}
				least, most, last = min(least, v), max(most, v), v
			}
			return
		}
		if _, most, _ := round(belt.At - .9*belt.Half); most > .05*p.pleats.Depth {
			t.Errorf("%s: under its belt the cloth stands out by %.4f", name, most)
		}
		for _, y := range []float64{p.hem + .01, p.waist + belt.Half + .05*p.tall} {
			if least, most, turns := round(y); most-least < p.pleats.Depth || turns < 10 || turns > 30 {
				t.Errorf("%s: %.0f folds from %.4f to %.4f at height %.3f", name, turns, least, most, y)
			}
		}
		checkBall(t, name+" folded", g)
	}
}

// checkBall checks that the bounds l gives hold in balls about places all over its box.
func checkBall(t *testing.T, name string, l Layer) {
	t.Helper()
	rng := rand.New(rand.NewPCG(5, 8))
	lo, hi := l.Bounds()
	inside := 0
	for range 20000 {
		q := Vec{}
		for k := range 3 {
			q[k] = lo[k] + rng.Float64()*(hi[k]-lo[k])
		}
		r := .05 * (hi[1] - lo[1]) * rng.Float64()
		least, most := l.Interval(q, r)
		for range 3 {
			o := Vec{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}
			at := add(q, mul(o, r*rng.Float64()/max(norm(o), 1e-9)))
			d := l.Dist(at)
			if d < least-1e-6 || d > most+1e-6 {
				t.Fatalf("%s: %.5f at %v is outside %.5f to %.5f", name, d, at, least, most)
			}
			if d < 0 {
				inside++
			}
		}
	}
	if inside == 0 {
		t.Errorf("%s is empty", name)
	}
}

// TestGarmentHem turns the edges of each garment over: the strip covers the cloth's edge, both faces of it, and nothing further in than it is wide.
func TestGarmentHem(t *testing.T) {
	for name, figure := range figures {
		for _, style := range GarmentStyles {
			g, err := NewGarment(figure(), style, nil, Cloth{Hem: &Hem{}})
			if err != nil {
				t.Fatal(err)
			}
			s := g.Strip()
			if s == nil {
				t.Errorf("%s %s has no hem", name, style)
				continue
			}
			checkBall(t, name+" "+style+" hem", s)
			rng := rand.New(rand.NewPCG(4, 4))
			lo, hi := g.Bounds()
			edge, bare, deep := 0, 0, 0
			for range 60000 {
				q := Vec{}
				for k := range 3 {
					q[k] = lo[k] + rng.Float64()*(hi[k]-lo[k])
				}
				pl, ok := g.find(q)
				if !ok {
					continue
				}
				in := g.read(g.strip, &pl)
				if g.lap != nil {
					in = min(in, g.read(g.lap, &pl))
				}
				h := math.Abs(g.read(g.h, &pl) - g.plan.ease - g.plan.thick/2)
				if h < .4*g.plan.thick && in > 0 && in < .7*g.plan.hemWide && g.Dist(q) < 0 {
					edge++
					if s.Dist(q) > 0 {
						bare++
					}
				}
				if in > g.plan.hemWide+g.cell && g.lap == nil && s.Dist(q) < 0 {
					deep++
				}
			}
			if edge < 20 || bare > 0 || deep > 0 {
				t.Errorf("%s %s: of %d places in the edge %d are bare, and the hem covers %d further in", name, style, edge, bare, deep)
			}
		}
	}
}

// TestGarmentBodice cuts the sleeves off for a belt round the trunk, and leaves them for a band round an arm.
func TestGarmentBodice(t *testing.T) {
	f := figures["slender"]()
	g, err := NewGarment(f, "shirt", nil, Cloth{})
	if err != nil {
		t.Fatal(err)
	}
	b := g.Bodice(Vec{0, g.plan.waist, 0})
	if b == nil {
		t.Fatal("a belt at the waist goes round the sleeves")
	}
	at, _ := f.Arms[0].place(.6 * g.plan.cuffs[0].end)
	sleeve := add(at, Vec{0, 0, f.Arms[0].Radius[0] + g.plan.ease + g.plan.thick/2})
	if d := g.Dist(sleeve); d >= 0 {
		t.Fatalf("the shirt has no sleeve there, but %.4f off", d)
	}
	if d := b.Dist(sleeve); d < 0 {
		t.Errorf("the sleeve is still there, %.4f deep", -d)
	}
	if g.Bodice(at) != nil {
		t.Error("a band round the sleeve finds none")
	}
}

func TestGarmentRefusesFoldsTwice(t *testing.T) {
	half := .5
	for _, c := range []struct {
		key   string
		cut   *CutSpec
		cloth Cloth
	}{
		{"folds", &CutSpec{Folds: &half}, Cloth{Folds: &Folds{}}},
		{"folds", nil, Cloth{Folds: &Folds{Count: 2}}},
		{"folds", nil, Cloth{Folds: &Folds{Depth: 1}}},
		{"hem", nil, Cloth{Hem: &Hem{Width: 1}}},
	} {
		_, err := NewGarment(figures["slender"](), "shirt", c.cut, c.cloth)
		var e *Error
		if !errors.As(err, &e) || e.Key != c.key || e.Fix == "" {
			t.Errorf("a wrong %s: %v", c.key, err)
		}
	}
}

// TestSoundHeights measures the heights over a body the quick way, which reads it at a part of the nodes, against skin's.
func TestSoundHeights(t *testing.T) {
	for name, figure := range figures {
		f := figure()
		reach := .05
		lo, hi := sub(f.Lo, Vec{.1, .1, .1}), add(f.Hi, Vec{.1, .1, .1})
		l := newLattice(lo, hi, .006, garmentNodes)
		var read atomic.Int64
		h := l.heights(l.sound(func(p Vec) float64 { read.Add(1); return f.Trunk(p) }, f.Lo, f.Hi), reach)
		s := skin{solid: f.Trunk, reach: reach}
		l.each(func(i, x, y, z int) {
			want := s.height(l.node(x, y, z))
			if want > -.02 && want < .06 && math.Abs(float64(h[i])-want) > .0008 {
				t.Errorf("%s: %.4f over the body at %v, want %.4f", name, h[i], l.node(x, y, z), want)
			}
		})
		if part := float64(read.Load()) / float64(l.size()); part > .6 {
			t.Errorf("%s: the body was read at %.2f of the nodes", name, part)
		}
	}
}
