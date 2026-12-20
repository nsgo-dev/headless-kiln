package cropart

import (
	"image"
	"image/color"
	"math"
)

// Style is how frames are drawn.
type Style string

const (
	// StylePixel draws hard-edged pixel art at -size, with banded shading and a dark outline, enlarged by the scale without smoothing.
	StylePixel Style = "pixel"
	// StyleFlat draws antialiased shapes with smooth shading at the full frame size.
	StyleFlat Style = "flat"
)

// Styles are the drawing styles in the order the flag lists them.
var Styles = []Style{StylePixel, StyleFlat}

type rgb [3]float64

func hex(v uint32) rgb {
	return rgb{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}
}

func (c rgb) mul(k float64) rgb { return rgb{c[0] * k, c[1] * k, c[2] * k} }

func mix(a, b rgb, t float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func (c rgb) nrgba() color.NRGBA {
	return color.NRGBA{uint8(math.Round(clamp(c[0], 0, 1) * 255)), uint8(math.Round(clamp(c[1], 0, 1) * 255)), uint8(math.Round(clamp(c[2], 0, 1) * 255)), 255}
}

// brown is the colour withered plants fade toward.
var brown = hex(0x8a6a42)

// wither drains a colour toward a dry brown.
func wither(c rgb) rgb {
	g := 0.3*c[0] + 0.59*c[1] + 0.11*c[2]
	return mix(rgb{g, g, g}, brown, 0.6).mul(0.92)
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

type pt struct{ x, y float64 }

func (p pt) add(q pt) pt             { return pt{p.x + q.x, p.y + q.y} }
func (p pt) sub(q pt) pt             { return pt{p.x - q.x, p.y - q.y} }
func (p pt) scale(k float64) pt      { return pt{p.x * k, p.y * k} }
func (p pt) dot(q pt) float64        { return p.x*q.x + p.y*q.y }
func (p pt) lerp(q pt, t float64) pt { return p.add(q.sub(p).scale(t)) }

// polar is the point length away from p at angle a from straight up, positive to the right, in frame units with y down.
func polar(p pt, a, length float64) pt { return pt{p.x + math.Sin(a)*length, p.y - math.Cos(a)*length} }

// prim is one filled shape: dist returns the signed distance of a point to its edge in frame units, negative inside, and a shading factor around 1.
type prim struct {
	col      rgb
	min, max pt
	dist     func(p pt, minHalf float64) (float64, float64)
}

// ellipse is a rotated ellipse lit from the upper left.
func ellipse(c pt, rx, ry, rot float64, col rgb) prim {
	r := math.Max(rx, ry)
	cs, sn := math.Cos(rot), math.Sin(rot)
	return prim{col: col, min: pt{c.x - r, c.y - r}, max: pt{c.x + r, c.y + r}, dist: func(p pt, minHalf float64) (float64, float64) {
		d := p.sub(c)
		u, v := d.x*cs+d.y*sn, -d.x*sn+d.y*cs
		ex, ey := math.Max(rx, minHalf), math.Max(ry, minHalf)
		k := math.Hypot(u/ex, v/ey)
		light := 1 + 0.28*clamp(-(d.x/ex*0.6+d.y/ey*0.8), -1, 1)
		return (k - 1) * math.Min(ex, ey), light
	}}
}

// capsule is a stroke from a to b whose half-width runs from ra to rb, lit on its left.
func capsule(a, b pt, ra, rb float64, col rgb) prim {
	r := math.Max(ra, rb)
	ab := b.sub(a)
	l2 := math.Max(ab.dot(ab), 1e-12)
	return prim{col: col, min: pt{math.Min(a.x, b.x) - r, math.Min(a.y, b.y) - r}, max: pt{math.Max(a.x, b.x) + r, math.Max(a.y, b.y) + r}, dist: func(p pt, minHalf float64) (float64, float64) {
		t := clamp(p.sub(a).dot(ab)/l2, 0, 1)
		q := a.lerp(b, t)
		w := math.Max(ra+(rb-ra)*t, minHalf)
		side := ab.x*(p.y-a.y) - ab.y*(p.x-a.x)
		light := 1.0
		if side > 0 {
			light = 0.84
		}
		return math.Hypot(p.x-q.x, p.y-q.y) - w, light
	}}
}

// leaf is a pointed blade along the quadratic curve from base through ctrl to tip, width at its widest, one half lit and the other shaded.
func leaf(base, ctrl, tip pt, width float64, col rgb) prim {
	const n = 12
	var pts [n + 1]pt
	lo, hi := pt{math.Inf(1), math.Inf(1)}, pt{math.Inf(-1), math.Inf(-1)}
	for i := range pts {
		t := float64(i) / n
		p := base.lerp(ctrl, t).lerp(ctrl.lerp(tip, t), t)
		pts[i] = p
		lo, hi = pt{math.Min(lo.x, p.x), math.Min(lo.y, p.y)}, pt{math.Max(hi.x, p.x), math.Max(hi.y, p.y)}
	}
	return prim{col: col, min: pt{lo.x - width, lo.y - width}, max: pt{hi.x + width, hi.y + width}, dist: func(p pt, minHalf float64) (float64, float64) {
		best, bestT, side := math.Inf(1), 0.0, 0.0
		for i := range n {
			a, b := pts[i], pts[i+1]
			ab := b.sub(a)
			s := clamp(p.sub(a).dot(ab)/math.Max(ab.dot(ab), 1e-12), 0, 1)
			q := a.lerp(b, s)
			if d := math.Hypot(p.x-q.x, p.y-q.y); d < best {
				best, bestT, side = d, (float64(i)+s)/n, ab.x*(p.y-a.y)-ab.y*(p.x-a.x)
			}
		}
		hw := width * math.Max(4*bestT*(1-bestT), 0.2*(1-bestT))
		light := 1.12
		if side > 0 {
			light = 0.86
		}
		return best - math.Max(hw, minHalf), light
	}}
}

// band quantizes shading to three steps for pixel art.
func band(v float64) float64 {
	switch {
	case v < 0.93:
		return 0.82
	case v > 1.07:
		return 1.16
	}
	return 1
}

// rasterize draws prims in order into an n by n image: one hard sample a pixel with banded shading in pixel style, 4x4 antialiased samples with smooth shading in flat style.
func rasterize(prims []prim, n int, style Style) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	px := 1 / float64(n)
	minHalf := 0.0
	if style == StylePixel {
		minHalf = 0.55 * px
	}
	for y := range n {
		for x := range n {
			var acc [4]float64
			ss := 4
			if style == StylePixel {
				ss = 1
			}
			for sy := range ss {
				for sx := range ss {
					p := pt{(float64(x) + (float64(sx)+0.5)/float64(ss)) * px, (float64(y) + (float64(sy)+0.5)/float64(ss)) * px}
					col, hit := rgb{}, false
					for i := len(prims) - 1; i >= 0; i-- {
						pr := prims[i]
						if p.x < pr.min.x-px || p.y < pr.min.y-px || p.x > pr.max.x+px || p.y > pr.max.y+px {
							continue
						}
						if d, light := pr.dist(p, minHalf); d <= 0 {
							if style == StylePixel {
								light = band(light)
							}
							col, hit = pr.col.mul(light), true
							break
						}
					}
					if hit {
						acc[0], acc[1], acc[2], acc[3] = acc[0]+col[0], acc[1]+col[1], acc[2]+col[2], acc[3]+1
					}
				}
			}
			if acc[3] == 0 {
				continue
			}
			c := rgb{acc[0] / acc[3], acc[1] / acc[3], acc[2] / acc[3]}.nrgba()
			c.A = uint8(math.Round(acc[3] / float64(ss*ss) * 255))
			img.SetNRGBA(x, y, c)
		}
	}
	if style == StylePixel {
		outline(img)
	}
	return img
}

// outline gives every clear pixel beside an opaque one a dark rim in the colour of its darkest neighbour.
func outline(img *image.NRGBA) {
	n := img.Rect.Dx()
	src := image.NewNRGBA(img.Rect)
	copy(src.Pix, img.Pix)
	for y := range n {
		for x := range n {
			if src.NRGBAAt(x, y).A != 0 {
				continue
			}
			best, found := color.NRGBA{}, false
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				qx, qy := x+d[0], y+d[1]
				if qx < 0 || qy < 0 || qx >= n || qy >= n {
					continue
				}
				q := src.NRGBAAt(qx, qy)
				if q.A == 0 {
					continue
				}
				if !found || int(q.R)+int(q.G)+int(q.B) < int(best.R)+int(best.G)+int(best.B) {
					best, found = q, true
				}
			}
			if found {
				img.SetNRGBA(x, y, color.NRGBA{uint8(float64(best.R) * 0.42), uint8(float64(best.G) * 0.42), uint8(float64(best.B) * 0.42), 255})
			}
		}
	}
}

// enlarge scales img up k times without smoothing.
func enlarge(img *image.NRGBA, k int) *image.NRGBA {
	if k == 1 {
		return img
	}
	n := img.Rect.Dx()
	out := image.NewNRGBA(image.Rect(0, 0, n*k, n*k))
	for y := range n * k {
		for x := range n * k {
			out.SetNRGBA(x, y, img.NRGBAAt(x/k, y/k))
		}
	}
	return out
}
