// Package greenery makes potted house plants: leaves bent from their own weight and painted with their veins, on stems that stand in a pot of soil.
package greenery

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Styles are the plants of Plant.
var Styles = []string{"monstera", "rubber", "snake", "spider"}

// leaf is one blade: it leaves base towards a compass angle at an elevation and bends down by droop on its way.
type leaf struct {
	base                  Vec
	angle, rise, droop    float64
	long, half, fold, lag float64
	twist                 float64
	// shape is the half width from 0 to 1 at t from stalk to tip.
	shape func(t float64) float64
	// split cuts the blade in from its edges between the veins.
	split        float64
	along, broad int
	seed         uint64
}

// shell builds the blade as an open sheet, its image's U across it and V from the tip down to the stalk.
func (l leaf) shell() *Shell {
	s := Grid(l.broad, l.along, func(u, v float64) Vec { return Vec{u, v, 0} })
	sin, cos := math.Sincos(l.angle)
	out, side := Vec{sin, 0, cos}, Vec{cos, 0, -sin}
	const steps = 48
	path, up := make([]Vec, steps+1), make([]Vec, steps+1)
	at := l.base
	for i := range steps + 1 {
		t := float64(i) / steps
		es, ec := math.Sincos(l.rise - l.droop*math.Pow(t, 1.3))
		path[i], up[i] = at, Add(Scale(out, -es), Vec{0, ec, 0})
		at = Add(at, Scale(Add(Scale(out, ec), Vec{0, es, 0}), l.long/steps))
	}
	sample := func(a []Vec, t float64) Vec {
		f := Clamp(t, 0, 1) * steps
		i := min(int(f), steps-1)
		return Lerp(a[i], a[i+1], f-float64(i))
	}
	for i, p := range s.P {
		x, t := 1-p[0]*2, 1-p[1]
		w := l.half * l.shape(t)
		if l.split > 0 {
			// A cut runs in from the edge between two veins, deeper towards the middle of the blade.
			cut := math.Abs(math.Sin(math.Pi * (t*5.5 + 0.2)))
			w *= 1 - l.split*math.Pow(1-cut, 3)*Smooth(0.12, 0.3, t)*(1-Smooth(0.8, 0.95, t))
		}
		// The veins and what grows along them reach forward from the midrib.
		f := t + l.lag*math.Abs(x)*(1-t)*t*2
		mid, n := sample(path, f), sample(up, f)
		turn := l.twist * t
		ts, tc := math.Sincos(turn)
		across, normal := Add(Scale(side, tc), Scale(n, ts)), Add(Scale(n, tc), Scale(side, -ts))
		lift := l.fold*math.Abs(x)*w + 0.05*w*math.Sin(t*17+float64(l.seed%7))*x*x*(0.5+Noise(t*4, x+3, 0, 0, l.seed))
		s.P[i] = Add(mid, Add(Scale(across, x*w), Scale(normal, lift)))
	}
	return s
}

// blade paints a leaf of a style, its tip at the top of the image.
func blade(style string, green Vec, seed int64) *Canvas {
	c := NewCanvas(128, 512, green, 0.42)
	s := uint64(seed)
	pale, dark := Lerp(green, RGB("#d9dd9a"), 0.55), Scale(green, 0.55)
	c.Each(func(i int, x, y float64) {
		u, t := x/64-1, 1-y/512
		mid := math.Abs(u)
		own := Fractal(x/30, y/50, 0, 0, 3, s)
		col := Scale(green, 0.75+0.5*own)
		switch style {
		case "snake":
			// Bands of grey green cross the blade and a yellow line runs along its edges.
			wave := Noise(t*26+0.8*math.Sin(u*4), u*1.5+9, 0, 0, s+1)
			col = Lerp(col, Lerp(dark, RGB("#93a58c"), Smooth(0.35, 0.6, wave)), 0.75)
			col = Lerp(col, RGB("#c9bd62"), Smooth(0.76, 0.84, mid))
		case "spider":
			col = Lerp(col, RGB("#dfe3bd"), 1-Smooth(0.22, 0.34, mid))
		default:
			veins := 11.0
			if style == "monstera" {
				veins = 5.5
			}
			at := (t-0.16*mid)*veins + 0.5
			d := math.Abs(at-math.Round(at)) / veins * 8
			line := 1 - Smooth(0.03, 0.1, d)
			col = Lerp(col, pale, 0.5*line*(1-0.6*mid))
			col = Lerp(col, pale, 0.85*(1-Smooth(0.02, 0.05, mid)))
			c.Height[i] = -2*line - 3*(1-Smooth(0.02, 0.07, mid))
		}
		// The edge is a little lighter, where the light shines through.
		c.Color[i] = Lerp(col, pale, 0.2*Smooth(0.86, 1, mid))
		c.Rough[i] = 0.38 + 0.2*own
	})
	return c
}

// grounded keeps what a smoothed profile dips below the ground on it.
func grounded(p Vec) Vec { return Vec{p[0], max(0, p[1]), p[2]} }

// Pot builds a pot of radius r and height h with a rim, hollow down to its soil, and the soil. It stands on y = 0.
func Pot(r, h float64) (pot, soil *Shell) {
	w := r * 0.09
	pot = Lathe(Profile([][2]float64{
		{0, 0}, {r * 0.66, 0}, {r * 0.66, 0}, {r * 0.7, h * 0.03}, {r * 0.86, h * 0.5}, {r * 0.95, h * 0.84}, {r * 0.95, h * 0.84},
		{r, h * 0.85}, {r, h * 0.85}, {r, h * 0.985}, {r - w*0.4, h}, {r - w, h * 0.985}, {r - w, h * 0.985}, {r*0.95 - w, h * 0.7}, {r*0.95 - w, h * 0.7}, {0, h * 0.7},
	}, 4), 40)
	pot.Map(grounded)
	top := h * 0.9
	s := uint64(h * 1e5)
	soil = Lathe([][2]float64{{0, h * 0.75}, {r - w*1.5, h * 0.75}, {r - w*1.02, top - 0.004}, {r * 0.7, top}, {r * 0.4, top + 0.003}, {r * 0.15, top + 0.005}, {0, top + 0.005}}, 24)
	soil.Map(func(p Vec) Vec {
		if p[1] > h*0.8 && math.Hypot(p[0], p[2]) < r*0.8 {
			p[1] += 0.006 * Noise(p[0]*90+50, p[2]*90+50, 0, 0, s)
		}
		return p
	})
	return pot, soil
}

// Grow returns the leaves and the stalks of a plant of height h that stands on the soil at y.
func Grow(style string, y, h float64, r *Rand) (leaves, stalks []*Shell) {
	stalk := func(from, to Vec, bow, r0, r1 float64) Vec {
		mid := Lerp(from, to, 0.5)
		out := Vec{to[0] - from[0], 0, to[2] - from[2]}
		mid = Add(mid, Add(Scale(out, -bow), Vec{0, bow * Len(out), 0}))
		stalks = append(stalks, Tube(Spline([]Vec{from, mid, to}, 8), Vec{1, 0, 0}, 6, func(t float64) (float64, float64) { k := Mix(r0, r1, t); return k, k }))
		return to
	}
	turn := r.In(0, 2*math.Pi)
	const golden = 2.39996
	switch style {
	case "snake":
		n := 9 + r.N(4)
		for i := range n {
			a := turn + float64(i)*golden
			d := h * 0.1 * math.Sqrt(float64(i)/float64(n))
			sin, cos := math.Sincos(a)
			l := h * (1 - 0.5*float64(i)/float64(n)) * r.In(0.88, 1)
			leaves = append(leaves, leaf{base: Vec{d * sin, y - 0.01, d * cos}, angle: a, rise: math.Pi/2 - 0.1 - 0.16*float64(i)/float64(n), droop: r.Off(0.1), long: l, half: h * 0.05, fold: 0.35, twist: r.Off(0.9),
				shape: func(t float64) float64 {
					return (0.55 + 0.45*Smooth(0, 0.45, t)) * math.Pow(max(0, 1-math.Pow(t, 4)), 0.7)
				}, along: 14, broad: 4, seed: uint64(i)}.shell())
		}
	case "spider":
		n := 30
		for i := range n {
			a := turn + float64(i)*golden
			f := float64(i) / float64(n)
			sin, cos := math.Sincos(a)
			leaves = append(leaves, leaf{base: Vec{0.01 * sin, y - 0.004, 0.01 * cos}, angle: a, rise: Mix(1.45, 0.7, f) + r.Off(0.1), droop: r.In(1.5, 2.2), long: h * r.In(1.1, 1.5), half: h * 0.034, fold: 0.5, twist: r.Off(0.3),
				shape: func(t float64) float64 {
					return (0.6 + 0.4*Smooth(0, 0.3, t)) * math.Pow(max(0, 1-t), 0.55)
				}, along: 12, broad: 2, seed: uint64(i)}.shell())
		}
	case "rubber":
		// A few upright stems with a leaf at every turn.
		for k := range 3 {
			a := turn + float64(k)*2.1
			sin, cos := math.Sincos(a)
			top := h * []float64{0.9, 0.74, 0.58}[k]
			foot, head := Vec{0.03 * sin, y - 0.02, 0.03 * cos}, Vec{h * 0.1 * sin, y + top, h * 0.1 * cos}
			stalk(foot, head, 0.15, h*0.011, h*0.005)
			n := int(5 + top/h*9)
			for i := range n {
				t := Mix(0.22, 1, (float64(i)+0.5)/float64(n))
				b := a + float64(i)*golden
				at := Lerp(foot, head, t)
				l := h * 0.235 * (1 - 0.35*t*t) * r.In(0.85, 1.1)
				ls, lc := math.Sincos(b)
				rise := Mix(0.35, 1.15, t*t) + r.Off(0.1)
				es, ec := math.Sincos(rise)
				tip := stalk(at, Add(at, Vec{h * 0.035 * ls * ec, h * 0.035 * es, h * 0.035 * lc * ec}), 0, h*0.0035, h*0.003)
				leaves = append(leaves, leaf{base: tip, angle: b, rise: rise, droop: r.In(0.5, 1.1), long: l, half: l * 0.27, fold: 0.16, lag: 0.05,
					shape: func(t float64) float64 { return math.Pow(math.Sin(math.Pi*math.Pow(t, 0.85)), 0.72) }, along: 12, broad: 6, seed: uint64(i)}.shell())
			}
		}
	default:
		// Each leaf of a monstera stands on a long stalk of its own from the crown.
		n := 16
		for i := range n {
			f := float64(i) / float64(n-1)
			a := turn + float64(i)*golden
			sin, cos := math.Sincos(a)
			reach, high := h*Mix(0.1, 0.42, f)*r.In(0.9, 1.1), h*Mix(0.86, 0.34, f)*r.In(0.92, 1.06)
			l := h * Mix(0.36, 0.28, f) * r.In(0.88, 1.08)
			at := stalk(Vec{0.02 * sin, y - 0.02, 0.02 * cos}, Vec{reach * sin, y + high, reach * cos}, 0.22, h*0.0085, h*0.0048)
			leaves = append(leaves, leaf{base: at, angle: a, rise: 0.25 + r.Off(0.2), droop: r.In(1, 1.5), long: l, half: l * 0.44, fold: 0.1, lag: 0.3, split: 0.62,
				shape: func(t float64) float64 {
					return math.Pow(math.Sin(math.Pi*Clamp(math.Pow(0.045+0.955*t, 0.62), 0, 1)), 0.62)
				}, along: 40, broad: 8, seed: uint64(i)}.shell())
		}
	}
	return leaves, stalks
}

// Leaves adds the material of a plant's blades to m.
func Leaves(m *Model, style, color string, seed int64) *Mat {
	c := blade(style, RGB(color), seed)
	b := m.Mat("plant_leaf", "#ffffff", 0.45, 0).Paint(c.Base(), c.Normal(0.35), c.ORM(0), false)
	b.DoubleSided, b.Crease = true, 75
	return b
}

// Green is the colour of a style's leaves.
func Green(style string) string {
	switch style {
	case "rubber":
		return "#2c5230"
	case "snake":
		return "#47693f"
	case "spider":
		return "#578043"
	}
	return "#33682f"
}

// Plant builds a house plant in its pot, standing on y = 0.
func Plant(o *Options) (*Model, error) {
	m := &Model{}
	h := o.Or("height", map[string]float64{"monstera": 1.1, "rubber": 1.3, "snake": 0.75, "spider": 0.4}[o.Style])
	pr := map[string]float64{"monstera": 0.155, "rubber": 0.13, "snake": 0.17, "spider": 0.24}[o.Style] * h
	if v := o.Num("pot-width"); v > 0 {
		pr = v / 2
	}
	ph := min(pr*1.75, h*0.45)
	pot, soil := Pot(pr, ph)
	m.Mat("pot_ceramic", o.Color("pot-color", "#d8cfc0"), 0.55, 0).Add(pot)
	m.Mat("pot_soil", "#2b2019", 0.95, 0).Add(soil)
	leaves, stalks := Grow(o.Style, ph*0.9, h-ph*0.9, o.Rand)
	if len(stalks) > 0 {
		m.Mat("plant_stem", map[string]string{"rubber": "#6a5136", "monstera": "#4d7038"}[o.Style], 0.6, 0).Add(stalks...)
	}
	Leaves(m, o.Style, o.Color("leaf-color", Green(o.Style)), o.Seed).Add(leaves...)
	return m, nil
}
