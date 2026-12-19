package sceneproject

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// projectSimilarity maps a pixel of the model's view to the concept image: scaled by s and turned by theta about pivot, then moved by (tx, ty), all in image pixels.
type projectSimilarity struct {
	s, theta, tx, ty float64
	px, py           float64
}

func (r projectSimilarity) Apply(x, y float64) (float64, float64) {
	sn, cs := math.Sincos(r.theta)
	dx, dy := x-r.px, y-r.py
	return r.px + r.s*(cs*dx-sn*dy) + r.tx, r.py + r.s*(sn*dx+cs*dy) + r.ty
}

// inverse maps an image pixel back to the model's view.
func (r projectSimilarity) Inverse(x, y float64) (float64, float64) {
	sn, cs := math.Sincos(r.theta)
	dx, dy := (x-r.px-r.tx)/r.s, (y-r.py-r.ty)/r.s
	return r.px + cs*dx + sn*dy, r.py - sn*dx + cs*dy
}

// projectSilhouette is the parts' exact single-sampled silhouette in view c (before registration): the pixels whose centres a projected triangle covers.
func projectSilhouette(parts []ProjectPart, c *ProjectCam) []bool {
	w, h := c.w, c.h
	out := make([]bool, w*h)
	for _, pp := range parts {
		m := &pp.P.Mesh
		xs, ys := make([]float64, len(pp.Pos)), make([]float64, len(pp.Pos))
		for v, p := range pp.Pos {
			d := scenecore3.Sub3(p, c.pos)
			xs[v] = float64(w)/2 + scenecore3.Dot3(d, c.right)/c.mpp
			ys[v] = float64(h)/2 - scenecore3.Dot3(d, c.up)/c.mpp
		}
		for t := range ProjectTriCount(m) {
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
					if _, in := scenesculpt.AtlasBary(px, py, area, x, y); in {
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
		mx, my := r.Inverse(x, y)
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
		return id, scenecore3.Round4Topo(before), scenecore3.Round4Topo(before)
	}
	sLo, sHi := 1/(1+opts.MaxScale), 1+opts.MaxScale
	rotMax := opts.MaxRotate * math.Pi / 180
	tMax := 0.2 * float64(max(w, h))
	similar := opts.Register == ProjectRegisterSimilarity
	start := id
	start.tx, start.ty = full[1].cx-full[0].cx, full[1].cy-full[0].cy
	if similar {
		start.s = scenesculpt.ClampF64(math.Sqrt(float64(full[1].count)/float64(full[0].count)), sLo, sHi)
	}
	start.tx, start.ty = scenesculpt.ClampF64(start.tx, -tMax, tMax), scenesculpt.ClampF64(start.ty, -tMax, tMax)
	cur := id
	if registerIoU(full[0], full[1], start, 1) > before {
		cur = start
	}
	bound := func(c projectSimilarity) projectSimilarity {
		c.s = scenesculpt.ClampF64(c.s, sLo, sHi)
		c.theta = scenesculpt.ClampF64(c.theta, -rotMax, rotMax)
		c.tx, c.ty = scenesculpt.ClampF64(c.tx, -tMax, tMax), scenesculpt.ClampF64(c.ty, -tMax, tMax)
		return c
	}
	f := max(1, (max(w, h)+255)/256)
	ff := float64(f)
	coarse := [2]registerMask{newRegisterMask(model, w, h, f), newRegisterMask(imgMask, w, h, f)}
	cur = registerSearch(coarse[0], coarse[1], ff, cur, [4]float64{0.04, 2 * math.Pi / 180, 4 * ff, 4 * ff}, 0.25*ff, similar, bound)
	cur = registerSearch(full[0], full[1], 1, cur, [4]float64{0.005, 0.25 * math.Pi / 180, 1, 1}, 0.25, similar, bound)
	after := registerIoU(full[0], full[1], cur, 1)
	if after < before {
		cur, after = id, before
	}
	return cur, scenecore3.Round4Topo(before), scenecore3.Round4Topo(after)
}

// registerSearch pattern-searches r to maximise the IoU of masks a and b at downsampling f: each step tries every parameter (only the offsets unless similar) up and down by its step, kept within bounds by bound, moving to the best that helps, and halves the steps when none does, until the offset step falls under minT.
func registerSearch(a, b registerMask, f float64, r projectSimilarity, steps [4]float64, minT float64, similar bool, bound func(projectSimilarity) projectSimilarity) projectSimilarity {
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
					c.s *= 1 + sgn*steps[0]
				case 1:
					c.theta += sgn * steps[1]
				case 2:
					c.tx += sgn * steps[2]
				case 3:
					c.ty += sgn * steps[3]
				}
				if c = bound(c); c == r {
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

// registerRefine fits one part of a registered view: it moves r, the whole view's similarity, to maximise the IoU of the part's silhouette model with its pixels imgMask (both w x h), within a scale factor of 1 +- maxScale, a turn of maxRotate radians and an offset of maxShift pixels of r. It returns r unchanged when either mask is empty or nothing helps, with the IoU before and after.
func registerRefine(model, imgMask []bool, w, h int, r projectSimilarity, maxScale, maxRotate, maxShift float64) (projectSimilarity, float64, float64) {
	a, b := newRegisterMask(model, w, h, 1), newRegisterMask(imgMask, w, h, 1)
	before := registerIoU(a, b, r, 1)
	if a.count == 0 || b.count == 0 {
		return r, scenecore3.Round4Topo(before), scenecore3.Round4Topo(before)
	}
	s0, th0, tx0, ty0 := r.s, r.theta, r.tx, r.ty
	bound := func(c projectSimilarity) projectSimilarity {
		c.s = scenesculpt.ClampF64(c.s, s0/(1+maxScale), s0*(1+maxScale))
		c.theta = scenesculpt.ClampF64(c.theta, th0-maxRotate, th0+maxRotate)
		c.tx, c.ty = scenesculpt.ClampF64(c.tx, tx0-maxShift, tx0+maxShift), scenesculpt.ClampF64(c.ty, ty0-maxShift, ty0+maxShift)
		return c
	}
	f := max(1, (max(w, h)+255)/256)
	ff := float64(f)
	ca, cb := newRegisterMask(model, w, h, f), newRegisterMask(imgMask, w, h, f)
	cur := registerSearch(ca, cb, ff, r, [4]float64{0.02, math.Pi / 180, 2 * ff, 2 * ff}, 0.25*ff, true, bound)
	cur = registerSearch(a, b, 1, cur, [4]float64{0.004, 0.2 * math.Pi / 180, 1, 1}, 0.25, true, bound)
	after := registerIoU(a, b, cur, 1)
	if after <= before {
		return r, scenecore3.Round4Topo(before), scenecore3.Round4Topo(before)
	}
	return cur, scenecore3.Round4Topo(before), scenecore3.Round4Topo(after)
}
