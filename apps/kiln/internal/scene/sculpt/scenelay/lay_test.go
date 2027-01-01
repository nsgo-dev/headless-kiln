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
	k := skin{solid: s, reach: 1}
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
	for k, c := range []struct {
		name string
		l    Layer
	}{{"band", full}, {"open", part}, {"beard", beardOn(t, Vec{0, -.25, .12})}, {"fork", beardOn(t, Vec{.04, -.25, .12}, Vec{-.04, -.25, .12})}} {
		if bad := intervalMisses(t, c.name, c.l, uint64(k), 60000); bad > 0 {
			t.Errorf("%s: %d of 60000 distances lie outside their interval", c.name, bad)
		}
	}
}

// intervalMisses counts how many of n distances at random points lie outside the interval of a ball about them.
func intervalMisses(t *testing.T, name string, l Layer, seed uint64, n int) int {
	t.Helper()
	rnd := rand.New(rand.NewPCG(1, seed))
	lo, hi := l.Bounds()
	size := norm(sub(hi, lo))
	bad := 0
	for range n {
		p := Vec{}
		for a := range 3 {
			p[a] = lo[a] + (hi[a]-lo[a])*(1.6*rnd.Float64()-.3)
		}
		// Small balls too, which find a jump.
		r := size * .1 * max(math.Pow(rnd.Float64(), 4), 1e-4)
		a, b := l.Interval(p, r)
		dir := unit(Vec{rnd.NormFloat64(), rnd.NormFloat64(), rnd.NormFloat64()})
		// Deep inside, where no surface runs, a jump does no harm.
		if d := l.Dist(add(p, mul(dir, r*rnd.Float64()))); max(d, l.Dist(p)) > -.004 && (d < a || d > b) {
			if bad++; bad == 1 {
				t.Logf("%s: %v within %g of %v, where it is %v, is outside %v to %v", name, d, r, p, l.Dist(p), a, b)
			}
		}
		if d := l.Dist(p); d <= 0 && boxDist(p, lo, hi) > 0 {
			t.Fatalf("%s: %v is inside the part but outside its box", name, p)
		}
	}
	return bad
}

// TestBandIntervalHoldsAcrossItsBox looks where the box cuts off the bulge of a rolled edge, which the distance jumps across.
func TestBandIntervalHoldsAcrossItsBox(t *testing.T) {
	r := Vec{.1, .05, .03}
	b, err := NewBand(egg(r), mul(r, -1), r, Vec{}, level, .03, .005, .002, &[2]float64{-.5, 2.5})
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewPCG(5, 1))
	for _, c := range []struct {
		p Vec
		r float64
	}{{Vec{0.09922734532199595, 0.014989699925721415, 0.0016810831029970413}, 1.1e-4}, {Vec{0.1002441093961918, 0.015001312012768733, -0.001790975626156266}, 6.4e-6}} {
		lo, hi := b.Interval(c.p, c.r)
		for range 2000 {
			dir := unit(Vec{rnd.NormFloat64(), rnd.NormFloat64(), rnd.NormFloat64()})
			if d := b.Dist(add(c.p, mul(dir, c.r*math.Cbrt(rnd.Float64())))); d < lo || d > hi {
				t.Fatalf("%v within %g of %v is outside %v to %v", d, c.r, c.p, lo, hi)
			}
		}
	}
}

// lobed is an egg of count panels that meet in creases depth deep about Y, its distance scaled to change no faster than a point moves.
func lobed(r Vec, count, depth float64) Solid {
	plain := egg(r)
	rising := depth / min(r[0], r[2])
	inv := 1 / math.Hypot(1+rising, 2*rising*count/math.Pi)
	return func(p Vec) float64 {
		u, v := p[0]/r[0], p[2]/r[2]
		t := math.Atan2(u, v) * count / (2 * math.Pi)
		across := 2 * math.Abs(t-math.Round(t))
		return (plain(p) + depth*across*across*min(math.Hypot(u, v), 1)) * inv
	}
}

// TestLayerIntervalsHoldOverCreases lays a band and a beard on deep sharp lobes, where the height over the body jumps from one side of a groove to the other.
func TestLayerIntervalsHoldOverCreases(t *testing.T) {
	r := Vec{.25, .21, .25}
	band, err := NewBand(lobed(r, 14, .075), mul(r, -1), r, Vec{0, .02, 0}, level, .05, .01, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	rolled, err := NewBand(lobed(r, 14, .075), mul(r, -1), r, Vec{0, .02, 0}, level, .05, .01, .003, &[2]float64{-1, 2})
	if err != nil {
		t.Fatal(err)
	}
	head := Vec{.13, .175, .109}
	line := []Vec{{.12, -.04, 0}, {.1, -.07, .05}, {.05, -.08, .09}, {0, -.08, .1}, {-.05, -.08, .09}, {-.1, -.07, .05}, {-.12, -.04, 0}}
	beard, err := NewBeard(lobed(head, 12, .03), mul(head, -1), head, line, []Vec{{0, -.25, .12}}, .014, 2.6, 14, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Each ball holds surface although the distance at its middle, falling at most twice as fast as a point moves, would not reach 0.
	lost := 0
	for _, c := range []struct {
		p, q Vec
		r    float64
	}{
		{Vec{0.18864614241092922, 0.02768410684153488, -0.09090515773414277}, Vec{0.18843632597700005, 0.027805990783187007, -0.09090522300670335}, 3.0742e-4},
		{Vec{0.04704678995803741, 0.013296827955810712, 0.20621967876903785}, Vec{0.04700489715698494, 0.013239388381547016, 0.2062358471378551}, 9.0196e-5},
		{Vec{0.1279444869123916, 0.0346271525807233, -0.16052255473426708}, Vec{0.12789944935296507, 0.03460670917810862, -0.16049516454889814}, 5.8697e-5},
	} {
		band.Creased = false
		if lo, _ := band.Interval(c.p, c.r); lo > 0 && band.Dist(c.q) <= 0 {
			lost++
		}
		band.Creased = true
		if lo, hi := band.Interval(c.p, c.r); band.Dist(c.q) < lo || band.Dist(c.q) > hi {
			t.Errorf("%v at %v is outside %v to %v, its interval within %g of %v", band.Dist(c.q), c.q, lo, hi, c.r, c.p)
		}
	}
	if lost == 0 {
		t.Error("no case needs the wider interval")
	}
	rolled.Creased, beard.Creased = true, true
	for k, c := range []struct {
		name string
		l    Layer
	}{{"band", band}, {"rolled", rolled}, {"beard", beard}} {
		for s := range 4 {
			if bad := intervalMisses(t, c.name, c.l, uint64(100*k+s+20), 60000); bad > 0 {
				t.Errorf("%s: %d of 60000 distances lie outside their interval", c.name, bad)
			}
		}
	}
}

// TestBeardIntervalHoldsWhereItIsSteep looks where a beard's distance changes fastest: beside its line's sharp turn at the ear, where it once passed its interval, and over beards of every width and number of tufts, along their axes too.
func TestBeardIntervalHoldsWhereItIsSteep(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 8))
	check := func(name string, b *Beard, p Vec, r float64) {
		lo, hi := b.Interval(p, r)
		for range 32 {
			dir := unit(Vec{rnd.NormFloat64(), rnd.NormFloat64(), rnd.NormFloat64()})
			if d := b.Dist(add(p, mul(dir, r*math.Cbrt(rnd.Float64())))); d < lo || d > hi {
				t.Fatalf("%s: %v within %g of %v is outside %v to %v", name, d, r, p, lo, hi)
			}
		}
	}
	ear := Vec{-0.19215876500503556, -0.10440720198785067, 0.010971784495529893}
	for range 200 {
		check("ear", beardOn(t, Vec{0, -.25, .12}), ear, 5.604e-06)
	}
	head := Vec{.13, .175, .109}
	line := []Vec{{.12, -.04, 0}, {.1, -.07, .05}, {.05, -.08, .09}, {0, -.08, .1}, {-.05, -.08, .09}, {-.1, -.07, .05}, {-.12, -.04, 0}}
	for range 24 {
		thickness, fullness, tufts := .004*math.Pow(10, rnd.Float64()), 1+7*rnd.Float64(), 3+rnd.IntN(62)
		tip := Vec{.1*rnd.Float64() - .05, -.15 - .35*rnd.Float64(), .05 + .15*rnd.Float64()}
		b, err := NewBeard(egg(head), mul(head, -1), head, line, []Vec{tip}, thickness, fullness, tufts, rnd.IntN(9))
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := b.Bounds()
		for k := range 800 {
			p := add(b.locks[0].root, mul(b.locks[0].axis, b.locks[0].length*rnd.Float64()))
			for a := range 3 {
				if k%4 > 0 {
					p[a] = lo[a] + (hi[a]-lo[a])*(1.2*rnd.Float64()-.1)
				} else {
					p[a] += .001 * rnd.NormFloat64()
				}
			}
			check("beard", b, p, .04*max(math.Pow(rnd.Float64(), 3), 1e-4))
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

func TestFarSamplesDoNotReadTheSolid(t *testing.T) {
	r := Vec{.13, .175, .109}
	read := 0
	body := egg(r)
	s := func(p Vec) float64 {
		read++
		return body(p)
	}
	band, err := NewBand(egg(r), mul(r, -1), r, Vec{}, level, .04, .01, .003, nil)
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewPCG(4, 5))
	for name, l := range map[string]Layer{"band": band, "beard": beardOn(t, Vec{0, -.25, .12})} {
		part, over := l.Over(s), 0
		lo, hi := l.Bounds()
		for range 20000 {
			var p Vec
			for a := range 3 {
				p[a] = lo[a] + (hi[a]-lo[a])*(1.6*rnd.Float64()-.3)
			}
			d := l.Dist(p)
			// What wins against the part by more than it may blend over: a near surface beside it.
			lose := .05*rnd.Float64() - .02
			read = 0
			got := part.Under(p, lose)
			if d < lose && got != d || d >= lose && got < lose {
				t.Fatalf("%s: %v is %v from the part, but %v when only less than %v counts", name, p, d, got, lose)
			}
			if far := boxDist(p, lo, hi); far > max(lose, 0) && read > 0 {
				t.Fatalf("%s: a sample %v outside the part's box reads the solid %d times to lose to %v", name, far, read, lose)
			}
			if name == "band" && band.outline(p)-band.roll > lose {
				if over++; read > 0 {
					t.Fatalf("a sample %v beside the band reads the solid %d times to lose to %v", band.outline(p), read, lose)
				}
			}
		}
		if name == "band" && over < 2000 {
			t.Errorf("only %d samples lay beside the band", over)
		}
	}
}
