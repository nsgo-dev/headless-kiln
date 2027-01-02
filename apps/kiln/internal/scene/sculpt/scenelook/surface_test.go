package scenelook

import (
	"math"
	"testing"
)

// sampleGrid evaluates look on an n x n patch of the plane facing +Z, or +Y when up, side texels of texel metres apart.
func sampleGrid(l *Look, n int, texel float64, up bool, each func(s Sample, slope [3]float64)) {
	base := RGB{0.25, 0.22, 0.18}
	for i := range n {
		for j := range n {
			in := Point{P: [3]float64{float64(i) * texel, 0.31, float64(j) * texel}, Up: 1, Open: 1, Side: [3]float64{0, 1, 0}, Along: 0.6, Low: -1, Base: base, Rough: l.Kind.Roughness, Metal: l.Kind.Metallic, Texel: texel}
			if !up {
				in.P, in.Side, in.Up = [3]float64{float64(i) * texel, float64(j) * texel, 0.31}, [3]float64{0, 0, 1}, 0
			}
			s, g := l.At(&in)
			each(s, g)
		}
	}
}

func lookOf(name string, coats ...Coat) *Look {
	k := Named(name)
	l := NewLook(k, 1, k.Vary, coats, 7)
	l.Fit(1, 0.4)
	return l
}

// TestSurfacesAgree checks that a surface's colour, roughness and relief come from one pattern: where stone, bark and scales lie deep, they are darker and rougher than where they stand proud.
func TestSurfacesAgree(t *testing.T) {
	for _, name := range []string{"cracked-stone", "bark", "scaly-hide", "hide", "horn"} {
		l := lookOf(name)
		l.Coats = nil
		var hs, cs, rs []float64
		sampleGrid(l, 256, 1.0/512, false, func(s Sample, _ [3]float64) {
			hs, cs, rs = append(hs, s.Height), append(cs, s.Color.luma()), append(rs, s.Rough)
		})
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, h := range hs {
			lo, hi = min(lo, h), max(hi, h)
		}
		var deepC, highC, deepR, highR, nd, nh float64
		for i, h := range hs {
			switch u := (h - lo) / (hi - lo); {
			case u < 0.3:
				deepC, deepR, nd = deepC+cs[i], deepR+rs[i], nd+1
			case u > 0.7:
				highC, highR, nh = highC+cs[i], highR+rs[i], nh+1
			}
		}
		// The rings of horn are shallow and close to its own tone.
		dark := 0.75
		if name == "horn" {
			dark = 0.95
		}
		if nd == 0 || nh == 0 || deepC/nd > dark*highC/nh || deepR/nd <= highR/nh {
			t.Errorf("%s: deep places have brightness %.3f and roughness %.3f, high ones %.3f and %.3f", name, deepC/nd, deepR/nd, highC/nh, highR/nh)
		}
	}
}

// TestSurfacesFadeWithTexels checks that a coarse map keeps a surface's brightness and holds no more noise from one texel to the next than a fine one: what its texels cannot draw fades out instead of flickering.
func TestSurfacesFadeWithTexels(t *testing.T) {
	for _, name := range Names() {
		l := lookOf(name)
		stats := func(texel float64) (mean, step float64) {
			n := int(1 / texel)
			prev, c := 0.0, 0
			sampleGrid(l, n, texel, false, func(s Sample, _ [3]float64) {
				y := s.Color.luma()
				mean += y
				if c%n > 0 {
					step += math.Abs(y - prev)
				}
				prev = y
				c++
			})
			return mean / float64(c), step / mean
		}
		fine, _ := stats(1.0 / 512)
		coarse, noise := stats(1.0 / 64)
		if math.Abs(coarse-fine) > 0.15*fine {
			t.Errorf("%s: mean brightness %.3f in fine texels, %.3f in coarse ones", name, fine, coarse)
		}
		if noise > 0.45 {
			t.Errorf("%s: neighbouring coarse texels differ by %.2f of their brightness", name, noise)
		}
	}
}

// TestPatternsKeepTheirMean checks that a surface with a fine pattern is as light and as shaded in a map whose texels hold half of the pattern, or none, as in one that holds all.
func TestPatternsKeepTheirMean(t *testing.T) {
	for _, c := range []struct {
		name string
		// half and none are texels, in the surface's scale, that hold half of its pattern and nothing of it.
		half, none, limit float64
	}{
		{"cloth", 0.377, 0.8, 0.01}, {"skin", 0.09, 0.2, 0.02}, {"horn", 0.377, 0.8, 0.02}, {"wood", 0.45, 1, 0.02}, {"leather", 0.264, 0.6, 0.02}, {"straw", 0.264, 1, 0.02}, {"wicker", 0.377, 0.8, 0.02},
	} {
		l := lookOf(c.name)
		// A square patch of 60 by 60 on each of two sides.
		means := func(texel float64) (light, shade float64) {
			const n = 300
			for i := range 2 * n * n {
				a, b := float64(i%n)*60*l.Scale/n, float64(i/n%n)*60*l.Scale/n
				in := Point{P: [3]float64{a, b, 0.31}, Side: [3]float64{0, 0, 1}, Open: 1, Along: 0.6, Low: -1, Base: RGB{0.25, 0.22, 0.18}, Rough: l.Kind.Roughness, Metal: l.Kind.Metallic, Texel: texel * l.Scale}
				if i >= n*n {
					in.P, in.Side = [3]float64{a, 0.31, b}, [3]float64{0, 1, 0}
				}
				s, _ := l.At(&in)
				light, shade = light+s.Color.luma()/(2*n*n), shade+s.Shade/(2*n*n)
			}
			return light, shade
		}
		light, shade := means(1e-6)
		for _, texel := range []float64{c.half, c.none} {
			if y, dark := means(texel); math.Abs(y/light-1) > c.limit || math.Abs(dark-shade) > c.limit {
				t.Errorf("%s in texels of %g: %.2f %% lighter than in the finest ones, and %.3f shaded instead of %.3f", c.name, texel, 100*(y/light-1), dark, shade)
			}
		}
	}
}

// TestSurfacesFinite evaluates every surface under every coat at places far away, on edges and in crevices, with odd normals and texels, and checks that nothing leaves its range.
func TestSurfacesFinite(t *testing.T) {
	var coats []Coat
	for _, c := range CoatNames() {
		coats = append(coats, Coat{Name: c, Amount: 0.7})
	}
	for _, m := range Masks {
		coats = append(coats, Coat{Color: RGB{0.5, 0.1, 0.1}, HasColor: true, On: m, Amount: 1})
	}
	finite := func(vs ...float64) bool {
		for _, v := range vs {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return false
			}
		}
		return true
	}
	for _, name := range Names() {
		l := lookOf(name, coats...)
		for _, p := range [][3]float64{{0, 0, 0}, {-1e6, 1e6, 3}, {1e-12, 0, -1e-12}, {0.1, 0.2, 0.3}} {
			for _, side := range [][3]float64{{0, 0, 1}, {0, 0, -1}, {1, 0, 0}, {0.6, -0.8, 0}, {math.Sqrt(1.0 / 3), math.Sqrt(1.0 / 3), -math.Sqrt(1.0 / 3)}} {
				for _, edge := range []float64{-1, 0, 1} {
					for _, texel := range []float64{0, 1e-6, 0.01, 10} {
						in := Point{P: p, Side: side, Up: side[1], Curv: edge, Open: 0.5 + 0.5*edge, Along: 0.5 * (1 + edge), Low: edge, Member: edge, Rough: 1, Metal: 1, Base: RGB{1, 1, 1}, Texel: texel}
						s, g := l.At(&in)
						if !finite(s.Color[0], s.Color[1], s.Color[2], s.Rough, s.Metal, s.Height, g[0], g[1], g[2]) || s.Rough < 0 || s.Rough > 1 || s.Metal < 0 || s.Metal > 1 || min(s.Color[0], s.Color[1], s.Color[2]) < 0 {
							t.Fatalf("%s at %v: %+v, slope %v", name, in, s, g)
						}
						if n := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2]); n > maxSlope*1.0001 {
							t.Fatalf("%s at %v: slope %v", name, in, n)
						}
					}
				}
			}
		}
	}
}

// TestCoatsSettle checks where coats lie: moss, snow and dust on top rather than on a side, further down for a larger amount and in hollows and joints before the open face, and a coat in the detail's low places there alone.
func TestCoatsSettle(t *testing.T) {
	// covered is how far the coat moves the mean colour towards its own on faces that face up by up.
	covered := func(name string, amount, up, open, joint float64) float64 {
		bare, worn := lookOf(Plain), lookOf(Plain, Coat{Name: name, Amount: amount, Color: RGB{0, 0, 1}, HasColor: true})
		n, g := 0.0, 0.0
		for i := range 64 {
			for j := range 64 {
				in := Point{P: [3]float64{float64(i) / 64, 0.31, float64(j) / 64}, Up: up, Open: open, Joint: joint, Side: [3]float64{0, 1, 0}, Low: -1, Base: RGB{1, 0, 0}, Rough: 0.9, Texel: 1.0 / 128}
				if joint > 0 {
					in.Own = &Frame{Axes: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
				}
				s, _ := worn.At(&in)
				b, _ := bare.At(&in)
				n++
				g += 1 - s.Color[0]/b.Color[0]
			}
		}
		return g / n
	}
	for _, name := range []string{"moss", "snow", "dust"} {
		top, slope, side := covered(name, 0.5, 1, 1, 0), covered(name, 0.5, 0.4, 1, 0), covered(name, 0.5, 0, 1, 0)
		if top < 0.55 || slope > 0.8*top || side > 0.4*slope {
			t.Errorf("half of %s covers %.2f of what is level, %.2f of a slope and %.2f of a wall", name, top, slope, side)
		}
		if little, all := covered(name, 0.15, 1, 1, 0), covered(name, 1, 0, 1, 0); little > 0.4 || all < 0.8 {
			t.Errorf("a little %s covers %.2f of what is level, and all of it %.2f of a wall", name, little, all)
		}
		if hollow, joint := covered(name, 0.5, 0.2, 0.5, 0), covered(name, 0.5, 0.2, 1, 0.9); hollow < 1.2*covered(name, 0.5, 0.2, 1, 0) || joint < 1.2*covered(name, 0.5, 0.2, 1, 0) {
			t.Errorf("%s covers %.2f of a steep face, %.2f of a hollow in it and %.2f of a joint", name, covered(name, 0.5, 0.2, 1, 0), hollow, joint)
		}
	}
	l := lookOf(Plain, Coat{Color: RGB{1, 0, 0}, HasColor: true, On: "low", Amount: 0.5})
	if !l.ReadsRelief() || lookOf("bark").ReadsRelief() {
		t.Error("only a coat in the relief reads it")
	}
	at := func(low float64) RGB {
		s, _ := l.At(&Point{Side: [3]float64{0, 1, 0}, Low: low, Base: RGB{0.2, 0.2, 0.2}, Open: 1, Texel: 0.001})
		return s.Color
	}
	if deep, high, none := at(1), at(0), at(-1); deep[1] > 0.02 || high != (RGB{0.2, 0.2, 0.2}) || none != high {
		t.Errorf("a coat in the low places colours the bottom %v, the top %v and a place without relief %v", deep, high, none)
	}
}

// TestPiecesStandApart checks that a piece of a cover is darker in the joint to the next one and paler on the shoulder of its rim than on its face, with a surface and without, and that a point of no piece is drawn as ever.
func TestPiecesStandApart(t *testing.T) {
	l := lookOf("stone")
	frame := &Frame{Axes: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
	mean := func(own *Frame, joint, lean float64) float64 {
		sum := 0.0
		for i := range 1024 {
			s, _ := l.At(&Point{P: [3]float64{float64(i%32) / 64, 0.31, float64(i/32) / 64}, Up: 1, Open: 1, Side: [3]float64{0, 1, 0}, Low: -1, Base: RGB{0.25, 0.22, 0.18}, Rough: 0.9, Texel: 1.0 / 256, Own: own, Joint: joint, Lean: lean})
			sum += s.Color.luma()
		}
		return sum / 1024
	}
	if face, joint, rim := mean(frame, 0, 0), mean(frame, 1, 0), mean(frame, 0, 0.35); joint > 0.5*face || rim < 1.15*face {
		t.Errorf("a stone has brightness %.3f on its face, %.3f in the joint and %.3f on its rim", face, joint, rim)
	}
	if mean(nil, 0, 0) != mean(nil, 1, 0.35) {
		t.Error("a joint shows on a point of no piece")
	}
	flat := RGB{0.2, 0.3, 0.1}
	if Part(flat, 0, 0) != flat || Part(flat, 1, 0).luma() > 0.5*flat.luma() || Part(flat, 0, 0.35).luma() < 1.1*flat.luma() {
		t.Error("a piece of one colour has no joints and rim")
	}
}

// TestCoatsKeepRelief checks that a coat reads the same surface where only the height is asked for, so its slope is that of its height: the shade of the surface's cracks and of the coats below it moves where moss grows.
func TestCoatsKeepRelief(t *testing.T) {
	for _, name := range Names() {
		l := lookOf(name, Coat{Name: "dirt", Amount: 0.6}, Coat{Name: "moss", Amount: 0.5}, Coat{Name: "rust", Amount: 0.6})
		for i := range 400 {
			in := Point{P: [3]float64{float64(i) * 0.0037, 0.3, float64(i) * 0.0011}, Up: 1, Open: 0.8, Side: [3]float64{0, 1, 0}, Along: 0.4, Low: -1, Base: RGB{0.25, 0.22, 0.18}, Texel: 0.002}
			if full, height := l.eval(&in, false).Height, l.eval(&in, true).Height; full != height {
				t.Fatalf("%s: the height is %v with the colours and %v alone", name, full, height)
			}
		}
	}
}

// TestKeptThingsLookClean checks that what people keep well reads as one clean material at the distance of a whole model, where a pixel covers a three-hundredth of it: no blots, cracks or streaks, even where a little dust lies. Weathered surfaces keep their contrast.
func TestKeptThingsLookClean(t *testing.T) {
	stray := func(l *Look, base RGB, rough float64) float64 {
		var ys []float64
		mean := 0.0
		for i := range 150 * 150 {
			in := Point{P: [3]float64{float64(i%150) / 300, 0.31, float64(i/150) / 300}, Up: 0.7, Open: 1, Side: [3]float64{0, 1, 0}, Along: 0.6, Low: -1, Base: base, Rough: rough, Metal: l.Kind.Metallic, Texel: 1.0 / 300}
			y := l.eval(&in, false).Color.luma()
			ys, mean = append(ys, y), mean+y/(150*150)
		}
		v := 0.0
		for _, y := range ys {
			v += (y - mean) * (y - mean) / float64(len(ys))
		}
		return math.Sqrt(v) / mean
	}
	dust := Coat{Name: "dust", Amount: 0.45}
	for _, c := range []struct {
		name   string
		coats  []Coat
		base   RGB
		rough  float64
		lo, hi float64
	}{
		{"leather", nil, RGB{0.19, 0.07, 0.02}, 0.5, 0.005, 0.08},
		{"leather", nil, RGB{0.87, 0.86, 0.81}, 0.5, 0, 0.03},
		{"leather", []Coat{dust}, RGB{0.87, 0.86, 0.81}, 0.5, 0, 0.12},
		{"velvet", nil, RGB{0.19, 0.01, 0.02}, 0.95, 0.01, 0.1},
		{"cloth", nil, RGB{0.19, 0.17, 0.13}, 0.9, 0, 0.1},
		{"wood", nil, RGB{0.32, 0.14, 0.05}, 0.3, 0.02, 0.17},
		{"bark", nil, RGB{0.15, 0.1, 0.06}, 0.9, 0.3, 1},
		{"stone", nil, RGB{0.25, 0.25, 0.22}, 0.9, 0.12, 1},
	} {
		if got := stray(lookOf(c.name, c.coats...), c.base, c.rough); got < c.lo || got > c.hi {
			t.Errorf("%s of %.2f and roughness %.2f with %d coats strays by %.3f of its brightness, want %.3f to %.3f", c.name, c.base, c.rough, len(c.coats), got, c.lo, c.hi)
		}
	}
}

// TestWearFollowsEdges checks what use leaves along an edge: a soft, even, slightly paler line on wood and leather that is handled, bare splinters once it is old, and chips on paint from the start.
func TestWearFollowsEdges(t *testing.T) {
	along := func(b Body, amount float64) (pale, stray float64) {
		w := NewWorn(b, amount, 0.004, false, 3)
		base := RGB{0.11, 0.022, 0.008}
		var ys []float64
		for i := range 600 {
			s, _ := w.At(&Point{P: [3]float64{0.1, 0.2, float64(i) * 0.0005}, Side: [3]float64{0, 1, 0}, Base: base, Rough: 0.3, Texel: 0.0005}, Use{Edge: 0.95})
			ys = append(ys, s.Color.luma()/base.luma())
			pale += ys[i] / 600
		}
		for _, y := range ys {
			stray += (y - pale) * (y - pale) / 600
		}
		return pale, math.Sqrt(stray)
	}
	for _, c := range []struct {
		body             Body
		amount           float64
		paleLo, paleHi   float64
		strayLo, strayHi float64
	}{
		{PolishedWood, 0.2, 1.02, 1.6, 0, 0.12},
		{PolishedWood, 0.4, 1.05, 1.7, 0, 0.12},
		{Leather, 0.2, 1.02, 1.6, 0, 0.12},
		{Velvet, 0.3, 1, 1.3, 0, 0.1},
		{Wood, 1, 1.5, 9, 0.3, 9},
		{PaintedWood, 0.5, 2, 99, 0.5, 99},
	} {
		if pale, stray := along(c.body, c.amount); pale < c.paleLo || pale > c.paleHi || stray < c.strayLo || stray > c.strayHi {
			t.Errorf("body %d worn by %.1f: the edge has %.2f times the brightness of the face and strays by %.2f, want %.2f to %.2f and %.2f to %.2f", c.body, c.amount, pale, stray, c.paleLo, c.paleHi, c.strayLo, c.strayHi)
		}
	}
}

// TestPaintChipsOnItsEdges checks that paint comes off where corners knock and hardly anywhere on a flat.
func TestPaintChipsOnItsEdges(t *testing.T) {
	l := NewLook(Named("painted-metal"), 1, 0, nil, 1)
	l.Fit(0.5, 0.26)
	bare := func(curv float64) float64 {
		n := 0
		for i := range 10000 {
			s, _ := l.At(&Point{P: [3]float64{float64(i%100) / 200, 0.31, float64(i/100) / 200}, Up: 1, Open: 1, Curv: curv, Side: [3]float64{0, 1, 0}, Along: -1, Low: -1, Base: RGB{0.06, 0.14, 0.11}, Rough: 0.5, Texel: 0.001})
			if s.Metal > 0.4 {
				n++
			}
		}
		return float64(n) / 10000
	}
	if flat, edge := bare(0), bare(0.35); flat > 0.005 || edge < 0.1 {
		t.Errorf("%.3f of a flat and %.3f of an edge is bare metal, want at most 0.005 and at least 0.1", flat, edge)
	}
}

// TestWetSkinIsSmooth checks that skin with a gloss has far less relief than dry skin, which its highlights would show as glints.
func TestWetSkinIsSmooth(t *testing.T) {
	steep := func(rough float64) float64 {
		l, sum := lookOf("skin"), 0.0
		for i := range 10000 {
			_, g := l.At(&Point{P: [3]float64{float64(i%100) / 500, 0.31, float64(i/100) / 500}, Up: 1, Open: 1, Side: [3]float64{0, 1, 0}, Along: -1, Low: -1, Base: RGB{0.5, 0.3, 0.2}, Rough: rough, Texel: 0.001})
			sum += math.Sqrt(g[0]*g[0]+g[1]*g[1]+g[2]*g[2]) / 10000
		}
		return sum
	}
	if dry, wet := steep(0.55), steep(0.25); wet > 0.4*dry {
		t.Errorf("wet skin slopes by %.3f and dry skin by %.3f, want less than two fifths", wet, dry)
	}
}

// TestALittleDirtIsThin checks that a modest amount of dirt, dust or grime tints what it lies on softly: nowhere does it blot the colour out, and nowhere has it an edge.
func TestALittleDirtIsThin(t *testing.T) {
	for _, base := range []RGB{{0.69, 0.46, 0.13}, {0.11, 0.21, 0.43}, {0.77, 0.72, 0.63}} {
		for _, name := range []string{"dirt", "dust", "grime"} {
			for _, on := range []string{"", "noise"} {
				l := lookOf(Plain, Coat{Name: name, On: on, Amount: 0.2})
				const n = 200
				var luma [n * n]float64
				least, steepest := 1.0, 0.0
				for i := range luma {
					// From open ground into a hollow.
					open := 1 - 0.7*float64(i%n)/n
					s, _ := l.At(&Point{P: [3]float64{float64(i%n) / n, 0.31, float64(i/n) / n}, Up: 1, Open: open, Side: [3]float64{0, 1, 0}, Along: -1, Low: -1, Base: base, Rough: 0.8, Texel: 1.0 / n})
					luma[i] = s.Color.luma() / base.luma()
					least = min(least, luma[i])
					if i%n > 0 {
						steepest = max(steepest, math.Abs(luma[i]-luma[i-1]))
					}
				}
				if least < 0.5 || steepest > 0.06 {
					t.Errorf("a little %s on %.2f, where %q: the darkest place has %.2f of the brightness, want 0.5 or more, and the sharpest step is %.3f, want 0.06 or less", name, base, on, least, steepest)
				}
			}
		}
	}
}

// around is a point at the angle a and the height z on an upright round wall of radius r.
func around(a, z, r, texel float64) Point {
	s, c := math.Sincos(a)
	return Point{P: [3]float64{r * c, r * s, z}, Side: [3]float64{c, s, 0}, Shape: Shape{Form: Turned, Half: [2]float64{r, r}}, Open: 1, Along: -1, Low: -1, Base: RGB{0.4, 0.25, 0.1}, Rough: 0.7, Texel: texel}
}

// TestWickerGoesOverAndUnder checks a basket's weave: along a rod it rises over every other stake, the rods above and below it over the stakes between, and the last stake of a ring meets the first.
func TestWickerGoesOverAndUnder(t *testing.T) {
	l := lookOf("wicker")
	const r = 0.2
	height := func(a, f float64) float64 {
		in := around(a, f*l.Scale, r, 1e-4)
		s, _ := l.At(&in)
		return s.Height / l.Scale
	}
	in := around(0, 0, r, 1e-4)
	n := int(l.laid(&in, scaled(in.P, 1/l.Scale), 1.9).n)
	if n < 8 || n%2 != 0 {
		t.Fatalf("%d stakes round the basket, want an even number", n)
	}
	for row := range 4 {
		for i := range n {
			a := 2*math.Pi*float64(i)/float64(n) - math.Pi
			over := (i+row)%2 == 0
			if h := height(a, float64(row)+0.5); over != (h > 0.35) {
				t.Errorf("row %d at stake %d is %.2f high, over it is %v", row, i, h, over)
			}
		}
	}
	for f := 0.0; f < 4; f += 0.1 {
		if a, b := height(math.Pi-1e-6, f), height(-math.Pi+1e-6, f); math.Abs(a-b) > 1e-3 {
			t.Errorf("row %.1f closes with a step from %.3f to %.3f", f, a, b)
		}
	}
}

// TestStrawLiesInRows checks that the seams of plaited straw run level round a wall and in rings on a brim, one unit of the scale apart.
func TestStrawLiesInRows(t *testing.T) {
	l := lookOf("straw")
	const r = 0.2
	ring := func(at func(a float64) Point) float64 {
		sum := 0.0
		for i := range 400 {
			in := at(2 * math.Pi * float64(i) / 400)
			s, _ := l.At(&in)
			sum += s.Height / l.Scale / 400
		}
		return sum
	}
	wall := func(f float64) float64 {
		return ring(func(a float64) Point { return around(a, f*l.Scale, r, 1e-4) })
	}
	brim := func(f float64) float64 {
		return ring(func(a float64) Point {
			in := around(a, 0, f*l.Scale, 1e-4)
			in.Side, in.Shape = [3]float64{0, 0, 1}, Shape{Form: Domed, Half: [2]float64{r, r}}
			return in
		})
	}
	for name, height := range map[string]func(float64) float64{"wall": wall, "brim": brim} {
		for f := 4.0; f < 7; f++ {
			if seam, middle := height(f), height(f+0.3); seam > 0.7*middle {
				t.Errorf("%s: seam %.0f is %.3f high, the row beside it %.3f", name, f, seam, middle)
			}
		}
	}
}

// TestALooseStrawIsOneStalk checks that a part thinner than a row of a plait or a weave is drawn as the one straw or rod it is, without dark seams that would read as burns.
func TestALooseStrawIsOneStalk(t *testing.T) {
	for _, name := range []string{"straw", "wicker"} {
		l := lookOf(name)
		lo, hi := math.Inf(1), 0.0
		for i := range 400 {
			in := around(float64(i), 0.05*float64(i)*l.Scale, 0.3*l.Scale, 1e-4)
			s, _ := l.At(&in)
			lo, hi = min(lo, s.Color.luma()), max(hi, s.Color.luma())
		}
		if hi > 1.4*lo {
			t.Errorf("a loose end of %s runs from %.3f to %.3f", name, lo, hi)
		}
	}
}
