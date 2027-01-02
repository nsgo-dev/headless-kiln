package scenelook

import (
	"math"
	"testing"
)

// TestCrystalClearsToItsTip checks what makes a crystal: milky, pale and dull at its root, clear, deep in colour and bright at its tip, and chipped pale on its edges.
func TestCrystalClearsToItsTip(t *testing.T) {
	l := lookOf(Crystal)
	mean := func(along, curv float64) (c RGB, rough float64) {
		const n = 64
		for i := range n {
			for j := range n {
				in := Point{P: [3]float64{float64(i) / n * 0.4, 0.2, along + 0.1*float64(j)/n}, Side: [3]float64{0, 1, 0}, Open: 1, Along: along + 0.1*float64(j)/n, Low: -1, Curv: curv, Base: RGB{0.2, 0.1, 0.45}, Rough: 0.12, Texel: 1.0 / 512}
				s, _ := l.At(&in)
				for k := range c {
					c[k] += s.Color[k] / (n * n)
				}
				rough += s.Rough / (n * n)
			}
		}
		return c, rough
	}
	hue := func(c RGB) float64 { return c[2] / c[1] }
	root, dull := mean(0, 0)
	tip, clear := mean(0.9, 0)
	if root.luma() < 1.5*tip.luma() || hue(tip) < 1.3*hue(root) {
		t.Errorf("the root is %.3f and the tip %.3f, want the root paler and the tip deeper in hue", root, tip)
	}
	if dull < clear+0.06 || clear > 0.25 {
		t.Errorf("the root has roughness %.3f and the tip %.3f", dull, clear)
	}
	if edge, rough := mean(0.9, 1); edge.luma() < 1.1*tip.luma() || rough < clear {
		t.Errorf("an edge has brightness %.3f and roughness %.3f, the face beside it %.3f and %.3f: it is not chipped", edge.luma(), rough, tip.luma(), clear)
	}
}

// TestCrystalGlowsFromWithin checks that a crystal's own light gathers at its root and in its veils, and that a bright one is, over the whole, about what its material gives off.
func TestCrystalGlowsFromWithin(t *testing.T) {
	l := lookOf(Crystal)
	sum, root, tip, lo, hi := 0.0, 0.0, 0.0, math.Inf(1), 0.0
	const n = 96
	for i := range n {
		for j := range n {
			a := (float64(j) + 0.5) / n
			g := l.Glow(&Point{P: [3]float64{float64(i) / n * 0.4, 0.2, a}, Along: a, Base: RGB{0.2, 0.1, 0.45}, Texel: 1.0 / 512}, RGB{1, 0.5, 4})
			sum, lo, hi = sum+g/(n*n), min(lo, g), max(hi, g)
			if a < 0.2 {
				root += g / (n * n * 0.2)
			} else if a > 0.8 {
				tip += g / (n * n * 0.2)
			}
		}
	}
	if sum < 0.8 || sum > 2 {
		t.Errorf("the crystal gives off %.2f of its material's light", sum)
	}
	if root < 1.5*tip || hi < 3*lo {
		t.Errorf("the light is %.2f at the root, %.2f at the tip and %.2f to %.2f over all: it does not follow the inside", root, tip, lo, hi)
	}
	if Named("stone").Glows() || !Named(Crystal).Glows() {
		t.Error("the wrong surface lets its light through")
	}
}

// TestCrystalGlowKeepsItsHue checks that a crystal with light of its own colour in it is brighter than one without, yet of the same hue in a studio's light, turned nowhere but towards that of its light, in its brightest veils too, and still not the same at its root as at its tip.
func TestCrystalGlowKeepsItsHue(t *testing.T) {
	l := lookOf(Crystal)
	shown := func(c RGB) RGB {
		for k := range c {
			c[k] = min(1, c[k])
		}
		return c
	}
	// turn is how many degrees of hue lie between two colours.
	turn := func(c, d RGB) float64 {
		hue := func(c RGB) float64 {
			return math.Atan2(math.Sqrt(3)*(c[1]-c[2]), 2*c[0]-c[1]-c[2]) * 180 / math.Pi
		}
		return math.Abs(math.Remainder(hue(c)-hue(d), 360))
	}
	for name, base := range map[string]RGB{"blue": {0.028, 0.159, 0.686}, "sky": {0.078, 0.658, 1}, "violet": {0.205, 0.114, 0.434}, "green": {0.05, 0.6, 0.2}} {
		light := base.times(0.65)
		const n = 64
		var dark, lit, root, tip RGB
		worst := 0.0
		for i := range n {
			for j := range n {
				a := (float64(j) + 0.5) / n
				in := Point{P: [3]float64{float64(i) / n * 0.4, 0.2, a}, Side: [3]float64{0, 1, 0}, Open: 1, Along: a, Low: -1, Base: base, Rough: 0.12, Texel: 1.0 / 512}
				s, _ := l.At(&in)
				g := l.Glow(&in, light)
				c, d := s.Color.times(studioLight), RGB{}
				for k := range d {
					d[k] = c[k] + g*light[k]
				}
				c, d = shown(c), shown(d)
				worst = max(worst, (turn(c, d)+turn(d, base)-turn(c, base))/2)
				for k := range c {
					dark[k] += c[k] / (n * n)
					lit[k] += d[k] / (n * n)
					if a < 0.2 {
						root[k] += d[k] / (n * n * 0.2)
					} else if a > 0.8 {
						tip[k] += d[k] / (n * n * 0.2)
					}
				}
			}
		}
		if all := turn(lit, dark); all > 5 || worst > 3 {
			t.Errorf("the light turns %s by %.1f degrees over all, and by up to %.1f away from its own hue", name, all, worst)
		}
		if lit.luma() < 1.15*dark.luma() || root.luma() < 1.25*tip.luma() {
			t.Errorf("%s is %.3f bright with light and %.3f without, %.3f at the root and %.3f at the tip", name, lit.luma(), dark.luma(), root.luma(), tip.luma())
		}
	}
}

// TestCrystalCutsARoundBody checks that a round body shows flat faces: going about it, the normal stays where it is over most of a face and turns at its edges, while that of a body with faces of its own stays as the body has it.
func TestCrystalCutsARoundBody(t *testing.T) {
	l := lookOf(Crystal)
	r := l.Scale
	const n = 720
	flat := func(round bool) int {
		count := 0
		last := 0.0
		for i := range n {
			s, c := math.Sincos(2 * math.Pi * float64(i) / n)
			in := Point{P: [3]float64{r * c, r * s, 3.1 * r}, Side: [3]float64{c, s, 0}, Round: round, Open: 1, Along: 0.9, Low: -1, Base: RGB{0.2, 0.1, 0.45}, Rough: 0.12, Texel: 0.02 * r}
			_, g := l.At(&in)
			turn := math.Atan2(s-g[1], c-g[0])
			if d := math.Abs(math.Remainder(turn-last, 2*math.Pi)); i > 0 && d < math.Pi/n {
				count++
			}
			last = turn
		}
		return count
	}
	if cut, plain := flat(true), flat(false); cut < n*6/10 || plain > n/4 {
		t.Errorf("the normal stands still at %d of %d places about a round crystal and at %d about one with faces of its own", cut, n, plain)
	}
}
