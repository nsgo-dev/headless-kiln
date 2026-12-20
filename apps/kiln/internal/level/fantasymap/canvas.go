package fantasymap

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
)

type rgb [3]float64

func mix(a, b rgb, t float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func rgb8(c [3]uint8) rgb { return rgb{float64(c[0]) / 255, float64(c[1]) / 255, float64(c[2]) / 255} }

// canvas is an RGB image in [0, 1] that shapes are composited onto.
type canvas struct {
	w, h  int
	pix   []float64
	r     vector.Rasterizer
	alpha *image.Alpha
}

func newCanvas(w, h int) *canvas { return &canvas{w: w, h: h, pix: make([]float64, 3*w*h)} }

func (c *canvas) set(x, y int, col rgb) {
	i := 3 * (y*c.w + x)
	c.pix[i], c.pix[i+1], c.pix[i+2] = col[0], col[1], col[2]
}

func (c *canvas) blend(x, y int, col rgb, a float64) {
	if a <= 0 || x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	a = math.Min(a, 1)
	i := 3 * (y*c.w + x)
	for k := range 3 {
		c.pix[i+k] += (col[k] - c.pix[i+k]) * a
	}
}

func (c *canvas) image() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	for i := 0; i < c.w*c.h; i++ {
		for k := range 3 {
			img.Pix[4*i+k] = uint8(math.Round(clamp01(c.pix[3*i+k]) * 255))
		}
		img.Pix[4*i+3] = 255
	}
	return img
}

// poly is a closed polygon in pixel coordinates.
type poly [][2]float64

// coverage rasterizes polys with anti-aliasing and calls f with every covered pixel and its coverage. Overlapping polygons of the same winding merge.
func (c *canvas) coverage(polys []poly, f func(x, y int, a float64)) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range polys {
		for _, v := range p {
			x0, y0 = math.Min(x0, v[0]), math.Min(y0, v[1])
			x1, y1 = math.Max(x1, v[0]), math.Max(y1, v[1])
		}
	}
	bx0, by0 := max(int(math.Floor(x0)), 0), max(int(math.Floor(y0)), 0)
	bx1, by1 := min(int(math.Ceil(x1))+1, c.w), min(int(math.Ceil(y1))+1, c.h)
	if bx1 <= bx0 || by1 <= by0 {
		return
	}
	bw, bh := bx1-bx0, by1-by0
	c.r.Reset(bw, bh)
	for _, p := range polys {
		if len(p) < 3 {
			continue
		}
		c.r.MoveTo(float32(p[0][0]-float64(bx0)), float32(p[0][1]-float64(by0)))
		for _, v := range p[1:] {
			c.r.LineTo(float32(v[0]-float64(bx0)), float32(v[1]-float64(by0)))
		}
		c.r.ClosePath()
	}
	if c.alpha == nil || c.alpha.Rect.Dx()*c.alpha.Rect.Dy() < bw*bh {
		c.alpha = image.NewAlpha(image.Rect(0, 0, bw, bh))
	}
	a := &image.Alpha{Pix: c.alpha.Pix[:bw*bh], Stride: bw, Rect: image.Rect(0, 0, bw, bh)}
	clear(a.Pix)
	c.r.Draw(a, a.Rect, image.Opaque, image.Point{})
	for y := range bh {
		for x := range bw {
			if v := a.Pix[y*bw+x]; v > 0 {
				f(bx0+x, by0+y, float64(v)/255)
			}
		}
	}
}

// fill composites polys in col at opacity alpha, scaled by clip at each pixel when clip is set.
func (c *canvas) fill(polys []poly, col rgb, alpha float64, clip func(x, y int) float64) {
	c.coverage(polys, func(x, y int, a float64) {
		if clip != nil {
			a *= clip(x, y)
		}
		c.blend(x, y, col, a*alpha)
	})
}

// circle is a polygon approximating a circle, wound like the stroke quads so the two merge.
func circle(cx, cy, r float64) poly {
	n := max(8, min(64, int(r*5)))
	p := make(poly, n)
	for k := range n {
		t := -2 * math.Pi * float64(k) / float64(n)
		p[k] = [2]float64{cx + r*math.Cos(t), cy + r*math.Sin(t)}
	}
	return p
}

// stroke outlines a polyline whose half-width at each point is r(i), with round joins and caps.
func stroke(pts [][2]float64, r func(i int) float64) []poly {
	var out []poly
	for i := range pts {
		if r(i) > 0.05 {
			out = append(out, circle(pts[i][0], pts[i][1], r(i)))
		}
		if i == 0 {
			continue
		}
		a, b := pts[i-1], pts[i]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l < 1e-9 {
			continue
		}
		nx, ny := -dy/l, dx/l
		ra, rb := r(i-1), r(i)
		out = append(out, poly{{a[0] + nx*ra, a[1] + ny*ra}, {b[0] + nx*rb, b[1] + ny*rb}, {b[0] - nx*rb, b[1] - ny*rb}, {a[0] - nx*ra, a[1] - ny*ra}})
	}
	return out
}

func strokeW(pts [][2]float64, w float64) []poly {
	return stroke(pts, func(int) float64 { return w / 2 })
}

// chaikin smooths an open polyline by corner cutting, keeping its ends.
func chaikin(pts [][2]float64, iters int) [][2]float64 {
	for range iters {
		if len(pts) < 3 {
			return pts
		}
		out := make([][2]float64, 0, 2*len(pts))
		out = append(out, pts[0])
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			out = append(out, [2]float64{0.75*a[0] + 0.25*b[0], 0.75*a[1] + 0.25*b[1]}, [2]float64{0.25*a[0] + 0.75*b[0], 0.25*a[1] + 0.75*b[1]})
		}
		out = append(out, pts[len(pts)-1])
		pts = out
	}
	return pts
}

// dashes cuts a polyline into pieces on long, off apart along its length, the first starting phase into the pattern.
func dashes(pts [][2]float64, on, off, phase float64) [][][2]float64 {
	if len(pts) < 2 || on <= 0 {
		return nil
	}
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
	}
	total := cum[len(cum)-1]
	at := func(s float64, seg int) [2]float64 {
		l := cum[seg+1] - cum[seg]
		t := 0.0
		if l > 0 {
			t = (s - cum[seg]) / l
		}
		a, b := pts[seg], pts[seg+1]
		return [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
	}
	var out [][][2]float64
	seg := 0
	for k := 0; ; k++ {
		s0 := -phase + float64(k)*(on+off)
		s1 := s0 + on
		if s0 >= total {
			break
		}
		s0, s1 = math.Max(s0, 0), math.Min(s1, total)
		if s1 <= s0 {
			continue
		}
		for seg < len(pts)-2 && cum[seg+1] <= s0 {
			seg++
		}
		dash := [][2]float64{at(s0, seg)}
		j := seg
		for j < len(pts)-2 && cum[j+1] < s1 {
			dash = append(dash, pts[j+1])
			j++
		}
		dash = append(dash, at(s1, j))
		out = append(out, dash)
	}
	return out
}

func toNRGBA(c rgb, a float64) color.NRGBA {
	return color.NRGBA{uint8(math.Round(clamp01(c[0]) * 255)), uint8(math.Round(clamp01(c[1]) * 255)), uint8(math.Round(clamp01(c[2]) * 255)), uint8(math.Round(clamp01(a) * 255))}
}
