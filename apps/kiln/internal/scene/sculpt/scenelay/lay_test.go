package scenelay

import (
	"math"
	"math/rand/v2"
	"testing"
)

var level = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

func ball(r float64) Solid { return func(p Vec) float64 { return norm(p) - r } }

// egg is an ellipsoid by the usual estimate of its distance, which is off away from its surface.
func egg(r Vec) Solid {
	return func(p Vec) float64 {
		k0 := norm(Vec{p[0] / r[0], p[1] / r[1], p[2] / r[2]})
		k1 := norm(Vec{p[0] / (r[0] * r[0]), p[1] / (r[1] * r[1]), p[2] / (r[2] * r[2])})
		if k1 < 1e-9 {
			return -min(r[0], r[1], r[2])
		}
		return k0 * (k0 - 1) / k1
	}
}

// stands is how far q, a point of a layer's outer face, is from the nearest point of the solid, found by walking over its surface.
func stands(s Solid, q Vec) float64 {
	k := skin{s, 1}
	p, _ := k.settle(q, 1)
	best := norm(sub(q, p))
	for step := best / 2; step > 1e-7; step *= .7 {
		for axis := range 3 {
			for _, sign := range []float64{-1, 1} {
				c := p
				c[axis] += sign * step
				if c, ok := k.settle(c, 1); ok && norm(sub(q, c)) < best {
					p, best = c, norm(sub(q, c))
				}
			}
		}
	}
	return best
}

// outer is the outer face of the band at angle a, halfway across it.
func outer(b *Band, a float64) Vec {
	lo, hi := 0.0, norm(sub(b.hi, b.lo))
	d := b.ray(a)
	for range 60 {
		mid := (lo + hi) / 2
		if b.Dist(add(b.Pos, mul(d, mid))) < 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return add(b.Pos, mul(d, lo))
}

func TestBandIsAsThickAsItSays(t *testing.T) {
	cone := func(p Vec) float64 {
		// A disc of radius .1 - y/2 swept up y, whose distance is off by the slope of its side.
		return math.Hypot(p[0], p[2]) - (.1 - .5*p[1])
	}
	for _, c := range []struct {
		name        string
		s           Solid
		r           Vec
		pos         Vec
		thick, wide float64
	}{
		{"ball", ball(.1), Vec{.1, .1, .1}, Vec{}, .01, .04},
		{"egg", egg(Vec{.1, .05, .03}), Vec{.1, .05, .03}, Vec{0, .01, 0}, .005, .02},
		{"head", egg(Vec{.13, .175, .109}), Vec{.13, .175, .109}, Vec{0, -.05, 0}, .01, .04},
		{"cone", cone, Vec{.2, .15, .2}, Vec{0, .02, 0}, .01, .03},
	} {
		b, err := NewBand(c.s, mul(c.r, -1), c.r, c.pos, level, c.wide, c.thick, 0, nil)
		if err != nil {
			t.Fatal(c.name, err)
		}
		for k := range 24 {
			q := outer(b, 2*math.Pi*float64(k)/24)
			if got := stands(c.s, q); math.Abs(got/c.thick-1) > .05 {
				t.Errorf("%s: the band stands %.5f off at angle %d of 24, want %.5f within 5 %%", c.name, got, k, c.thick)
			}
		}
	}
}

func TestBandRoundAPitKeepsItsThicknessAndCloses(t *testing.T) {
	// Two balls side by side have a waist between them that the band follows instead of bridging.
	s := func(p Vec) float64 {
		return min(norm(sub(p, Vec{.06, 0, 0})), norm(sub(p, Vec{-.06, 0, 0}))) - .07
	}
	b, err := NewBand(s, Vec{-.13, -.07, -.07}, Vec{.13, .07, .07}, Vec{}, level, .03, .008, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k := range 360 {
		a := 2 * math.Pi * float64(k) / 360
		q := outer(b, a)
		if b.Dist(add(q, mul(b.ray(a), 2e-4))) <= 0 || b.Dist(sub(q, mul(b.ray(a), 2e-4))) >= 0 {
			t.Fatalf("angle %d: the band is open", k)
		}
		if d := s(q); math.Abs(d-.008) > .0004 {
			t.Fatalf("angle %d: the band stands %.5f off, want .008", k, d)
		}
	}
}

func TestOpenBandEndsAtItsAngles(t *testing.T) {
	b, err := NewBand(ball(.1), Vec{-.1, -.1, -.1}, Vec{.1, .1, .1}, Vec{}, level, .04, .01, 0, &[2]float64{-.5, 2.5})
	if err != nil {
		t.Fatal(err)
	}
	for k := range 63 {
		a := -math.Pi + .1*float64(k)
		in := b.Dist(mul(b.ray(a), .105)) < 0
		if off := min(math.Abs(a+.5), math.Abs(a-2.5)); off > .1 && in != (a > -.5 && a < 2.5) {
			t.Errorf("angle %.1f: inside the band = %v", a, in)
		}
	}
}

func beardOn(t *testing.T, tips ...Vec) *Beard {
	t.Helper()
	r := Vec{.13, .175, .109}
	line := []Vec{{.12, -.04, 0}, {.1, -.07, .05}, {.05, -.08, .09}, {0, -.08, .1}, {-.05, -.08, .09}, {-.1, -.07, .05}, {-.12, -.04, 0}}
	b, err := NewBeard(egg(r), mul(r, -1), r, line, tips, .014, 2.6, 14, 1)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLayerIntervalsHold(t *testing.T) {
	r := Vec{.1, .05, .03}
	open := &[2]float64{-.5, 2.5}
	full, err := NewBand(egg(r), mul(r, -1), r, Vec{}, level, .03, .005, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	part, err := NewBand(egg(r), mul(r, -1), r, Vec{}, level, .03, .005, .002, open)
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	dir := func() Vec { return unit(Vec{rnd.NormFloat64(), rnd.NormFloat64(), rnd.NormFloat64()}) }
	for name, l := range map[string]Layer{"band": full, "open": part, "beard": beardOn(t, Vec{0, -.25, .12}), "fork": beardOn(t, Vec{.04, -.25, .12}, Vec{-.04, -.25, .12})} {
		lo, hi := l.Bounds()
		size := norm(sub(hi, lo))
		bad := 0
		for range 60000 {
			p := Vec{}
			for a := range 3 {
				p[a] = lo[a] + (hi[a]-lo[a])*(1.6*rnd.Float64()-.3)
			}
			// Small balls too, which find a jump.
			r := size * .1 * max(math.Pow(rnd.Float64(), 4), 1e-4)
			a, b := l.Interval(p, r)
			// Deep inside, where no surface runs, a jump does no harm.
			if d := l.Dist(add(p, mul(dir(), r*rnd.Float64()))); max(d, l.Dist(p)) > -.004 && (d < a || d > b) {
				if bad++; bad == 1 {
					t.Logf("%s: %v within %g of %v, where it is %v, is outside %v to %v", name, d, r, p, l.Dist(p), a, b)
				}
			}
			if d := l.Dist(p); d <= 0 && boxDist(p, lo, hi) > 0 {
				t.Fatalf("%s: %v is inside the part but outside its box", name, p)
			}
		}
		if bad > 0 {
			t.Errorf("%s: %d of 60000 distances lie outside their interval", name, bad)
		}
	}
}

func TestBeardStartsFlushAndEndsInAPoint(t *testing.T) {
	head := egg(Vec{.13, .175, .109})
	tip := Vec{0, -.25, .12}
	b := beardOn(t, tip)
	l := &b.locks[0]
	// Just under the line the hair stands no more than a third of its thickness off the face.
	edge, err := b.edge([]Vec{{.12, -.04, 0}, {.1, -.07, .05}, {.05, -.08, .09}, {0, -.08, .1}}, .4)
	if err != nil {
		t.Fatal(err)
	}
	for k, p := range edge {
		out := unit((&b.skin).slope(p))
		if d := b.Dist(add(p, mul(out, .33*b.thickness))); d <= 0 {
			t.Errorf("the beard has a step at point %d of its line", k)
		}
		if head(p) > 1e-4 {
			t.Errorf("point %d of the line is %.5f off the face", k, head(p))
		}
	}
	width := func(along float64) float64 {
		w := 0.0
		c := add(l.root, mul(l.axis, along*l.length))
		for k := range 64 {
			s, co := math.Sincos(2 * math.Pi * float64(k) / 64)
			d := add(mul(l.front, co), mul(l.side, s))
			for r := .2; r > 0; r -= .0005 {
				if b.Dist(add(c, mul(d, r))) < 0 {
					w = max(w, r)
					break
				}
			}
		}
		return w
	}
	last := width(.5)
	for _, a := range []float64{.7, .85, .95, .99} {
		w := width(a)
		if w >= last {
			t.Errorf("the beard is %.4f out at %.2f of its way, no less than before it", w, a)
		}
		last = w
	}
	if last > .012 {
		t.Errorf("the beard ends %.4f wide, not in a point", last)
	}
	if b.Dist(add(tip, mul(l.axis, .003))) <= 0 {
		t.Error("the beard runs past its tip")
	}
}

func TestStitchesAreWhole(t *testing.T) {
	st := Across(.04)
	const total = .6
	n, was, high := 0, false, 0.0
	for k := range 6000 {
		f := st.At(Seam{Depth: st.Inset, Along: total * float64(k) / 6000, Total: total})
		if on := f.Share > .5; on != was {
			was = on
			if on {
				n++
			}
		}
		high = max(high, f.Height)
	}
	if high < .6*st.Relief {
		t.Errorf("the thread is %.5f high, want about %.5f", high, st.Relief)
	}
	if want := int(math.Round(total / (st.Length + st.Gap))); n != want {
		t.Errorf("%d stitches, want %d", n, want)
	}
	if f := st.At(Seam{Depth: .02, Along: 0, Total: total}); f != (Fine{}) {
		t.Errorf("thread in the middle of the strap: %+v", f)
	}
}
