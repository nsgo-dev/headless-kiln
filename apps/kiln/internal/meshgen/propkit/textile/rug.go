// Package textile makes the rugs of kiln gen mesh rug: a pattern drawn knot by knot, a pile or flat weave in relief, and a cloth that lies as cloth does, with an edge that is not ruler-straight, a corner that lifts and a fringe.
package textile

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Styles are the styles of Rug.
var Styles = []string{"persian", "kilim", "berber", "braided", "kazak"}

// Size returns the width and depth in metres of a style when none is asked for.
func Size(style string) (w, d float64) {
	switch style {
	case "kilim":
		return 1.8, 1.2
	case "berber":
		return 2, 1.4
	case "kazak":
		return 2.4, 1.6
	case "braided":
		return 1.5, 1.5
	}
	return 2.1, 1.45
}

// Rug builds a rug that lies on y = 0, its length along X.
func Rug(o *Options) (*Model, error) {
	m := &Model{}
	w, d := Size(o.Style)
	w, d = o.Or("width", w), o.Or("depth", d)
	if o.Style == "braided" {
		braided(m, o, w, d)
		return m, nil
	}
	px := int(Clamp(math.Round(w*640/64)*64, 512, 1536))
	c := NewCanvas(px, max(256, int(math.Round(float64(px)*d/w/32))*32), RGB("#7d1f1c"), 0.95)
	thick := 0.009
	switch o.Style {
	case "kilim":
		thick = 0.005
		kilim(c, o, w)
	case "berber":
		thick = 0.018
		berber(c, o, w)
	case "kazak":
		thick = 0.01
		kazak(c, o, w)
	default:
		persian(c, o, w)
	}
	pile := m.Mat("rug_wool", "#ffffff", 0.95, 0).Paint(c.Base(), c.Normal(0.55), nil, false)
	pile.Roughness = 0.95
	r := o.Rand
	seed := uint64(o.Seed)
	curl := [2]float64{float64(1 - 2*r.N(2)), float64(1 - 2*r.N(2))}
	rise := r.In(0.008, 0.016)
	// lie is where the point at u, v of the cloth lies on the floor and how high its underside is there.
	lie := func(u, v float64) (x, z, lift float64) {
		x, z = (u-0.5)*w, (v-0.5)*d
		x += (Noise(v*4, 1, 0, 0, seed)-0.5)*0.022*(2*u-1) + (Noise(v*3, 7, 0, 0, seed)-0.5)*0.012
		z += (Noise(u*5, 2, 0, 0, seed)-0.5)*0.018*(2*v-1) + (Noise(u*3, 8, 0, 0, seed)-0.5)*0.014
		// One corner lifts, and a shallow ripple runs in from an edge.
		corner := math.Hypot(w/2-x*curl[0], d/2-z*curl[1])
		lift = rise * math.Pow(1-Smooth(0, 0.22, corner), 2)
		ripple := math.Exp(-math.Pow((x*curl[0]+0.18*w)/0.035, 2)) * Smooth(0, d*0.5, -z*curl[1])
		lift += 0.007 * ripple
		return x, z, lift
	}
	nu, nv := int(math.Ceil(w/0.03)), int(math.Ceil(d/0.03))
	// The outermost cells are narrow so that the edge can turn down.
	at := func(t float64, n int) float64 {
		i := math.Round(t * float64(n))
		switch {
		case i == 0 || i == float64(n):
			return i / float64(n)
		case i == 1:
			return 0.2 / float64(n)
		case i == float64(n-1):
			return 1 - 0.2/float64(n)
		}
		return t
	}
	sheet := Slab(nu, nv, func(u, v float64) Vec {
		edge := u == 0 || u == 1 || v == 0 || v == 1
		a, b := at(u, nu), at(v, nv)
		x, z, lift := lie(a, b)
		h := thick * (0.94 + 0.12*Noise(x*9+50, z*9+50, 0, 0, seed+3))
		if edge {
			h = thick * 0.5
		}
		return Vec{x, lift + h, z}
	}, func(u, v float64) Vec {
		x, z, lift := lie(at(u, nu), at(v, nv))
		return Vec{x, lift, z}
	})
	// The cells are uneven, the pattern is not.
	for i := range (nu + 1) * (nv + 1) {
		sheet.UV[i] = [2]float64{at(float64(i%(nu+1))/float64(nu), nu), at(float64(i/(nu+1))/float64(nv), nv)}
	}
	pile.Add(sheet)

	fringe := m.Mat("fringe_wool", o.Color("fringe-color", "#d8cbb0"), 0.95, 0)
	n, bundles := int(d/0.017), 2
	if o.Style == "kazak" {
		n, bundles = int(d/0.021), 1
	}
	for _, side := range []float64{0, 1} {
		out := 2*side - 1
		for k := range n {
			v := (float64(k) + 0.5) / float64(n)
			x, z, lift := lie(side, v)
			for strand := range bundles {
				l := r.In(0.05, 0.075)
				drift := r.Off(0.012) + 0.006*float64(strand*2+1-bundles)
				y := lift + thick*0.35
				path := []Vec{
					{x - out*0.004, y, z},
					{x + out*0.014, min(y+0.0015, lift*0.7+0.005), z + drift*0.15},
					{x + out*l*0.6, lift*0.3 + 0.0026, z + drift*0.6},
					{x + out*l, 0.0016, z + drift},
				}
				if bundles == 1 {
					for i := range path {
						path[i][1] = max(path[i][1], 0.0044)
					}
					fringe.Add(tassel(Spline(path, 9)))
					continue
				}
				fringe.Add(Tube(path, Vec{0, 1, 0}, 5, func(t float64) (float64, float64) {
					k := Mix(1, 0.55, t)
					return 0.0026 * k, 0.0019 * k
				}))
			}
		}
	}
	return m, nil
}

// knots turns a drawing into weave: each cell of size pixels takes one colour with a little of its own, in rows that were dyed in lots.
func knots(c *Canvas, cx, cy int, seed uint64, relief func(du, dv float64) float64) {
	src := append([]Vec{}, c.Color...)
	c.Each(func(i int, x, y float64) {
		kx, ky := int(x)/cx, int(y)/cy
		sx, sy := min(kx*cx+cx/2, c.W-1), min(ky*cy+cy/2, c.H-1)
		lot := Noise(float64(ky)/26, 0, 0, 0, seed)*0.16 + Noise(float64(kx)/90, float64(ky)/7, 0, 0, seed+1)*0.12
		own := Noise(float64(kx)*1.7, float64(ky)*1.7, 0, 0, seed+2) * 0.2
		wear := 0.1 * Smooth(0.55, 0.85, Fractal(x/210, y/210, 0, 0, 3, seed+3))
		c.Color[i] = Lerp(Scale(src[sy*c.W+sx], 0.78+lot+own), RGB("#b7a78c"), wear)
		du, dv := (x-float64(kx*cx))/float64(cx)-0.5, (y-float64(ky*cy))/float64(cy)-0.5
		c.Height[i] = relief(du, dv) + 1.1*own*5
	})
}

// quarter draws in one quarter of a canvas and mirrors it into the others; coordinates run from the middle outwards in pixels.
type quarter struct {
	c      *Canvas
	cx, cy float64
}

func (q quarter) each(f func(x, y func(float64) float64, turn func(float64) float64)) {
	for _, sx := range []float64{1, -1} {
		for _, sy := range []float64{1, -1} {
			f(func(x float64) float64 { return q.cx + sx*x }, func(y float64) float64 { return q.cy + sy*y }, func(a float64) float64 {
				sin, cos := math.Sincos(a)
				return math.Atan2(sy*sin, sx*cos)
			})
		}
	}
}

// bloom draws a rosette of n petals in two rings with a dark outline.
func bloom(c *Canvas, x, y, r float64, n int, turn float64, outline, outer, inner, heart Vec) {
	for pass := range 2 {
		for k := range n {
			a := turn + 2*math.Pi*float64(k)/float64(n)
			w := 2 * math.Pi * r / float64(n)
			if pass == 0 {
				c.Lobe(x, y, a, r+1.6, w*0.95+2.6, outline, 1)
			} else {
				c.Lobe(x, y, a, r, w*0.9, outer, 1)
			}
		}
	}
	for k := range n {
		a := turn + 2*math.Pi*(float64(k)+0.5)/float64(n)
		c.Lobe(x, y, a, r*0.62, 2*math.Pi*r*0.5/float64(n), inner, 1)
	}
	c.Dot(x, y, r*0.24, outline, 1)
	c.Dot(x, y, r*0.17, heart, 1)
}

// palmette draws a flower seen from the side, its petals fanned about the angle.
func palmette(c *Canvas, x, y, angle, r float64, outline, outer, inner, heart Vec) {
	for pass := range 2 {
		for k := range 7 {
			f := (float64(k) - 3) / 3
			a := angle + f*1.25
			l := r * (1 - 0.28*f*f)
			if pass == 0 {
				c.Lobe(x, y, a, l+1.8, r*0.46+3, outline, 1)
			} else {
				c.Lobe(x, y, a, l, r*0.42, outer, 1)
			}
		}
	}
	for k := range 5 {
		f := (float64(k) - 2) / 2
		c.Petal(x, y, angle+f*0.85, r*0.68*(1-0.2*f*f), r*0.26, inner, 1)
	}
	sin, cos := math.Sincos(angle)
	c.Dot(x+cos*r*0.12, y+sin*r*0.12, r*0.2, outline, 1)
	c.Dot(x+cos*r*0.12, y+sin*r*0.12, r*0.13, heart, 1)
	for _, s := range []float64{-1, 1} {
		c.Petal(x, y, angle+s*1.95, r*0.7, r*0.24, outline, 1)
		c.Petal(x, y, angle+s*1.95, r*0.62, r*0.15, heart, 1)
	}
}

func vine(c *Canvas, points []Vec, w float64, col Vec) {
	p := Spline(points, 14*(len(points)-1))
	for i := 1; i < len(p); i++ {
		c.Stroke(p[i-1][0], p[i-1][1], p[i][0], p[i][1], w, w, col, 1)
	}
}

func fillRect(c *Canvas, x0, y0, x1, y1 float64, col Vec) {
	c.Within(max(x0, 0), y0, min(x1, float64(c.W-1)), y1, func(i int, x, y float64) {
		if x >= x0 && x < x1 && y >= y0 && y < y1 {
			c.Color[i] = col
		}
	})
}

func persian(c *Canvas, o *Options, w float64) {
	red, navy := RGB(o.Color("color", "#8c1f1d")), RGB(o.Color("border-color", "#16223f"))
	ivory, gold, rose, sky, leaf := RGB("#e2d3b0"), RGB("#b98436"), RGB("#c4705a"), RGB("#5d7d93"), RGB("#4c6148")
	W, H := float64(c.W), float64(c.H)
	m := W / w // pixels in a metre
	frame := func(in float64, col Vec) { fillRect(c, in, in, W-in, H-in, col) }
	b := min(1, H/W/0.62) * m
	frame(0, navy)
	frame(0.012*b, gold)
	frame(0.017*b, ivory)
	outer, main, inner := 0.017*b, 0.055*b, 0.225*b
	frame(main-0.005*b, navy)
	frame(main, red)
	frame(main+0.004*b, navy)
	frame(inner, gold)
	frame(inner+0.005*b, ivory)
	frame(inner+0.038*b, gold)
	in := inner + 0.044*b
	frame(in, red)

	q := quarter{c, W / 2, H / 2}
	hw, hh := W/2, H/2
	// Guard borders: small blooms and lozenges in turn.
	guard := func(at, size float64) {
		for _, long := range []bool{true, false} {
			reach, off := hw, hh-at
			if !long {
				reach, off = hh, hw-at
			}
			n := int(math.Round((reach - at) / (size * 1.35)))
			step := (reach - at) / float64(n)
			for k := range n + 1 {
				t := float64(k) * step
				q.each(func(x, y, turn func(float64) float64) {
					px, py := x(t), y(off)
					if !long {
						px, py = x(off), y(t)
					}
					if k%2 == 0 {
						bloom(c, px, py, size*0.42, 6, 0, navy, red, ivory, gold)
						return
					}
					for a := range 4 {
						c.Petal(px, py, float64(a)*math.Pi/2, size*0.46, size*0.3, []Vec{sky, leaf}[k/2%2], 1)
					}
				})
			}
		}
	}
	guard((outer+main-0.005*b)/2, main-outer-0.012*b)
	guard(inner+0.0215*b, 0.026*b)

	// The main border: palmettes that turn in and out along a vine.
	mid, band := (main+inner)/2, inner-main
	for _, long := range []bool{true, false} {
		reach, off := hw-mid, hh-mid
		if !long {
			reach, off = hh-mid, hw-mid
		}
		n := max(2, int(math.Round(reach/(band*0.82))))
		step := reach / float64(n)
		q.each(func(x, y, turn func(float64) float64) {
			at := func(t, across float64) (float64, float64) {
				if long {
					return x(t), y(off + across)
				}
				return x(off + across), y(t)
			}
			face := func(a float64) float64 {
				// a is measured from along the border towards its outside.
				if long {
					return turn(a)
				}
				return turn(math.Pi/2 - a)
			}
			var wave []Vec
			for k := range 4*n + 1 {
				t := float64(k) / 4 * step
				px, py := at(t, band*0.24*math.Sin(float64(k)*math.Pi/4))
				wave = append(wave, Vec{px, py})
			}
			vine(c, wave, 1.7, gold)
			for k := range 4 * n {
				t := (float64(k) + 0.5) / 4 * step
				px, py := at(t, band*0.24*math.Sin((float64(k)+0.5)*math.Pi/4))
				s := float64(1 - 2*(k%2))
				c.Petal(px, py, face(s*0.9), band*0.17, band*0.08, []Vec{leaf, sky, rose}[k%3], 1)
			}
			for k := range n + 1 {
				t := float64(k) * step
				if k == n {
					break
				}
				up := float64(1 - 2*(k%2))
				px, py := at(t, -up*band*0.06)
				if k%2 == 0 {
					palmette(c, px, py, face(up*math.Pi/2), band*0.36, ivory, red, rose, gold)
				} else {
					palmette(c, px, py, face(up*math.Pi/2), band*0.33, ivory, sky, ivory, gold)
				}
				px, py = at(t+step/2, up*band*0.02)
				bloom(c, px, py, band*0.17, 8, 0.2, ivory, gold, red, navy)
			}
			px, py := at(reach, 0)
			bloom(c, px, py, band*0.36, 10, 0, ivory, rose, red, gold)
		})
	}

	fw, fh := hw-in, hh-in
	// The field's own flowers, mirrored, on vines that branch from the medallion's ends.
	r := o.Rand
	type spot struct{ x, y, r float64 }
	var spots []spot
	for range 900 {
		s := spot{r.In(0.03, 0.97) * fw, r.In(0.04, 0.95) * fh, r.In(0.018, 0.034) * m}
		if s.x < s.r*1.4 && s.x > s.r*0.3 || s.y < s.r*1.4 && s.y > s.r*0.3 {
			continue
		}
		clear := true
		for _, e := range spots {
			clear = clear && math.Hypot(e.x-s.x, e.y-s.y) > (e.r+s.r)*1.55
		}
		if clear {
			spots = append(spots, s)
		}
	}
	for i, s := range spots {
		q.each(func(x, y, turn func(float64) float64) {
			for _, e := range spots[:i] {
				if d := math.Hypot(e.x-s.x, e.y-s.y); d < 0.11*m {
					vine(c, []Vec{{x(e.x), y(e.y)}, {x((e.x+s.x)/2 + (e.y-s.y)*0.22), y((e.y+s.y)/2 - (e.x-s.x)*0.22)}, {x(s.x), y(s.y)}}, 1, leaf)
				}
			}
		})
	}
	for i, s := range spots {
		q.each(func(x, y, turn func(float64) float64) {
			for k := range 3 {
				c.Petal(x(s.x), y(s.y), turn(float64(i)*1.3+float64(k)*2.1), s.r*1.7, s.r*0.62, []Vec{leaf, sky}[k%2], 1)
			}
			if i%4 == 0 {
				palmette(c, x(s.x), y(s.y), turn(float64(i)), s.r, navy, []Vec{ivory, gold}[i/4%2], rose, navy)
			} else {
				bloom(c, x(s.x), y(s.y), s.r*0.8, 6+i%3, float64(i), navy, []Vec{ivory, sky, gold, rose}[i%4], red, ivory)
			}
		})
	}

	// scalloped is the reach of a lobed outline of radii a and b at an angle.
	scalloped := func(x, y, a, b float64, n int) float64 {
		t := math.Atan2(y/b, x/a)
		lobe := 0.9 + 0.1*math.Abs(math.Cos(float64(n)/2*t))
		return math.Hypot(x/a, y/b) / lobe
	}
	inside := func(d, line float64) float64 { return Clamp((1-d)*line+0.5, 0, 1) }
	ma, mb := fw*0.5, fh*0.62
	shape := func(k float64, col Vec, n int) {
		c.Each(func(i int, x, y float64) {
			c.Over(i, col, inside(scalloped(x-hw, y-hh, ma*k, mb*k, n), mb*k))
		})
	}
	// Corner pieces of the medallion's colours.
	corner := func(k float64, col Vec) {
		c.Each(func(i int, x, y float64) {
			u, v := fw-math.Abs(x-hw), fh-math.Abs(y-hh)
			if u >= 0 && v >= 0 {
				c.Over(i, col, inside(scalloped(u, v, ma*0.86*k, mb*0.78*k, 16), mb*k))
			}
		})
	}
	corner(1.05, gold)
	corner(1.02, navy)
	corner(0.96, ivory)
	corner(0.93, sky)
	q.each(func(x, y, turn func(float64) float64) {
		palmette(c, x(fw*0.94), y(fh*0.93), turn(math.Atan2(-fh, -fw*0.7)), mb*0.4, navy, red, ivory, gold)
		bloom(c, x(fw*0.78), y(fh*0.94), mb*0.1, 8, 0, navy, ivory, red, gold)
		bloom(c, x(fw*0.955), y(fh*0.63), mb*0.1, 8, 0, navy, ivory, red, gold)
		c.Petal(x(fw*0.86), y(fh*0.72), turn(-2.4), mb*0.2, mb*0.07, leaf, 1)
	})
	// Pendants on the long axis.
	q.each(func(x, y, turn func(float64) float64) {
		vine(c, []Vec{{x(ma * 0.95), y(0)}, {x(ma * 1.2), y(0)}, {x(ma * 1.34), y(0)}}, 2, gold)
		palmette(c, x(ma*1.22), y(0), turn(0), mb*0.3, ivory, navy, sky, gold)
		palmette(c, x(0), y(mb*1.1), turn(math.Pi/2), mb*0.2, ivory, navy, sky, gold)
	})
	shape(1.06, gold, 16)
	shape(1.03, ivory, 16)
	shape(0.99, navy, 16)
	q.each(func(x, y, turn func(float64) float64) {
		for k := range 5 {
			a := (float64(k) + 0.0) * math.Pi / 8
			sin, cos := math.Sincos(a)
			px, py := ma*0.76*cos, mb*0.76*sin
			if k%2 == 0 {
				palmette(c, x(px), y(py), turn(a), mb*0.17, ivory, rose, red, gold)
			} else {
				bloom(c, x(px), y(py), mb*0.1, 8, a, ivory, gold, red, navy)
			}
			a += math.Pi / 16
			sin, cos = math.Sincos(a)
			c.Petal(x(ma*0.66*cos), y(mb*0.66*sin), turn(a), mb*0.18, mb*0.06, leaf, 1)
		}
	})
	shape(0.58, gold, 12)
	shape(0.55, ivory, 12)
	shape(0.51, red, 12)
	bloom(c, hw, hh, mb*0.42, 12, 0, navy, sky, ivory, gold)
	bloom(c, hw, hh, mb*0.24, 8, 0.2, navy, rose, ivory, gold)

	knots(c, 2, 2, uint64(o.Seed), func(du, dv float64) float64 { return 2.4 * (0.5 - du*du - dv*dv) })
}

// kilim draws a flat weave of stepped lozenges in bands.
func kilim(c *Canvas, o *Options, w float64) {
	ground := RGB(o.Color("color", "#9c3b26"))
	dark, ivory, ochre, teal, clay := RGB(o.Color("border-color", "#26211f")), RGB("#ddcdaa"), RGB("#c08a35"), RGB("#3f6a68"), RGB("#b9684a")
	W, H := float64(c.W), float64(c.H)
	step := W / w * 0.0125
	cols, rows := math.Floor(W/step), math.Floor(H/step)
	r := o.Rand
	pick := []Vec{teal, ochre, ivory, clay}
	turn := r.N(4)
	// tri folds t into 0 up to half of the period and back.
	tri := func(t, period float64) float64 {
		t = math.Mod(math.Mod(t, period)+period, period)
		return min(t, period-t)
	}
	c.Each(func(i int, x, y float64) {
		// The shuttle never comes back quite level.
		y += 1.6 * (Noise(x/60, y/40, 0, 0, uint64(o.Seed)) - 0.5)
		cx, cy := math.Floor(x/step), math.Floor(y/step)
		ex, ey := min(cx, cols-1-cx), min(cy, rows-1-cy)
		col := ground
		switch {
		case ex < 2 || ey < 1:
			col = dark
		case ex < 3 || ey < 2:
			col = ochre
		case ex < 12:
			// End borders: hooked triangles.
			t := tri(cy-rows/2, 12)
			col = ivory
			if ex-3 < t+0.5 {
				col = pick[(int(math.Abs(math.Floor((cy-rows/2)/12+0.5)))+turn)%4]
				if col == ivory {
					col = dark
				}
			}
			if ex-3 < t-3 {
				col = dark
			}
		case ex < 13:
			col = dark
		case ey < 7:
			col = dark
			if t := math.Mod(cx-math.Floor(cols/2)+400, 8); t < 4 != (ey < 4) {
				col = ochre
			} else if ey == 2 || ey == 6 {
				col = clay
			}
		case ey < 8:
			col = ivory
		default:
			// The field: big lozenges with hooks and a stepped core.
			const p, q = 40.0, 36.0
			gx, gy := cx-math.Floor(cols/2)+0.5, cy-math.Floor(rows/2)+0.5
			d := tri(gx, p) + tri(gy, q)*p/q*0.5*1.1
			row := int(math.Floor((gx+p/2)/p)) + 100
			k := math.Floor(d / 1.0)
			own := pick[(row+turn)%4]
			next := pick[(row+turn+1)%4]
			switch {
			case k < 2:
				col = ochre
			case k < 5:
				col = dark
			case k < 8:
				col = next
			case k < 9:
				col = ivory
			case k < 14:
				col = own
				if math.Mod(gy+200, 4) < 2 && k > 11 {
					col = dark
				}
			case k < 15:
				col = dark
			case k < 16:
				col = ivory
			case k > 25:
				col = dark
				if k > 27 {
					col = teal
				}
			default:
				if tri(gx+p/2, p) < 1.2 && tri(gy, 6) < 1.5 || k == 21 && tri(gy, 4) < 1 {
					col = ivory
				}
			}
		}
		c.Color[i] = col
	})
	knots(c, 3, 2, uint64(o.Seed), func(du, dv float64) float64 { return 2.2*(0.5-dv*dv*2) + 0.7*math.Cos(du*2*math.Pi) })
}

// berber draws a thick cream pile with the wandering dark lozenges of a hand-knotted Beni Ourain.
func berber(c *Canvas, o *Options, w float64) {
	cream, dark := RGB(o.Color("color", "#ddd3c0")), RGB(o.Color("border-color", "#2f2926"))
	W, H := float64(c.W), float64(c.H)
	seed := uint64(o.Seed)
	n := max(2, math.Round(w/0.42))
	rows := max(2, math.Round(H/W*w/0.42))
	line := W / w * 0.009
	c.Each(func(i int, x, y float64) {
		c.Color[i] = cream
		wx, wy := x+W/w*0.05*(Fractal(x/W*6, y/W*6, 0, 0, 2, seed)-0.5), y+W/w*0.05*(Fractal(x/W*6, y/W*6, 0, 0, 2, seed+5)-0.5)
		a, b := wx/W*n+wy/H*rows, wx/W*n-wy/H*rows
		near := func(t float64) float64 { return math.Abs(t-math.Round(t)) * W / n / math.Sqrt2 }
		d := min(near(a), near(b))
		thickness := line * (0.75 + 0.7*Noise(x/40, y/40, 0, 0, seed+7))
		c.Over(i, dark, Clamp((thickness-d)/2+0.5, 0, 1)*0.94)
	})
	tuft := func(du, dv float64) float64 { return 5 * (0.5 - du*du - dv*dv) }
	knots(c, 5, 4, seed, tuft)
	c.Each(func(i int, x, y float64) {
		c.Height[i] += 9 * Fractal(x/13, y/13, 0, 0, 3, seed+9)
		c.Color[i] = Scale(c.Color[i], 0.72+0.5*Fractal(x/11, y/11, 0, 0, 3, seed+9))
	})
}

// braided builds a round rug of one braid of jute that winds outwards.
func braided(m *Model, o *Options, w, d float64) {
	const strand = 0.024
	turns := math.Max(4, math.Round(min(w, d)/2/strand))
	c := NewCanvas(1024, 1024, RGB("#a98a5c"), 0.95)
	jute := RGB(o.Color("color", "#b3925f"))
	accent := RGB(o.Color("border-color", "#5d4632"))
	seed := uint64(o.Seed)
	dark := map[int]bool{int(turns) - 2: true, int(turns) - 3: true, int(turns) / 2: true}
	c.Each(func(i int, x, y float64) {
		u, v := x/512-1, y/512-1
		a := math.Atan2(v, u)
		// The spiral moves out by one strand in each turn.
		rr := math.Hypot(u, v)*turns + a/(2*math.Pi) + 0.5
		ring := math.Floor(rr)
		f := rr - ring - 0.5
		along := (ring + 0.5) * a * 2.1
		// Three strands plait: each crosses the braid slantwise.
		plait := math.Abs(math.Sin(along + f*2.6*float64(1-2*(int(ring)%2))))
		body := math.Sqrt(max(0, 1-4*f*f))
		c.Height[i] = 7*body*(0.55+0.45*plait) + 1.2*Noise(x/1.7, y/1.7, 0, 0, seed)
		col := jute
		if dark[int(ring)] {
			col = accent
		}
		fibre := Noise(rr*9, along*2, 0, 0, seed+1)
		c.Color[i] = Scale(col, (0.42+0.5*body*(0.5+0.5*plait))*(0.8+0.5*fibre)*(0.9+0.3*Noise(ring*3.1, a*2, 0, 0, seed+2)))
	})
	mat := m.Mat("jute_cloth", "#ffffff", 0.95, 0).Paint(c.Base(), c.Normal(0.6), nil, false)
	mat.Roughness = 0.95
	thick := 0.011
	// Rings of the disc: down over the edge, which follows the outermost braid.
	const segs = 96
	s := &Shell{}
	edge := func(a float64) float64 {
		return 1 + 0.006*math.Sin(a*3+float64(seed)) + 0.004*(Noise(a*4+9, 0, 0, 0, seed+4)-0.5)
	}
	add := func(r, y float64, under bool) {
		for k := range segs + 1 {
			a := 2 * math.Pi * float64(k%segs) / segs
			sin, cos := math.Sincos(a)
			e := r * Mix(1, edge(a), Smooth(0.5, 1, r))
			lift := 0.0
			if r > 0.5 {
				lift = 0.004 * math.Max(0, math.Sin(a*2+1.3)) * Smooth(0.8, 1, r)
			}
			u, v := 0.5+0.5*r*cos, 0.5+0.5*r*sin
			if under {
				u = 1 - u
			}
			s.P = append(s.P, Vec{e * cos * w / 2, y + lift, e * sin * d / 2})
			s.UV = append(s.UV, [2]float64{u, v})
		}
	}
	type level struct {
		r, y  float64
		under bool
	}
	var levels []level
	for k := range 13 {
		levels = append(levels, level{0.97 * float64(k) / 12, thick, false})
	}
	levels = append(levels, level{0.985, thick * 0.9, false}, level{0.996, thick * 0.6, false}, level{1, thick * 0.35, false})
	n := len(levels)
	levels = append(levels, level{1, thick * 0.35, true}, level{0.985, 0, true}, level{0, 0, true})
	for _, l := range levels {
		add(l.r, l.y, l.under)
	}
	for i := range len(levels) - 1 {
		if i == n-1 {
			continue
		}
		for k := range segs {
			q := i*(segs+1) + k
			s.T = append(s.T, [3]int{q, q + segs + 2, q + segs + 1}, [3]int{q, q + 1, q + segs + 2})
		}
	}
	mat.Add(s)
}
