// Package teaware models the teapots and cups of kiln gen mesh teapot and cup: thrown bodies with a foot, a lid on its gallery, a hollow spout and a handle that thickens where it joins, in porcelain, stoneware, cast iron and enamelled steel, painted so that a pot and a cup of one style and seed match.
package teaware

import (
	"image"
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// arcs returns the share of a profile's length at which each of its points lies.
func arcs(p [][2]float64) []float64 {
	out := make([]float64, len(p))
	for i := 1; i < len(p); i++ {
		out[i] = out[i-1] + math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
	}
	for i := range out {
		out[i] /= out[len(out)-1]
	}
	return out
}

// outside returns the share of a profile's length where it first passes height y after its widest foot, on the way up.
func outside(p [][2]float64, y float64) float64 {
	a := arcs(p)
	for i := 1; i < len(p); i++ {
		if p[i-1][1] < y && p[i][1] >= y {
			return Mix(a[i-1], a[i], (y-p[i-1][1])/(p[i][1]-p[i-1][1]))
		}
	}
	return 1
}

// inside returns the share of a profile's length where it last passes height y, on the way down the inside of a cup.
func inside(p [][2]float64, y float64) float64 {
	a := arcs(p)
	for i := len(p) - 1; i > 0; i-- {
		if p[i-1][1] >= y && p[i][1] < y {
			return Mix(a[i-1], a[i], (y-p[i-1][1])/(p[i][1]-p[i-1][1]))
		}
	}
	return 1
}

// strip is the part of a canvas, from row top to row bottom, that one shell is laid out on.
type strip struct{ top, bottom float64 }

// row returns the canvas row at a share of the shell's profile from its start, which lies at the bottom.
func (s strip) row(share float64) float64 { return Mix(s.bottom, s.top, share) }

// lay fits a lathed shell to the strip.
func (s strip) lay(shell *Shell, c *Canvas) *Shell {
	return shell.Fit(0, s.top/float64(c.H), 1, s.bottom/float64(c.H))
}

// loose lays a handle or spout out on the strip at the scale the canvas has round a body of girth metres.
func (s strip) loose(shell *Shell, c *Canvas, girth float64) *Shell {
	long, wide := 0.0, 0.0
	for _, p := range shell.UV {
		wide, long = max(wide, p[0]), max(long, -p[1])
	}
	h := (s.bottom - s.top) / float64(c.H)
	return shell.Fit(0, s.top/float64(c.H), wide/girth, s.top/float64(c.H)+min(h, long/girth*float64(c.W)/float64(c.H)))
}

const (
	cobalt = "#1c3a86"
	white  = "#f3f0e8"
)

// porcelainGlaze is white porcelain with a hint of the brush's wash.
func porcelainGlaze(w, h int, seed uint64) *Canvas {
	c := NewCanvas(w, h, RGB(white), 0.1)
	c.Each(func(i int, x, y float64) {
		n := Fractal(x/160, y/160, w/160, 0, 3, seed)
		c.Color[i] = Scale(c.Color[i], 0.965+0.05*n)
		c.Height[i] = 1.5 * Fractal(x/90, y/90, 0, 0, 2, seed+1)
	})
	return c
}

// band paints a border between two rows: fine lines and a row of scallops, or lozenges, between them.
func band(c *Canvas, y0, y1 float64, scallops bool) {
	blue := RGB(cobalt)
	h := y1 - y0
	n := max(12, int(math.Round(float64(c.W)/(h*1.15))))
	step := float64(c.W) / float64(n)
	line := max(h*0.05, 1)
	for _, y := range []float64{y0, y0 + h*0.13, y1} {
		c.Stroke(0, y, float64(c.W), y, line, line, blue, 0.9)
	}
	for k := range n {
		x := (float64(k) + 0.5) * step
		if scallops {
			for r := range 2 {
				rad := step * (0.48 - 0.2*float64(r))
				for a := range 14 {
					t0, t1 := math.Pi*float64(a)/14, math.Pi*float64(a+1)/14
					c.Stroke(x-rad*math.Cos(t0), y0+h*0.18+rad*1.2*math.Sin(t0), x-rad*math.Cos(t1), y0+h*0.18+rad*1.2*math.Sin(t1), line*0.8, line*0.8, blue, 0.85)
				}
			}
			c.Dot(x, y0+h*0.28, h*0.07, blue, 0.9)
			c.Petal(x+step/2, y1-h*0.02, -math.Pi/2, h*0.3, h*0.12, blue, 0.7)
			continue
		}
		c.Petal(x-step*0.36, y0+h*0.56, 0, step*0.72, h*0.42, blue, 0.55)
		c.Petal(x-step*0.2, y0+h*0.56, 0, step*0.4, h*0.2, RGB(white), 0.9)
		c.Dot(x+step/2, y0+h*0.56, h*0.07, blue, 0.9)
	}
}

// peony paints a flower of three rings of petals, washed darker towards the middle, about x, y.
func peony(c *Canvas, x, y, r float64, rnd *Rand) {
	blue, pale := RGB(cobalt), Lerp(RGB(white), RGB(cobalt), 0.22)
	turn := rnd.In(0, 6)
	for ring := range 3 {
		n := []int{9, 7, 5}[ring]
		far := r * []float64{1, 0.72, 0.42}[ring]
		for k := range n {
			a := turn + float64(ring)*0.4 + 2*math.Pi*(float64(k)+rnd.Off(0.12))/float64(n)
			l := far * rnd.In(0.9, 1.08)
			w := far * 2 * math.Pi / float64(n) * 0.98
			sin, cos := math.Sincos(a)
			bx, by := x+cos*far*0.12, y+sin*far*0.12
			c.Lobe(bx, by, a, l+1.2, w+2.4, blue, 0.95)
			c.Lobe(bx, by, a, l, w, Lerp(RGB(white), pale, 0.4+0.5*float64(ring)), 1)
			c.Lobe(bx, by, a, l*0.6, w*0.6, blue, 0.38+0.12*float64(ring))
			c.Stroke(bx, by, bx+cos*l*0.55, by+sin*l*0.55, 1.1, 0.4, blue, 0.7)
		}
	}
	c.Dot(x, y, r*0.13, blue, 0.95)
	for k := range 9 {
		sin, cos := math.Sincos(float64(k) * 2 * math.Pi / 9)
		c.Dot(x+cos*r*0.2, y+sin*r*0.2, r*0.028, RGB(white), 0.9)
	}
}

// spray paints a curling stem with leaves and buds that ends in x1, y1.
func spray(c *Canvas, x0, y0, x1, y1, size float64, rnd *Rand) {
	blue := RGB(cobalt)
	bend := rnd.Off(0.4)
	path := Spline([]Vec{{x0, y0, 0}, {Mix(x0, x1, 0.35) - (y1-y0)*bend, Mix(y0, y1, 0.35) + (x1-x0)*bend, 0}, {Mix(x0, x1, 0.7) + (y1-y0)*bend*0.7, Mix(y0, y1, 0.7) - (x1-x0)*bend*0.7, 0}, {x1, y1, 0}}, 26)
	for i := 1; i < len(path); i++ {
		p, q := path[i-1], path[i]
		w := size * Mix(0.028, 0.012, float64(i)/26)
		c.Stroke(p[0], p[1], q[0], q[1], w, w, blue, 0.9)
		if i%4 != 2 {
			continue
		}
		along := math.Atan2(q[1]-p[1], q[0]-p[0])
		s := 1.0
		if i%8 == 2 {
			s = -1
		}
		a := along + s*rnd.In(0.7, 1.1)
		l := size * rnd.In(0.34, 0.5)
		c.Petal(q[0], q[1], a, l, l*0.46, blue, 0.55)
		c.Petal(q[0], q[1], a+0.05, l*0.96, l*0.2, blue, 0.6)
		sin, cos := math.Sincos(a)
		c.Stroke(q[0], q[1], q[0]+cos*l*0.9, q[1]+sin*l*0.9, 0.9, 0.4, RGB(white), 0.65)
	}
	c.Dot(x1, y1, size*0.09, blue, 0.75)
	c.Dot(x1-size*0.02, y1-size*0.02, size*0.05, RGB(white), 0.5)
}

// field paints n groups of a peony and its sprays round the canvas between two rows.
func field(c *Canvas, y0, y1 float64, n int, rnd *Rand) {
	h := y1 - y0
	step := float64(c.W) / float64(n)
	for k := range n {
		x, y := (float64(k)+0.5)*step+rnd.Off(step*0.04), y0+h*rnd.In(0.46, 0.56)
		r := min(h*0.36, step*0.2)
		for _, s := range []float64{-1, 1} {
			spray(c, x+s*r*0.5, y+r*0.3, x+s*min(step*0.42, r*2.3), y-h*rnd.In(0.1, 0.32), r, rnd)
			spray(c, x+s*r*0.4, y+r*0.5, x+s*min(step*0.36, r*1.9), y+h*rnd.In(0.2, 0.36), r*0.8, rnd)
		}
		peony(c, x, y, r, rnd)
		peony(c, x+step/2, y0+h*rnd.In(0.3, 0.68), r*0.42, rnd)
	}
}

// dip paints a stoneware piece: speckled raw clay below a wavering line and a glaze above it that pools at the line and thins to brown on the edges given as rows.
func dip(c *Canvas, s strip, line float64, clay, glaze string, edges []float64, seed uint64) {
	raw, coat := RGB(clay), RGB(glaze)
	w := float64(c.W)
	c.Within(0, s.top, w-1, s.bottom-1, func(i int, x, y float64) {
		wave := line + (Noise(x/w*7, 0, 7, 0, seed)-0.5)*26 + (Noise(x/w*31, 3, 31, 0, seed)-0.5)*10
		speck := math.Pow(Noise(x/3.2, y/3.2, 0, 0, seed+2), 9)
		rings := math.Sin(y/7.5+3*Noise(x/w*3, y/90, 3, 0, seed+3)) * 0.5
		cloud := Fractal(x/w*9, y/w*9, 9, 0, 4, seed+4)
		if y > wave {
			c.Color[i] = Scale(raw, 0.82+0.3*cloud)
			c.Over(i, RGB("#4a2c1a"), speck*2.2)
			c.Rough[i] = 0.86
			c.Height[i] = rings*1.2 + 1.6*Noise(x/2.3, y/2.3, 0, 0, seed+5)
			c.Over(i, RGB("#6b3f22"), 0.5*(1-Smooth(0, 9, y-wave)))
			return
		}
		thin := 0.0
		for _, e := range edges {
			thin = max(thin, 1-Smooth(1, 15, math.Abs(y-e)+5*(cloud-0.5)))
		}
		pool := 1 - Smooth(0, 34, wave-y)
		c.Color[i] = Scale(coat, 0.78+0.42*cloud-0.24*pool)
		c.Over(i, RGB("#7a4a28"), 0.75*thin)
		c.Over(i, RGB("#5b3a22"), min(0.75, speck*1.6))
		c.Rough[i] = 0.2 + 0.12*cloud
		c.Height[i] = rings*0.8 + 4*Smooth(0, 7, wave-y)
	})
}

// enamel paints vitreous enamel: the colour with a spatter of white, and black steel where the coat has chipped along the rows given.
func enamel(c *Canvas, s strip, color string, edges []float64, seed uint64) {
	base := RGB(color)
	w := float64(c.W)
	rnd := NewRand(int64(seed))
	c.Within(0, s.top, w-1, s.bottom-1, func(i int, x, y float64) {
		c.Color[i] = Scale(base, 0.9+0.2*Fractal(x/w*8, y/w*8, 8, 0, 3, seed))
		c.Rough[i] = 0.16
		c.Height[i] = 2 * Fractal(x/60, y/60, 0, 0, 2, seed+1)
	})
	area := w * (s.bottom - s.top)
	for range int(area / 150) {
		x, y := rnd.F()*w, rnd.In(s.top, s.bottom)
		r := 0.5 + 2.4*math.Pow(rnd.F(), 4)
		c.Stroke(x, y, x+rnd.Off(r), y+rnd.Off(r), r, r*0.7, RGB("#e6e9ea"), rnd.In(0.45, 0.95))
	}
	for _, e := range edges {
		for range 5 {
			x, y, r := rnd.F()*w, e+rnd.Off(6), rnd.In(2, 7)
			c.Within(x-2*r, y-r, x+2*r, y+r, func(i int, px, py float64) {
				d := math.Hypot((px-x)/2, py-y) + 2.2*Noise(px/3, py/3, 0, 0, seed+9)
				k := Clamp(r-d, 0, 1)
				c.Over(i, RGB("#1a1614"), k)
				c.Rough[i] = Mix(c.Rough[i], 0.75, k)
				c.Height[i] -= 3 * k
			})
		}
	}
}

func maps(c *Canvas, metallic, relief float64) (base, normal, orm image.Image) {
	return c.Base(), c.Normal(relief), c.ORM(metallic)
}

// joined widens a handle's or spout's section towards the ends that join the body.
func joined(t, share, by float64, both bool) float64 {
	k := 1 + by*math.Pow(1-Smooth(0, share, t), 2)
	if both {
		k += by * math.Pow(1-Smooth(0, share, 1-t), 2)
	}
	return k
}
