package timber

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// FloorStyles are the woods of Floor.
var FloorStyles = []string{"oak", "walnut", "pine", "ash"}

// wood is what tells one floor's boards from another's: colour, how dark the late wood is, metres between rings, pores and knots on each board of the image.
type wood struct {
	color              string
	late, ring, pores  float64
	knots, sheen, tone float64
}

var floorWoods = map[string]wood{
	"oak":    {"#a9794b", 0.38, 0.0052, 0.5, 0.4, 0.5, 0.24},
	"walnut": {"#6b4630", 0.42, 0.006, 0.35, 0.25, 0.46, 0.26},
	"pine":   {"#c79a63", 0.38, 0.0068, 0, 1.6, 0.52, 0.15},
	"ash":    {"#bfa684", 0.3, 0.0056, 0.45, 0.2, 0.5, 0.18},
}

// The board image holds floorCuts boards one above the other, each floorLong metres of a different part of the tree.
const (
	floorCuts = 6
	floorLong = 2.0
)

// boardSheet paints the boards, their grain along U. Each is cut flat through a trunk at its own distance from the pith, so that its rings run as lines or meet in arches.
func boardSheet(w wood, tint Vec, wide float64, seed int64) *Canvas {
	c := NewCanvas(1536, 1024, tint, w.sheen)
	r := NewRand(seed + 3)
	type knot struct{ x, y, r float64 }
	type cut struct {
		pith, side, slope, shade float64
		knots                    []knot
	}
	cuts := make([]cut, floorCuts)
	for k := range cuts {
		cuts[k] = cut{pith: r.In(0.012, 0.085), side: r.Off(wide * 0.45), slope: r.Off(0.045), shade: r.Off(0.07)}
		for range int(w.knots + r.F()) {
			cuts[k].knots = append(cuts[k].knots, knot{r.In(0.1, floorLong-0.1), r.Off(wide * 0.36), r.In(0.004, 0.011)})
		}
	}
	px := float64(c.W) / floorLong
	c.Each(func(i int, x, y float64) {
		k := min(int(y/float64(c.H)*floorCuts), floorCuts-1)
		b := &cuts[k]
		u, v := x/px, (y/float64(c.H)*floorCuts-float64(k)-0.5)*wide
		s := uint64(seed)*31 + uint64(k)*101
		// The grain flows round a knot.
		bend, dark := 0.0, 0.0
		for _, q := range b.knots {
			dx, dy := (u-q.x)/2.4, v-q.y
			d := math.Hypot(dx, dy)
			bend += q.r * 1.3 * math.Exp(-math.Pow(d/(q.r*2.2), 2)) * math.Copysign(1, dy)
			dark = max(dark, 1-Smooth(q.r*0.45, q.r*1.05, math.Hypot(u-q.x, dy)))
		}
		across := v + bend - b.side + 0.012*(Noise(u*1.6, v*9, 0, 0, s)-0.5)
		deep := b.pith + b.slope*(u-floorLong/2) + 0.02*(Noise(u*1.1+5, 0, 0, 0, s+1)-0.5)
		t := math.Hypot(across, deep)/w.ring + 0.5*Noise(u*3, v*40, 0, 0, s+2)
		year := math.Floor(t)
		t -= year
		// Late wood darkens slowly towards the end of a year and stops at once.
		late := math.Pow(t, 2.2) * (1 - Smooth(0.9, 1, t)) * (0.55 + 0.6*hash1(year, s))
		fibre := Fractal(u*9, v*560, 0, 0, 2, s+3)
		broad := Fractal(u*1.3, v*14, 0, 0, 2, s+4) - 0.5
		pore := 0.0
		if w.pores > 0 {
			pore = w.pores * Smooth(0.72, 0.86, Noise(u*34, v*900, 0, 0, s+5)) * (1.25 - t)
		}
		c.Color[i] = Scale(tint, (1.12+b.shade)*(1-w.late*late)*(0.9+0.2*fibre)*(1+0.22*broad)*(1-0.35*pore))
		// The dark of the grain is redder than the light.
		c.Color[i][2] *= 1 - 0.1*late
		if dark > 0 {
			c.Over(i, Scale(tint, 0.2), dark*0.85)
		}
		c.Height[i] = 0.5*fibre - 0.5*late - 1.2*pore
		c.Rough[i] = w.sheen + 0.1*fibre + 0.12*pore + 0.05*late
	})
	return c
}

// hash1 is a number from 0 to 1 that belongs to a year of a tree.
func hash1(year float64, seed uint64) float64 { return Noise(year*7.31, 3.7, 0, 0, seed+9) }

// Floor lays a floor of boards on y = 0: rows of boards of uneven length whose ends never line up with those of the row beside them, each from another part of the tree, with eased edges between them.
func Floor(o *Options) (*Model, error) {
	m := &Model{}
	kind := floorWoods[o.Style]
	long, deep := o.Or("width", 4), o.Or("depth", 3)
	// Rows run along X; along z the floor is laid as if it were turned and then turned back.
	turned := o.Pick("along") == "z"
	if turned {
		long, deep = deep, long
	}
	rows := max(1, math.Round(deep/o.Or("board-width", 0.14)))
	wide, reach := deep/rows, o.Or("board-length", 1.5)
	const thick, ease, gap = 0.018, 0.002, 0.0003

	tint := RGB(o.Color("color", kind.color))
	sheet := boardSheet(kind, tint, wide, o.Seed)
	mat := m.Mat("floor_boards", "#ffffff", kind.sheen, 0).Paint(sheet.Base(), sheet.Normal(0.3), sheet.ORM(0), false)
	r := o.Rand
	board := func(x0, x1, z0, z1 float64) {
		k, from, back := float64(r.N(floorCuts)), r.F(), r.N(2) == 1
		l := x1 - x0
		uv := func(x, z float64) [2]float64 {
			u := (from*max(0, floorLong-l) + (x - x0)) / floorLong
			v := Clamp((z-z0)/wide, 0.01, 0.99)
			if back {
				u, v = 1-u, 1-v
			}
			return [2]float64{u, (k + v) / floorCuts}
		}
		ring := func(in, y float64) [4]Vec {
			return [4]Vec{{x0 + in, y, z1 - in}, {x1 - in, y, z1 - in}, {x1 - in, y, z0 + in}, {x0 + in, y, z0 + in}}
		}
		top, edge, low := ring(gap+ease, thick), ring(gap, thick-ease), ring(gap, 0)
		face := func(s *Shell, q ...Vec) {
			n := len(s.P)
			for _, p := range q {
				s.P, s.UV = append(s.P, p), append(s.UV, uv(p[0], p[2]))
			}
			s.T = append(s.T, [3]int{n, n + 1, n + 2}, [3]int{n, n + 2, n + 3})
		}
		upper, sides := &Shell{}, &Shell{}
		face(upper, top[0], top[1], top[2], top[3])
		for i := range 4 {
			j := (i + 1) % 4
			face(sides, edge[i], edge[j], top[j], top[i])
			face(sides, low[i], low[j], edge[j], edge[i])
		}
		face(sides, low[3], low[2], low[1], low[0])
		// Seen from below the grain runs the other way round.
		for i := len(sides.P) - 4; i < len(sides.P); i++ {
			sides.UV[i] = uv(sides.P[i][0], z0+z1-sides.P[i][2])
		}
		// No two boards have taken the light and the finish alike.
		shade := 1 - kind.tone*1.6*r.F()
		warm := r.Off(0.04)
		tone := Vec{shade * (1 - max(0, -warm)), shade * (1 - math.Abs(warm)*0.4), shade * (1 - max(0, warm))}
		if turned {
			for _, s := range []*Shell{upper, sides} {
				s.RotY(math.Pi / 2)
			}
		}
		mat.Add(upper.Tint(tone), sides.Tint(Scale(tone, 0.3)))
	}
	var before []float64
	for row := range int(rows) {
		z := -deep/2 + wide*float64(row)
		var ends []float64
		for try := range 60 {
			// The first board is what was left of the last one of another row.
			ends = ends[:0]
			x := -long/2 + reach*r.In(0.2, 1)
			for x < long/2 {
				ends = append(ends, x)
				x += reach * r.In(0.55, 1)
			}
			if n := len(ends); n > 0 && long/2-ends[n-1] < reach*0.17 {
				ends[n-1] = long/2 - reach*0.3
			}
			clear := math.Inf(1)
			for _, a := range ends {
				for _, b := range before {
					clear = min(clear, math.Abs(a-b))
				}
			}
			if clear > min(0.2, reach*0.15)*(1-float64(try)/60) {
				break
			}
		}
		x := -long / 2
		for _, e := range append(ends, long/2) {
			board(x, e, z, z+wide)
			x = e
		}
		before = append([]float64{}, ends...)
	}
	return m, nil
}
