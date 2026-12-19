package strokes

import (
	"image"
	"math"
	"slices"
)

// canvas is premultiplied RGBA in [0, 1].
type canvas struct {
	w, h int
	pix  []float64
}

func newCanvas(w, h int) *canvas { return &canvas{w: w, h: h, pix: make([]float64, 4*w*h)} }

// over composites colour c (straight) at alpha a over pixel i.
func (cv *canvas) over(i int, c RGBA, a float64) {
	if a <= 0 {
		return
	}
	p := cv.pix[4*i : 4*i+4]
	k := 1 - a
	p[0] = c.R*a + p[0]*k
	p[1] = c.G*a + p[1]*k
	p[2] = c.B*a + p[2]*k
	p[3] = a + p[3]*k
}

// Render rasterises the frame at scale pixels per document pixel: every layer's strokes over each other with anti-aliased round-jointed variable-width lines and nonzero polygon fills, the layers blended in order over the background.
func (f *Frame) Render(scale float64) *image.RGBA {
	w := max(1, int(math.Round(float64(f.doc.Width)*scale)))
	h := max(1, int(math.Round(float64(f.doc.Height)*scale)))
	out := newCanvas(w, h)
	if f.doc.Background != "" {
		bg := mustColor(f.doc.Background, "")
		for i := range w * h {
			out.over(i, bg, bg.A)
		}
	}
	for _, l := range f.layers {
		lc := newCanvas(w, h)
		for i := range l.strokes {
			drawStroke(lc, &l.strokes[i], scale)
		}
		blendLayer(out, lc, l.blend, l.opacity)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, v := range out.pix {
		img.Pix[i] = uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
	}
	for i := 0; i < len(img.Pix); i += 4 {
		a := img.Pix[i+3]
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = min(img.Pix[i], a), min(img.Pix[i+1], a), min(img.Pix[i+2], a)
	}
	return img
}

func drawStroke(cv *canvas, e *estroke, scale float64) {
	if len(e.pts) == 0 {
		return
	}
	if e.filled && len(e.pts) >= 3 && e.fill.A > 0 {
		fillPolygon(cv, e.pts, scale, e.fill)
	}
	if e.line {
		drawLine(cv, e, scale)
	}
}

// drawLine draws the stroke as the union of tapered capsules between consecutive points (round joins), each pixel taking the colour and alpha of the segment that covers it most.
func drawLine(cv *canvas, e *estroke, scale float64) {
	n := len(e.pts)
	type pt struct{ x, y, r, a float64 }
	ps := make([]pt, n)
	cols := make([]RGBA, n)
	for i, p := range e.pts {
		ps[i] = pt{p.x * scale, p.y * scale, math.Max(0, e.thickness*p.pressure*scale/2), p.strength}
		c := e.color
		c = RGBA{lerp(c.R, p.vc.R, p.vc.A), lerp(c.G, p.vc.G, p.vc.A), lerp(c.B, p.vc.B, p.vc.A), c.A}
		cols[i] = c
	}
	segs := [][2]int{}
	for i := 1; i < n; i++ {
		segs = append(segs, [2]int{i - 1, i})
	}
	if e.cyclic && n > 2 {
		segs = append(segs, [2]int{n - 1, 0})
	}
	if len(segs) == 0 {
		segs = append(segs, [2]int{0, 0})
	}
	bx0, by0, bx1, by1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range ps {
		bx0, by0 = math.Min(bx0, p.x-p.r-1), math.Min(by0, p.y-p.r-1)
		bx1, by1 = math.Max(bx1, p.x+p.r+1), math.Max(by1, p.y+p.r+1)
	}
	ox, oy := max(0, int(math.Floor(bx0))), max(0, int(math.Floor(by0)))
	bw, bh := min(cv.w, int(math.Ceil(bx1))+1)-ox, min(cv.h, int(math.Ceil(by1))+1)-oy
	if bw <= 0 || bh <= 0 {
		return
	}
	best := make([]float64, bw*bh)
	bestCol := make([]RGBA, bw*bh)
	for si, sg := range segs {
		a, b := ps[sg[0]], ps[sg[1]]
		capA := e.flatCap && !e.cyclic && si == 0 && n > 1
		capB := e.flatCap && !e.cyclic && si == len(segs)-1 && n > 1
		dx, dy := b.x-a.x, b.y-a.y
		L := math.Hypot(dx, dy)
		ux, uy := 0.0, 0.0
		if L > 0 {
			ux, uy = dx/L, dy/L
		}
		rm := math.Max(a.r, b.r) + 1
		x0 := max(0, int(math.Floor(math.Min(a.x, b.x)-rm)))
		x1 := min(cv.w-1, int(math.Ceil(math.Max(a.x, b.x)+rm)))
		y0 := max(0, int(math.Floor(math.Min(a.y, b.y)-rm)))
		y1 := min(cv.h-1, int(math.Ceil(math.Max(a.y, b.y)+rm)))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				px, py := float64(x)+0.5, float64(y)+0.5
				sd := sdUnevenCapsule(px-a.x, py-a.y, dx, dy, a.r, b.r)
				if capA {
					sd = math.Max(sd, -((px-a.x)*ux + (py-a.y)*uy))
				}
				if capB {
					sd = math.Max(sd, (px-b.x)*ux+(py-b.y)*uy)
				}
				cov := 0.5 - sd
				if cov <= 0 {
					continue
				}
				t := 0.0
				if L > 0 {
					t = math.Max(0, math.Min(1, ((px-a.x)*ux+(py-a.y)*uy)/L))
				}
				// A line thinner than a pixel covers at most its width.
				cov = math.Min(math.Min(cov, 1), 2*lerp(a.r, b.r, t))
				c := lerpColor(cols[sg[0]], cols[sg[1]], t)
				alpha := cov * lerp(a.a, b.a, t) * c.A
				if i := (y-oy)*bw + x - ox; alpha > best[i] {
					best[i], bestCol[i] = alpha, c
				}
			}
		}
	}
	for y := range bh {
		for x := range bw {
			if a := best[y*bw+x]; a > 0 {
				cv.over((y+oy)*cv.w+x+ox, bestCol[y*bw+x], a)
			}
		}
	}
}

// sdUnevenCapsule is the signed distance from p (relative to a) to the union of the circles of radius ra at a and rb at a+d and the hull between them.
func sdUnevenCapsule(px, py, dx, dy, ra, rb float64) float64 {
	h := dx*dx + dy*dy
	b := ra - rb
	if h <= b*b {
		return math.Min(math.Hypot(px, py)-ra, math.Hypot(px-dx, py-dy)-rb)
	}
	qx := math.Abs(px*dy-py*dx) / h
	qy := (px*dx + py*dy) / h
	cx, cy := math.Sqrt(h-b*b), b
	k := cx*qy - cy*qx
	m := cx*qx + cy*qy
	nn := qx*qx + qy*qy
	switch {
	case k < 0:
		return math.Sqrt(h*nn) - ra
	case k > cx:
		return math.Sqrt(h*(nn+1-2*qy)) - rb
	}
	return m - ra
}

// fillPolygon fills the closed polygon through pts with the nonzero rule, four sub-scanlines a pixel row and exact horizontal coverage.
func fillPolygon(cv *canvas, pts []vpoint, scale float64, c RGBA) {
	const sub = 4
	n := len(pts)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		minY, maxY = math.Min(minY, p.y*scale), math.Max(maxY, p.y*scale)
	}
	y0, y1 := max(0, int(math.Floor(minY))), min(cv.h-1, int(math.Ceil(maxY)))
	cov := make([]float64, cv.w)
	type cross struct {
		x float64
		w int
	}
	var xs []cross
	for y := y0; y <= y1; y++ {
		clear(cov)
		touched := false
		for s := range sub {
			sy := float64(y) + (float64(s)+0.5)/sub
			xs = xs[:0]
			for i := range n {
				ax, ay := pts[i].x*scale, pts[i].y*scale
				bx, by := pts[(i+1)%n].x*scale, pts[(i+1)%n].y*scale
				if ay == by {
					continue
				}
				w := 1
				if ay > by {
					ax, ay, bx, by, w = bx, by, ax, ay, -1
				}
				if sy < ay || sy >= by {
					continue
				}
				xs = append(xs, cross{ax + (sy-ay)/(by-ay)*(bx-ax), w})
			}
			slices.SortFunc(xs, func(p, q cross) int {
				switch {
				case p.x < q.x:
					return -1
				case p.x > q.x:
					return 1
				}
				return p.w - q.w
			})
			wind := 0
			for i := 0; i+1 < len(xs); i++ {
				wind += xs[i].w
				if wind == 0 {
					continue
				}
				a, b := math.Max(0, xs[i].x), math.Min(float64(cv.w), xs[i+1].x)
				for x := int(math.Floor(a)); x < cv.w && float64(x) < b; x++ {
					o := math.Min(b, float64(x+1)) - math.Max(a, float64(x))
					if o > 0 {
						cov[x] += o / sub
						touched = true
					}
				}
			}
		}
		if !touched {
			continue
		}
		for x, v := range cov {
			if v > 0 {
				cv.over(y*cv.w+x, c, math.Min(1, v)*c.A)
			}
		}
	}
}

// blendLayer composites layer l over dst with Grease Pencil's blend modes, in premultiplied colour.
func blendLayer(dst, l *canvas, mode string, opacity float64) {
	for i := 0; i < len(l.pix); i += 4 {
		sa := l.pix[i+3] * opacity
		if sa <= 0 {
			continue
		}
		s := [3]float64{l.pix[i] * opacity, l.pix[i+1] * opacity, l.pix[i+2] * opacity}
		d := dst.pix[i : i+4]
		da := d[3]
		if mode == BlendRegular || da <= 0 {
			for c := range 3 {
				d[c] = s[c] + d[c]*(1-sa)
			}
			d[3] = sa + da*(1-sa)
			continue
		}
		for c := range 3 {
			cs, cb := s[c]/sa, d[c]/da
			var bm float64
			switch mode {
			case BlendAdd:
				bm = math.Min(1, cb+cs)
			case BlendSubtract:
				bm = math.Max(0, cb-cs)
			case BlendMultiply:
				bm = cb * cs
			case BlendDivide:
				bm = 1
				if cs > 0 {
					bm = math.Min(1, cb/cs)
				}
			case BlendHardLight:
				if cs <= 0.5 {
					bm = 2 * cb * cs
				} else {
					bm = 1 - 2*(1-cb)*(1-cs)
				}
			}
			d[c] = s[c]*(1-da) + d[c]*(1-sa) + sa*da*bm
		}
		d[3] = sa + da - sa*da
	}
}
