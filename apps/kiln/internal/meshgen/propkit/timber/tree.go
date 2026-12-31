package timber

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// DressTree gives a textured tree of kiln gen mesh tree, whose first part is its bark and whose second its leaf cards, the bark of its species and a twig of its leaves with holes between them. bark and leaf are the colours asked for, empty for the species' own.
func DressTree(b *scenemodel.Built, species, bark, leaf string, seed int64) error {
	own := map[string]struct{ bark, leaf string }{
		"oak": {"oak", "#4c7a2c"}, "pine": {"pine", "#2f5a30"}, "birch": {"birch", "#74a53e"}, "dead": {"oak", "#6f6248"}, "bush": {"oak", "#3f7d2e"},
	}[species]
	c := Bark(own.bark, 512, uint64(seed))
	if species == "dead" && bark == "" {
		bark = "#7d766c"
	}
	if bark != "" {
		recolour(c, RGB(bark))
	}
	m := &Model{}
	parts := b.Drawables[0].Parts
	dress := func(i int, mat *Mat) {
		// A leaf card brings its own back.
		mat.DoubleSided = i == 0 && parts[i].Material.DoubleSided
		parts[i].Material = mat.Material
	}
	dress(0, m.Mat("bark", "#ffffff", 0.95, 0).Paint(c.Base(), c.Normal(0.5), c.ORM(0), true))
	if len(parts) < 2 {
		return nil
	}
	if leaf == "" {
		leaf = own.leaf
	}
	twig := Twig(species, 512, RGB(leaf), uint64(seed))
	mat := m.Mat("foliage", "#ffffff", 0.95, 0).Paint(twig.Base(), nil, nil, false)
	mat.Roughness = 0.95
	mat.AlphaMode, mat.AlphaCutoff = render3d.AlphaMask, 0.4
	mat.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	dress(1, mat)
	return nil
}

// recolour scales a canvas so that its mean colour is to.
func recolour(c *Canvas, to Vec) {
	var mean Vec
	for _, p := range c.Color {
		mean = Add(mean, p)
	}
	for i, p := range c.Color {
		for k := range 3 {
			p[k] = Clamp(p[k]*to[k]*float64(len(c.Color))/math.Max(mean[k], 1e-6), 0, 1)
		}
		c.Color[i] = p
	}
}

// leafForm is the shape of a species' leaf: its half width along its length, as a share of its widest, and how it is drawn.
type leafForm struct {
	half        func(t float64) float64
	long, broad float64 // in shares of the card
	veins       float64
	gloss       float64
}

var leafForms = map[string]leafForm{
	// Rounded lobes, broadest past the middle.
	"oak": {func(t float64) float64 {
		return math.Pow(math.Sin(math.Pi*math.Pow(t, 1.25)), 0.6) * (0.78 + 0.22*math.Cos(2*math.Pi*(t*4.2+0.1)))
	}, 0.19, 0.115, 5, 0.2},
	// A triangle with a drawn-out tip and teeth.
	"birch": {func(t float64) float64 {
		return math.Pow(math.Sin(math.Pi*math.Pow(t, 0.6)), 1.1) * (0.95 + 0.05*math.Cos(2*math.Pi*t*11))
	}, 0.12, 0.095, 6, 0.25},
	"bush": {func(t float64) float64 { return math.Pow(math.Sin(math.Pi*math.Pow(t, 0.9)), 0.75) }, 0.14, 0.075, 5, 0.35},
}

// Twig paints a twig with its leaves that grows up from the middle of the lower edge of a square image, transparent between the leaves. Transparent texels keep the leaves' colour so that no dark rim shows from afar.
func Twig(species string, size int, green Vec, seed uint64) *Canvas {
	n := float64(size)
	c := NewCanvas(size, size, Scale(green, 0.8), 0.75)
	for i := range c.Alpha {
		c.Alpha[i] = 0
	}
	r := NewRand(int64(seed) + 77)
	// lay covers a texel, and its hole with it.
	lay := func(i int, col Vec, a float64) {
		if a <= 0 {
			return
		}
		if c.Alpha[i] == 0 {
			c.Color[i] = col
		}
		c.Over(i, col, a)
		c.Alpha[i] = 1 - (1-c.Alpha[i])*(1-min(a, 1))
	}
	stroke := func(x0, y0, x1, y1, r0, r1 float64, col0, col1 Vec) {
		dx, dy := x1-x0, y1-y0
		l := math.Max(dx*dx+dy*dy, 1e-9)
		m := math.Max(r0, r1) + 1
		c.Within(math.Max(0, min(x0, x1)-m), min(y0, y1)-m, math.Min(n-1, max(x0, x1)+m), max(y0, y1)+m, func(i int, x, y float64) {
			t := Clamp(((x-x0)*dx+(y-y0)*dy)/l, 0, 1)
			lay(i, Lerp(col0, col1, t), Clamp(Mix(r0, r1, t)-math.Hypot(x-x0-dx*t, y-y0-dy*t)+0.5, 0, 1))
		})
	}
	wood := RGB("#5a4630")
	if species == "birch" {
		wood = RGB("#4a342a")
	}

	// The twig and its side twigs, each a bent line of points.
	type line struct{ x, y, a []float64 }
	grow := func(x, y, a, length, bend float64) line {
		var l line
		const steps = 14
		for range steps + 1 {
			l.x, l.y, l.a = append(l.x, x), append(l.y, y), append(l.a, a)
			a += bend / steps
			x, y = x+math.Cos(a)*length/steps, y+math.Sin(a)*length/steps
		}
		return l
	}
	at := func(l line, t float64) (x, y, a float64) {
		f := Clamp(t, 0, 1) * float64(len(l.x)-1)
		k := min(int(f), len(l.x)-2)
		f -= float64(k)
		return Mix(l.x[k], l.x[k+1], f), Mix(l.y[k], l.y[k+1], f), Mix(l.a[k], l.a[k+1], f)
	}
	stem := grow(n*0.5, n-1, -math.Pi/2+r.Off(0.12), n*0.85, r.Off(0.35))
	twigs := []line{stem}
	thick := []float64{n * 0.0085}
	sides := 6
	if species == "pine" {
		sides = 8
	}
	for k := range sides {
		t := Mix(0.2, 0.82, (float64(k)+r.Off(0.25)+0.5)/float64(sides))
		x, y, a := at(stem, t)
		dir := float64(1 - 2*(k%2))
		open := r.In(0.65, 0.95)
		twigs = append(twigs, grow(x, y, a+dir*open, n*Mix(0.46, 0.24, t)*r.In(0.8, 1.15), -dir*r.In(0.15, 0.5)))
		thick = append(thick, n*0.0045)
	}
	draw := func(k int) {
		l := twigs[k]
		for i := range len(l.x) - 1 {
			t := float64(i) / float64(len(l.x)-1)
			stroke(l.x[i], l.y[i], l.x[i+1], l.y[i+1], thick[k]*(1.05-0.7*t), thick[k]*(1-0.7*t), wood, wood)
		}
	}

	if species == "pine" {
		for k := range twigs {
			draw(k)
			// Needles stand forward all round the twig; the shaded ones behind come first.
			for pass := range 3 {
				count := 95
				if k == 0 {
					count = 190
				}
				for j := range count {
					t := (float64(j) + r.F()) / float64(count)
					if k == 0 && t < 0.12 {
						continue
					}
					x, y, a := at(twigs[k], t)
					dir := float64(1 - 2*(j%2))
					ang := a + dir*r.In(0.35, 1.0)*(1.1-0.5*t)
					l := n * r.In(0.05, 0.085)
					tone := Scale(green, []float64{0.5, 0.9, 1.35}[pass]*r.In(0.8, 1.2))
					stroke(x, y, x+math.Cos(ang)*l, y+math.Sin(ang)*l, n*0.0042, n*0.0016, Scale(tone, 0.7), Lerp(tone, RGB("#a9b77a"), 0.15))
				}
			}
		}
		return c
	}

	form := leafForms[species]
	if form.half == nil {
		form = leafForms["oak"]
	}
	leaf := func(x, y, a, scale, light float64) {
		long, broad := form.long*n*scale, form.broad*n*scale*r.In(0.8, 1.1)
		// A leaf seen at a slant is narrower on one side of its midrib.
		slant := [2]float64{r.In(0.72, 1), r.In(0.72, 1)}
		curve := r.Off(0.25)
		hue := Vec{r.In(0.85, 1.2), r.In(0.94, 1.07), r.In(0.8, 1.1)}
		base := Scale(green, light)
		for k := range 3 {
			base[k] *= hue[k]
		}
		sin, cos := math.Sincos(a)
		stalk := long * 0.16
		stroke(x, y, x+cos*stalk, y+sin*stalk, n*0.0026, n*0.002, Scale(wood, 1.3), base)
		x, y = x+cos*stalk, y+sin*stalk
		side := float64(1 - 2*r.N(2))
		m := long + 2
		c.Within(math.Max(0, x-m), y-m, math.Min(n-1, x+m), y+m, func(i int, px, py float64) {
			u, v := (px-x)*cos+(py-y)*sin, -(px-x)*sin+(py-y)*cos
			t := u / long
			if t <= 0 || t >= 1 {
				return
			}
			v -= curve * long * t * (1 - t)
			half := form.half(t) * broad / 2
			if v < 0 {
				half *= slant[0]
			} else {
				half *= slant[1]
			}
			cover := Clamp(half-math.Abs(v)+0.5, 0, 1)
			if cover == 0 {
				return
			}
			// One half of the blade faces the light, the veins run forward from the midrib and the rim turns down.
			s := 1 + 0.13*side*Clamp(v/(broad*0.1), -1, 1)
			rib := math.Exp(-math.Pow(v/(n*0.0022*(1.1-t*0.7)), 2))
			vein := math.Pow(0.5+0.5*math.Cos(2*math.Pi*(form.veins*t-0.9*form.veins*math.Abs(v)/long)), 14) * (1 - 0.6*t)
			s *= 1 - 0.18*Smooth(0.55, 1, math.Abs(v)/math.Max(half, 1))
			s *= 0.93 + 0.14*Noise(u/9, v/9, 0, 0, seed+5)
			col := Lerp(Scale(base, s), Lerp(base, RGB("#d6dc9a"), 0.55), 0.6*rib+0.28*vein)
			lay(i, col, cover)
		})
	}
	// Three layers: the ones behind lie in the shade of those in front.
	for pass := range 3 {
		light := []float64{0.5, 0.85, 1.22}[pass]
		// Bare stretches of twig between the leaves let the light through.
		bare := []float64{0.6, 0.45, 0.35}[pass]
		for k := range twigs {
			if pass == 1 {
				draw(k)
			}
			count := 7
			if k == 0 {
				count = 12
			}
			for j := range count {
				t := (float64(j) + 0.5 + r.Off(0.35)) / float64(count)
				if k == 0 {
					t = Mix(0.22, 1, t)
				}
				if j < count-1 && r.F() < bare {
					continue
				}
				x, y, a := at(twigs[k], t)
				dir := float64(1 - 2*((j+pass)%2))
				if j == count-1 {
					dir *= 0.15
				}
				leaf(x, y, a+dir*r.In(0.45, 1.25), r.In(0.7, 1.08)*(1.08-0.22*t), light*r.In(0.86, 1.14))
			}
		}
	}
	return c
}
