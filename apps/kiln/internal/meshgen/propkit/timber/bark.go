// Package timber makes what is left of trees, the logs and stumps of kiln gen mesh log and stump, and paints the bark, end grain and split wood they share with kiln gen mesh tree.
package timber

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Barks are the kinds of bark Bark paints.
var Barks = []string{"oak", "pine", "birch"}

// Bark paints a bark that repeats both ways, its fissures running up the image; one repeat is about 0.45 m of a grown trunk.
func Bark(kind string, size int, seed uint64) *Canvas {
	c := NewCanvas(size, size, Vec{}, 0.95)
	n := float64(size)
	switch kind {
	case "pine":
		// Plates parted by dark cracks, each with flakes of its own.
		type cell struct{ x, y, tone float64 }
		const cols, rows = 7, 4
		cells := make([]cell, cols*rows)
		r := NewRand(int64(seed))
		for i := range cells {
			cells[i] = cell{(float64(i%cols) + 0.5*float64(i/cols%2) + 0.5 + r.Off(0.24)) / cols, (float64(i/cols) + 0.5 + r.Off(0.3)) / rows, r.F()}
		}
		c.Each(func(i int, x, y float64) {
			u, v := x/n, y/n
			wu, wv := u+0.035*(Fractal(u*8, v*6, 8, 6, 3, seed)-0.5), v+0.05*(Fractal(u*9, v*7, 9, 7, 3, seed+1)-0.5)
			d1, d2, tone := 9.0, 9.0, 0.0
			for _, e := range cells {
				dx, dy := wu-e.x, wv-e.y
				dx -= math.Round(dx)
				dy -= math.Round(dy)
				d := math.Hypot(dx*cols, dy*rows*0.8)
				if d < d1 {
					d1, d2, tone = d, d1, e.tone
				} else if d < d2 {
					d2 = d
				}
			}
			gap := Smooth(0.02, 0.2, d2-d1)
			flake := Fractal(u*22, v*13, 22, 13, 4, seed+3)
			steps := math.Floor(flake*6) / 6
			fine := Noise(u*90, v*60, 90, 60, seed+4)
			c.Height[i] = n / 512 * (11*gap + 5*steps*gap + 1.2*fine)
			col := Lerp(RGB("#8a5a42"), RGB("#6f5648"), tone)
			col = Lerp(col, RGB("#a98a78"), 0.55*Smooth(0.45, 0.75, flake))
			c.Color[i] = Scale(Lerp(RGB("#2a1c16"), col, 0.12+0.88*gap), 0.82+0.3*fine)
		})
	case "birch":
		c.Each(func(i int, x, y float64) {
			u, v := x/n, y/n
			w := v + 0.02*(Fractal(u*3, v*6, 3, 6, 3, seed)-0.5)
			tone := Fractal(u*2, w*24, 2, 24, 4, seed+1)
			curl := Smooth(0.6, 0.72, Noise(u*4, w*44, 4, 44, seed+2)) * Smooth(0.45, 0.6, Noise(u*7, w*5, 7, 5, seed+3))
			dash := Smooth(0.72, 0.8, Noise(u*13, w*70, 13, 70, seed+4)) * Smooth(0.35, 0.55, Noise(u*5, w*9, 5, 9, seed+5))
			// Dark, cracked patches where branches once were.
			patch := Smooth(0.66, 0.78, Fractal(u*3, v*2, 3, 2, 4, seed+6)+0.12*(Noise(u*20, v*24, 20, 24, seed+7)-0.5))
			crack := 1 - Smooth(0.03, 0.16, math.Abs(2*Fractal(u*11, v*4, 11, 4, 3, seed+8)-1))
			c.Color[i] = Lerp(RGB("#e6e1d6"), RGB("#cfc3b0"), Smooth(0.35, 0.75, tone))
			c.Over(i, RGB("#c49a7c"), 0.45*curl)
			c.Over(i, RGB("#3b322c"), 0.85*dash)
			c.Over(i, Lerp(RGB("#4a423b"), RGB("#1d1917"), crack), 0.94*patch)
			c.Height[i] = n / 512 * (2.4*tone + 3*curl - 1.5*dash + patch*(4*Noise(u*26, v*12, 26, 12, seed+9)-6*crack))
			c.Rough[i] = 0.72 + 0.23*patch
		})
	default:
		// Long ridges that part and join, each broken across into blocks and scored along its length, with narrow furrows between them.
		type cell struct{ x, y, tone, tall float64 }
		const cols, rows = 13, 5
		cells := make([]cell, cols*rows)
		r := NewRand(int64(seed))
		for i := range cells {
			cells[i] = cell{(float64(i/rows) + 0.5 + r.Off(0.3)) / cols, (float64(i%rows) + 0.5*float64(i/rows%2) + 0.5 + r.Off(0.42)) / rows, r.F(), r.In(0.7, 1)}
		}
		c.Each(func(i int, x, y float64) {
			u, v := x/n, y/n
			wu := u + 0.06*(Fractal(u*3, v*4, 3, 4, 2, seed)-0.5) + 0.03*(Fractal(u*20, v*10, 20, 10, 3, seed+1)-0.5)
			wv := v + 0.05*(Fractal(u*16, v*9, 16, 9, 3, seed+2)-0.5)
			d1, d2 := 9.0, 9.0
			var own cell
			for _, e := range cells {
				dx, dy := wu-e.x, wv-e.y
				dx -= math.Round(dx)
				dy -= math.Round(dy)
				d := math.Hypot(dx*cols, dy*rows*0.62)
				if d < d1 {
					d1, d2, own = d, d1, e
				} else if d < d2 {
					d2 = d
				}
			}
			gap := d2 - d1
			ridge := Smooth(0.03, 0.34, gap)
			crest := Smooth(0.15, 0.75, gap)
			score := Smooth(0.4, 0.62, Fractal(wu*46, v*6, 46, 6, 3, seed+3))
			fine := Fractal(u*70, v*26, 70, 26, 3, seed+4)
			c.Height[i] = n / 512 * (10*ridge*own.tall + 6*crest + 3.4*score*ridge + 2.6*fine)
			col := Lerp(RGB("#574839"), RGB("#75634f"), own.tone)
			col = Lerp(col, RGB("#9d8c76"), 0.7*crest*(0.35+0.65*score))
			col = Scale(col, (0.62+0.38*score)*(0.72+0.56*fine))
			c.Color[i] = Lerp(RGB("#1d1510"), col, 0.12+0.88*ridge)
			c.Over(i, RGB("#8b937a"), 0.3*crest*Smooth(0.6, 0.78, Fractal(u*4, v*4, 4, 4, 5, seed+5)))
		})
	}
	return c
}

// BarkMat is a material with a bark that repeats, its colours multiplied by tint when that is not empty.
func BarkMat(m *Model, name, kind string, seed uint64) (*Mat, *Canvas) {
	c := Bark(kind, 512, seed)
	mat := m.Mat(name, "#ffffff", 0.95, 0).Paint(c.Base(), c.Normal(0.5), c.ORM(0), true)
	return mat, c
}

// relief samples a bark's height, from about 0 to 1, for geometry that follows the image.
func relief(c *Canvas, u, v float64) float64 {
	sum := 0.0
	x, y := int(math.Floor(u*float64(c.W))), int(math.Floor(v*float64(c.H)))
	const step = 5
	for j := -1; j <= 1; j++ {
		for i := -1; i <= 1; i++ {
			px, py := (((x+i*step)%c.W)+c.W)%c.W, (((y+j*step)%c.H)+c.H)%c.H
			sum += c.Height[py*c.W+px]
		}
	}
	return sum / 9 / 20
}

// Rings paints the cut face of a trunk on a square image whose inscribed circle is the edge of the wood: rings of uneven years about a heart off the middle, dark heartwood, cracks from the heart outwards and the marks of the saw. Fresh is 1 for newly cut wood and 0 for wood gone grey.
func Rings(size int, kind string, fresh float64, saw bool, seed uint64) *Canvas {
	pale, dark, heart := RGB("#cfa673"), RGB("#9a6a3c"), RGB("#8a5a35")
	switch kind {
	case "pine":
		pale, dark, heart = RGB("#e0bb80"), RGB("#b8803f"), RGB("#b87a48")
	case "birch":
		pale, dark, heart = RGB("#e6cfa6"), RGB("#c09a68"), RGB("#cda678")
	}
	grey := RGB("#8c8478")
	c := NewCanvas(size, size, pale, 0.8)
	r := NewRand(int64(seed) + 77)
	// The outer end of each year's ring.
	var years []float64
	for t := 0.012; t < 1.3; {
		years = append(years, t)
		t += r.In(0.018, 0.05) * Mix(1.15, 0.6, Clamp(t, 0, 1))
	}
	hx, hy := r.Off(0.07), r.Off(0.07)
	type crack struct{ a, from, to, w float64 }
	var cracks []crack
	for k := range 9 {
		w := r.In(0.004, 0.011)
		from := 0.0
		if k > 3 {
			from = r.In(0.3, 0.7)
		}
		cracks = append(cracks, crack{r.In(0, 2*math.Pi), from, from + r.In(0.2, 0.55), w})
	}
	sawTurn := r.In(0, 6)
	c.Each(func(i int, x, y float64) {
		u, v := 2*x/float64(size)-1, 2*y/float64(size)-1
		rim := math.Hypot(u, v)
		k := 1 - rim
		px, py := u-hx*k, v-hy*k
		a := math.Atan2(py, px)
		d := math.Hypot(px, py)
		d += 0.03*d*(Fractal(math.Cos(a)*1.6+5, math.Sin(a)*1.6+5, 0, 0, 3, seed)-0.5)*2 + 0.006*(Noise(u*9, v*9, 0, 0, seed+1)-0.5)
		n := 0
		for n < len(years)-1 && years[n] < d {
			n++
		}
		from := 0.0
		if n > 0 {
			from = years[n-1]
		}
		t := (d - from) / (years[n] - from)
		late := Smooth(0.45, 0.95, t) * (1 - Smooth(0.96, 1, t))
		own := hashed(n, seed)
		col := Lerp(pale, dark, late*(0.55+0.3*own))
		core := 1 - Smooth(0.45, 0.62, d+0.05*(Fractal(u*4, v*4, 0, 0, 2, seed+2)-0.5))
		col = Lerp(col, Scale(heart, 1-0.35*late), 0.62*core)
		grain := Noise(a*60, d*5, 0, 0, seed+3)
		col = Scale(col, 0.9+0.16*grain)
		height := -1.6*late*(1.3-fresh) + 0.8*grain
		if saw {
			// Arcs of the chain's teeth across the face.
			s, co := math.Sincos(sawTurn)
			across := u*co + v*s + 0.12*(u*s-v*co)*(u*s-v*co)
			mark := 0.5 + 0.5*math.Sin(across*150+4*Noise(across*14, 0, 0, 0, seed+4))
			mark *= Smooth(0.3, 0.7, Noise(across*9, 2, 0, 0, seed+5))
			col = Scale(col, 1-0.1*mark)
			height += 1.8 * mark
		}
		deep := 0.0
		for _, e := range cracks {
			da := math.Abs(math.Remainder(a-e.a-0.1*(Noise(d*7, e.a*9, 0, 0, seed+6)-0.5), 2*math.Pi)) * d
			w := e.w * (1.6 - fresh) * Smooth(0, 0.05, d-e.from) * (1 - Smooth(e.to-0.22, e.to, d))
			deep = max(deep, 1-Smooth(w*0.4, w*1.2+1e-4, da))
		}
		col = Lerp(col, grey, (1-fresh)*(0.6+0.25*Fractal(u*5, v*5, 0, 0, 3, seed+7)))
		col = Lerp(col, RGB("#1d130c"), 0.9*deep)
		// The inner bark stains the last few millimetres.
		col = Lerp(col, RGB("#5b3d28"), 0.8*Smooth(0.965, 0.995, rim))
		c.Color[i] = col
		c.Height[i] = float64(size) / 512 * (height - 9*deep)
		c.Rough[i] = 0.74 + 0.18*(1-fresh)
	})
	return c
}

func hashed(n int, seed uint64) float64 { return NewRand(int64(seed)*131 + int64(n)).F() }

// SplitWood paints a riven face, its fibres running along U, that repeats along U.
func SplitWood(size int, kind string, seed uint64) *Canvas {
	pale, dark := RGB("#cda472"), RGB("#9c6b3d")
	switch kind {
	case "pine":
		pale, dark = RGB("#e2bd84"), RGB("#bd8547")
	case "birch":
		pale, dark = RGB("#e8d3ac"), RGB("#c6a273")
	}
	c := NewCanvas(size, size/2, pale, 0.85)
	c.Each(func(i int, x, y float64) {
		u, v := x/float64(size), 2*y/float64(size)
		w := v + 0.05*(Fractal(u*2, v*3, 2, 0, 3, seed)-0.5)
		year := math.Pow(0.5+0.5*math.Sin(w*52+5*Noise(w*6, 0, 0, 0, seed+1)), 3)
		fibre := Fractal(u*5, w*110, 5, 0, 3, seed+2)
		splinter := Smooth(0.62, 0.72, Noise(u*4, w*38, 4, 0, seed+3))
		c.Color[i] = Scale(Lerp(pale, dark, 0.5*year+0.18*splinter), 0.74+0.42*fibre)
		c.Height[i] = float64(size) / 512 * (5*fibre + 4*splinter + 2*year)
	})
	return c
}

// MossMat is a deep green cushion of moss that repeats.
func MossMat(m *Model, color string, seed uint64) *Mat {
	c := NewCanvas(256, 256, Vec{}, 1)
	base := RGB(color)
	c.Each(func(i int, x, y float64) {
		u, v := x/256, y/256
		tuft := Fractal(u*9, v*9, 9, 9, 2, seed)
		blade := Noise(u*84, v*84, 84, 84, seed+1)
		tip := Smooth(0.55, 0.9, blade) * tuft
		c.Color[i] = Lerp(Scale(base, 0.35+0.9*tuft*(0.6+0.6*blade)), RGB("#a9b45a"), 0.45*tip)
		c.Height[i] = 6*tuft + 4*blade
	})
	return m.Mat("moss", "#ffffff", 1, 0).Paint(c.Base(), c.Normal(0.6), nil, true)
}
