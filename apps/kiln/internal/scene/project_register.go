package scene

import (
	"math"
)

// projectSimilarity maps a pixel of the model's view to the concept image: scaled by s and turned by theta about pivot, then moved by (tx, ty), all in image pixels.
type projectSimilarity struct {
	s, theta, tx, ty float64
	px, py           float64
}

func (r projectSimilarity) apply(x, y float64) (float64, float64) {
	sn, cs := math.Sincos(r.theta)
	dx, dy := x-r.px, y-r.py
	return r.px + r.s*(cs*dx-sn*dy) + r.tx, r.py + r.s*(sn*dx+cs*dy) + r.ty
}

// inverse maps an image pixel back to the model's view.
func (r projectSimilarity) inverse(x, y float64) (float64, float64) {
	sn, cs := math.Sincos(r.theta)
	dx, dy := (x-r.px-r.tx)/r.s, (y-r.py-r.ty)/r.s
	return r.px + cs*dx + sn*dy, r.py - sn*dx + cs*dy
}

// projectSilhouette is the parts' exact single-sampled silhouette in view c (before registration): the pixels whose centres a projected triangle covers.
func projectSilhouette(parts []projectPart, c *projectCam) []bool {
	w, h := c.w, c.h
	out := make([]bool, w*h)
	for _, pp := range parts {
		m := &pp.p.Mesh
		xs, ys := make([]float64, len(pp.pos)), make([]float64, len(pp.pos))
		for v, p := range pp.pos {
			d := sub3(p, c.pos)
			xs[v] = float64(w)/2 + dot3(d, c.right)/c.mpp
			ys[v] = float64(h)/2 - dot3(d, c.up)/c.mpp
		}
		for t := range projectTriCount(m) {
			var px, py [3]float64
			for k := range 3 {
				i := 3*t + k
				if len(m.Indices) > 0 {
					i = int(m.Indices[i])
				}
				px[k], py[k] = xs[i], ys[i]
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
			if math.Abs(area) < 1e-12 {
				continue
			}
			x0, x1 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0), min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), w-1)
			y0, y1 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0), min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), h-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					if _, in := atlasBary(px, py, area, x, y); in {
						out[y*w+x] = true
					}
				}
			}
		}
	}
	return out
}

// registerMask is a mask with its foreground count and centroid, at some downsampling of the view.
type registerMask struct {
	w, h   int
	bits   []bool
	count  int
	cx, cy float64
	fg     []int32 // foreground pixel indices, row by row
}

func newRegisterMask(bits []bool, w, h, f int) registerMask {
	if f > 1 {
		nw, nh := (w+f-1)/f, (h+f-1)/f
		nb := make([]bool, nw*nh)
		for by := range nh {
			for bx := range nw {
				n := 0
				for y := by * f; y < min(by*f+f, h); y++ {
					for x := bx * f; x < min(bx*f+f, w); x++ {
						if bits[y*w+x] {
							n++
						}
					}
				}
				nb[by*nw+bx] = 2*n >= f*f
			}
		}
		bits, w, h = nb, nw, nh
	}
	m := registerMask{w: w, h: h, bits: bits}
	for i, b := range bits {
		if b {
			m.count++
			m.cx += float64(i%w) + 0.5
			m.cy += float64(i/w) + 0.5
			m.fg = append(m.fg, int32(i))
		}
	}
	if m.count > 0 {
		m.cx /= float64(m.count)
		m.cy /= float64(m.count)
	}
	return m
}

// registerIoU is the IoU of the model mask, moved by r into the image, with the image mask, both at one downsampling f; r is in full-resolution pixels.
func registerIoU(model, img registerMask, r projectSimilarity, f float64) float64 {
	if model.count == 0 || img.count == 0 {
		return 0
	}
	inter := 0
	for _, i := range img.fg {
		x, y := (float64(int(i)%img.w)+0.5)*f, (float64(int(i)/img.w)+0.5)*f
		mx, my := r.inverse(x, y)
		ix, iy := int(math.Floor(mx/f)), int(math.Floor(my/f))
		if ix >= 0 && iy >= 0 && ix < model.w && iy < model.h && model.bits[iy*model.w+ix] {
			inter++
		}
	}
	union := r.s*r.s*float64(model.count) + float64(img.count) - float64(inter)
	return float64(inter) / union
}

// registerView fits the model's silhouette model to the image's subject mask (both w x h) with the similarity opts allows, maximising their IoU: it starts from the centroids and, for a similarity, the scale of the areas, then pattern-searches every parameter within its bounds on masks at most 256 pixels a side, halving the steps when no move helps, and finishes at full resolution. It returns the similarity and the IoU before and after, at full resolution. Every step is in a fixed order, so the fit depends only on its inputs.
func registerView(model, imgMask []bool, w, h int, opts ProjectOptions) (projectSimilarity, float64, float64) {
	full := [2]registerMask{newRegisterMask(model, w, h, 1), newRegisterMask(imgMask, w, h, 1)}
	id := projectSimilarity{s: 1, px: full[0].cx, py: full[0].cy}
	before := registerIoU(full[0], full[1], id, 1)
	if opts.Register == ProjectRegisterNone || full[0].count == 0 {
		return id, round4Topo(before), round4Topo(before)
	}
	sLo, sHi := 1/(1+opts.MaxScale), 1+opts.MaxScale
	rotMax := opts.MaxRotate * math.Pi / 180
	tMax := 0.2 * float64(max(w, h))
	similar := opts.Register == ProjectRegisterSimilarity
	start := id
	start.tx, start.ty = full[1].cx-full[0].cx, full[1].cy-full[0].cy
	if similar {
		start.s = clampF64(math.Sqrt(float64(full[1].count)/float64(full[0].count)), sLo, sHi)
	}
	start.tx, start.ty = clampF64(start.tx, -tMax, tMax), clampF64(start.ty, -tMax, tMax)
	cur := id
	if registerIoU(full[0], full[1], start, 1) > before {
		cur = start
	}
	search := func(a, b registerMask, f float64, r projectSimilarity, steps [4]float64, minT float64) projectSimilarity {
		score := registerIoU(a, b, r, f)
		for iter := 0; iter < 400 && steps[2] >= minT; iter++ {
			best, bestScore := r, score
			for p := range 4 {
				if !similar && p < 2 {
					continue
				}
				for _, sgn := range [2]float64{1, -1} {
					c := r
					switch p {
					case 0:
						c.s = clampF64(c.s*(1+sgn*steps[0]), sLo, sHi)
					case 1:
						c.theta = clampF64(c.theta+sgn*steps[1], -rotMax, rotMax)
					case 2:
						c.tx = clampF64(c.tx+sgn*steps[2], -tMax, tMax)
					case 3:
						c.ty = clampF64(c.ty+sgn*steps[3], -tMax, tMax)
					}
					if c == r {
						continue
					}
					if sc := registerIoU(a, b, c, f); sc > bestScore+1e-12 {
						best, bestScore = c, sc
					}
				}
			}
			if bestScore > score {
				r, score = best, bestScore
				continue
			}
			for k := range steps {
				steps[k] /= 2
			}
		}
		return r
	}
	f := max(1, (max(w, h)+255)/256)
	ff := float64(f)
	coarse := [2]registerMask{newRegisterMask(model, w, h, f), newRegisterMask(imgMask, w, h, f)}
	cur = search(coarse[0], coarse[1], ff, cur, [4]float64{0.04, 2 * math.Pi / 180, 4 * ff, 4 * ff}, 0.25*ff)
	cur = search(full[0], full[1], 1, cur, [4]float64{0.005, 0.25 * math.Pi / 180, 1, 1}, 0.25)
	after := registerIoU(full[0], full[1], cur, 1)
	if after < before {
		cur, after = id, before
	}
	return cur, round4Topo(before), round4Topo(after)
}
