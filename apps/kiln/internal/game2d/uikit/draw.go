package uikit

import (
	"image"
	"math"
)

// rgba is a straight-alpha sRGB colour, each channel from 0 to 1.
type rgba struct{ r, g, b, a float64 }

func hexColor(v uint32) rgba {
	return rgba{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, 1}
}

func (c rgba) mix(o rgba, t float64) rgba {
	return rgba{c.r + (o.r-c.r)*t, c.g + (o.g-c.g)*t, c.b + (o.b-c.b)*t, c.a + (o.a-c.a)*t}
}

// lighten and darken move the colour toward white or black, keeping its alpha.
func (c rgba) lighten(t float64) rgba { return c.mix(rgba{1, 1, 1, c.a}, t) }
func (c rgba) darken(t float64) rgba  { return c.mix(rgba{0, 0, 0, c.a}, t) }

func (c rgba) withAlpha(a float64) rgba { c.a = a; return c }

// desaturate moves the colour toward its own luma by t.
func (c rgba) desaturate(t float64) rgba {
	y := 0.299*c.r + 0.587*c.g + 0.114*c.b
	return c.mix(rgba{y, y, y, c.a}, t)
}

// luminance is the WCAG relative luminance of the colour's RGB.
func (c rgba) luminance() float64 {
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

// contrast is the WCAG contrast ratio of two opaque colours.
func contrast(a, b rgba) float64 {
	la, lb := a.luminance(), b.luminance()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// readableOn picks whichever of light and dark contrasts more with bg.
func readableOn(bg, light, dark rgba) rgba {
	if contrast(bg, light) >= contrast(bg, dark) {
		return light
	}
	return dark
}

// premul accumulates layers composited over each other, premultiplied.
type premul struct{ r, g, b, a float64 }

// over composites c with coverage cov over the accumulated layers.
func (p *premul) over(c rgba, cov float64) {
	a := c.a * clamp01(cov)
	if a <= 0 {
		return
	}
	p.r = c.r*a + p.r*(1-a)
	p.g = c.g*a + p.g*(1-a)
	p.b = c.b*a + p.b*(1-a)
	p.a = a + p.a*(1-a)
}

// overPremul composites another accumulation over this one.
func (p *premul) overPremul(o premul) {
	p.r = o.r + p.r*(1-o.a)
	p.g = o.g + p.g*(1-o.a)
	p.b = o.b + p.b*(1-o.a)
	p.a = o.a + p.a*(1-o.a)
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// fall is 1 at d <= 0 and eases to 0 at d >= width: the compact falloff of an effect that hugs an edge, so it is gone, exactly, a set distance in.
func fall(d, width float64) float64 {
	if width <= 0 {
		return 0
	}
	return 1 - smoothstep(0, width, d)
}

// cov is the coverage of a pixel px units wide whose centre is d units outside a shape (inside when negative).
func cov(d, px float64) float64 { return clamp01(0.5 - d/px) }

// band is the coverage of the region from a to b units inside a shape (a < b), d being the signed distance.
func band(d, a, b, px float64) float64 { return max(0, cov(d+a, px)-cov(d+b, px)) }

// shape is a rectangle with per-corner radii or chamfers (top left, top right, bottom right, bottom left), in units.
type shape struct {
	x0, y0, x1, y1 float64
	radius         [4]float64
	chamfer        [4]float64
}

func (s shape) offset(dx, dy float64) shape {
	s.x0 += dx
	s.x1 += dx
	s.y0 += dy
	s.y1 += dy
	return s
}

// sd is the signed distance from (x, y) to the shape's outline, negative inside. Rounded corners are exact; chamfers intersect the box with a half-plane per corner, exact near the outline, where it is read.
func (s shape) sd(x, y float64) float64 {
	cx, cy := (s.x0+s.x1)/2, (s.y0+s.y1)/2
	hx, hy := (s.x1-s.x0)/2, (s.y1-s.y0)/2
	corner := 0 // top left
	switch {
	case x >= cx && y < cy:
		corner = 1
	case x >= cx && y >= cy:
		corner = 2
	case x < cx && y >= cy:
		corner = 3
	}
	r := min(s.radius[corner], hx, hy)
	qx := math.Abs(x-cx) - hx + r
	qy := math.Abs(y-cy) - hy + r
	d := min(max(qx, qy), 0) + math.Hypot(max(qx, 0), max(qy, 0)) - r
	if c := min(s.chamfer[corner], hx, hy); c > 0 {
		// Distance to the cut through the points c from the corner along both edges.
		var u, v float64
		switch corner {
		case 0:
			u, v = x-s.x0, y-s.y0
		case 1:
			u, v = s.x1-x, y-s.y0
		case 2:
			u, v = s.x1-x, s.y1-y
		default:
			u, v = x-s.x0, s.y1-y
		}
		d = max(d, (c-u-v)/math.Sqrt2)
	}
	return d
}

// normal is the outward unit normal of the shape's distance field at (x, y), by central differences.
func (s shape) normal(x, y float64) (float64, float64) {
	const e = 1.0 / 64
	nx := s.sd(x+e, y) - s.sd(x-e, y)
	ny := s.sd(x, y+e) - s.sd(x, y-e)
	l := math.Hypot(nx, ny)
	if l == 0 {
		return 0, -1
	}
	return nx / l, ny / l
}

// lightDir is the outward direction that faces the light: up and a little left.
var lightDir = [2]float64{-0.447, -0.894}

// capsule is the signed distance from (x, y) to a segment of half-width w.
func capsule(x, y, ax, ay, bx, by, w float64) float64 {
	px, py := x-ax, y-ay
	vx, vy := bx-ax, by-ay
	h := clamp01((px*vx + py*vy) / (vx*vx + vy*vy))
	return math.Hypot(px-vx*h, py-vy*h) - w
}

// render evaluates f at the centre of every pixel of a w x h unit sprite at scale, f taking unit coordinates and the pixel's size in units.
func render(w, h, scale int, f func(x, y, px float64) premul) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w*scale, h*scale))
	px := 1 / float64(scale)
	for j := range h * scale {
		for i := range w * scale {
			p := f((float64(i)+0.5)*px, (float64(j)+0.5)*px, px)
			o := img.PixOffset(i, j)
			if p.a <= 0 {
				continue
			}
			a := clamp01(p.a)
			img.Pix[o] = to8(p.r / a)
			img.Pix[o+1] = to8(p.g / a)
			img.Pix[o+2] = to8(p.b / a)
			img.Pix[o+3] = to8(a)
		}
	}
	return img
}

func to8(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }
