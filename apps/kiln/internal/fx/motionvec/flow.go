package motionvec

import (
	"image"
	"math"
)

// Flow tuning: pyramid levels down to minLevelSide pixels; Lucas-Kanade iterations per level over a (2*window+1)^2 window, with Tikhonov damping and at most maxStep pixels a step; and the regulariser's Gauss-Seidel passes, neighbour weight and the squared colour distance over which neighbours stop pulling on each other.
const (
	maxLevels    = 6
	minLevelSide = 12
	iterations   = 8
	window       = 2
	damping      = 0.01
	maxStep      = 1.0
	smoothPasses = 30
	smoothness   = 0.05
	colourSpread = 0.02
)

// plane is a frame's premultiplied RGBA as floats in [0, 1].
type plane struct {
	w, h int
	c    [4][]float64
}

func planeOf(img *image.RGBA, r image.Rectangle) *plane {
	p := &plane{w: r.Dx(), h: r.Dy()}
	for k := range p.c {
		p.c[k] = make([]float64, p.w*p.h)
	}
	for y := range p.h {
		for x := range p.w {
			off := img.PixOffset(r.Min.X+x, r.Min.Y+y)
			for k := range 4 {
				p.c[k][y*p.w+x] = float64(img.Pix[off+k]) / 255
			}
		}
	}
	return p
}

// half is p shrunk by two, each pixel the mean of the up to four it covers.
func (p *plane) half() *plane {
	q := &plane{w: (p.w + 1) / 2, h: (p.h + 1) / 2}
	for k := range q.c {
		q.c[k] = make([]float64, q.w*q.h)
	}
	for y := range q.h {
		for x := range q.w {
			for k := range 4 {
				s, n := 0.0, 0.0
				for dy := range 2 {
					for dx := range 2 {
						if sx, sy := 2*x+dx, 2*y+dy; sx < p.w && sy < p.h {
							s += p.c[k][sy*p.w+sx]
							n++
						}
					}
				}
				q.c[k][y*q.w+x] = s / n
			}
		}
	}
	return q
}

// sample is channel k of p at (x, y), pixel centres at whole numbers, bilinear and transparent outside the frame.
func (p *plane) sample(k int, x, y float64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	return p.bilinear(k, int(x0), int(y0), x-x0, y-y0)
}

// bilinear is channel k of p fx and fy of the way from pixel (x, y) to the next right and down, transparent outside the frame.
func (p *plane) bilinear(k, x, y int, fx, fy float64) float64 {
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= p.w || y >= p.h {
			return 0
		}
		return p.c[k][y*p.w+x]
	}
	return (at(x, y)*(1-fx)+at(x+1, y)*fx)*(1-fy) + (at(x, y+1)*(1-fx)+at(x+1, y+1)*fx)*fy
}

// boxSum sums src over the (2*window+1)^2 window around every pixel of a w x h grid, clipped to it.
func boxSum(src []float64, w, h int) []float64 {
	tmp := make([]float64, len(src))
	for y := range h {
		for x := range w {
			s := 0.0
			for i := max(0, x-window); i <= min(w-1, x+window); i++ {
				s += src[y*w+i]
			}
			tmp[y*w+x] = s
		}
	}
	out := make([]float64, len(src))
	for y := range h {
		for x := range w {
			s := 0.0
			for j := max(0, y-window); j <= min(h-1, y+window); j++ {
				s += tmp[j*w+x]
			}
			out[y*w+x] = s
		}
	}
	return out
}

// Flow estimates the motion of every pixel of frame a to frame b, both r-sized regions of their images, in pixels right and down. Over a pyramid of the premultiplied colour and alpha, coarse to fine, each level spreads the best-matching of neighbouring flows and no motion (PatchMatch propagation), refines it by Lucas-Kanade, and, on every level but the finest, regularises it: kept where the frame is textured, smooth across like colours elsewhere, so flat regions take the motion of their edges. The finest level is not regularised, so an edge does not pull on the motion of a flat region whose window matches exactly. Pixels transparent in both frames do not move. It is deterministic.
func Flow(a, b *image.RGBA, ra, rb image.Rectangle) *Field {
	pa, pb := []*plane{planeOf(a, ra)}, []*plane{planeOf(b, rb)}
	for len(pa) < maxLevels {
		top := pa[len(pa)-1]
		if min(top.w, top.h)/2 < minLevelSide {
			break
		}
		pa, pb = append(pa, top.half()), append(pb, pb[len(pb)-1].half())
	}
	var u, v []float64
	for l := len(pa) - 1; l >= 0; l-- {
		A, B := pa[l], pb[l]
		if u == nil {
			u, v = make([]float64, A.w*A.h), make([]float64, A.w*A.h)
		} else {
			u, v = upsample(u, pa[l+1].w, pa[l+1].h, A.w, A.h), upsample(v, pa[l+1].w, pa[l+1].h, A.w, A.h)
		}
		u, v = refine(A, B, u, v, l > 0)
	}
	f := NewField(ra.Dx(), ra.Dy())
	A, B := pa[0], pb[0]
	for i := range f.U {
		if A.c[3][i] == 0 && B.c[3][i] == 0 {
			continue
		}
		f.U[i], f.V[i] = float32(u[i]), float32(v[i])
	}
	return f
}

// refine improves the flow u, v of one pyramid level: propagation, Lucas-Kanade iterations, propagation again, then, on a coarse level, regularisation.
func refine(A, B *plane, u, v []float64, coarse bool) ([]float64, []float64) {
	w, h, n := A.w, A.h, A.w*A.h
	var gx, gy [4][]float64
	xx, xy, yy := make([]float64, n), make([]float64, n), make([]float64, n)
	for k := range 4 {
		gx[k], gy[k] = make([]float64, n), make([]float64, n)
		c := A.c[k]
		for y := range h {
			for x := range w {
				i := y*w + x
				x0, x1, y0, y1 := max(x-1, 0), min(x+1, w-1), max(y-1, 0), min(y+1, h-1)
				if x1 > x0 {
					gx[k][i] = (c[y*w+x1] - c[y*w+x0]) / float64(x1-x0)
				}
				if y1 > y0 {
					gy[k][i] = (c[y1*w+x] - c[y0*w+x]) / float64(y1-y0)
				}
				xx[i] += gx[k][i] * gx[k][i]
				xy[i] += gx[k][i] * gy[k][i]
				yy[i] += gy[k][i] * gy[k][i]
			}
		}
	}
	sxx, sxy, syy := boxSum(xx, w, h), boxSum(xy, w, h), boxSum(yy, w, h)
	propagate(A, B, u, v)
	// Each pixel's step comes from its own window moved by its own flow, so neighbours with other flows do not pull on it.
	for range iterations {
		nu, nv := make([]float64, n), make([]float64, n)
		for y := range h {
			for x := range w {
				i := y*w + x
				fx, fy := math.Floor(u[i]), math.Floor(v[i])
				ox, oy, ax, ay := int(fx), int(fy), u[i]-fx, v[i]-fy
				px, py := 0.0, 0.0
				for j := max(0, y-window); j <= min(h-1, y+window); j++ {
					for q := max(0, x-window); q <= min(w-1, x+window); q++ {
						jq := j*w + q
						for k := range 4 {
							it := B.bilinear(k, q+ox, j+oy, ax, ay) - A.c[k][jq]
							px += gx[k][jq] * it
							py += gy[k][jq] * it
						}
					}
				}
				a, b, d := sxx[i]+damping, sxy[i], syy[i]+damping
				det := a*d - b*b
				du := -(d*px - b*py) / det
				dv := -(a*py - b*px) / det
				nu[i] = u[i] + min(max(du, -maxStep), maxStep)
				nv[i] = v[i] + min(max(dv, -maxStep), maxStep)
			}
		}
		u, v = nu, nv
	}
	propagate(A, B, u, v)
	// Confidence is the window's smaller structure-tensor eigenvalue: high on corners and texture, zero on flat colour.
	conf := make([]float64, n)
	for i := range n {
		tr, det := sxx[i]+syy[i], sxx[i]*syy[i]-sxy[i]*sxy[i]
		conf[i] = tr/2 - math.Sqrt(max(tr*tr/4-det, 0)) + 1e-6
	}
	if !coarse {
		return u, v
	}
	return regularise(u, conf, A), regularise(v, conf, A)
}

// mismatch is how far the window around pixel (x, y) of A is from B moved by (u, v): the sum of squared differences over its pixels and channels.
func mismatch(A, B *plane, x, y int, u, v float64) float64 {
	fx, fy := math.Floor(u), math.Floor(v)
	ox, oy, ax, ay := int(fx), int(fy), u-fx, v-fy
	s := 0.0
	for j := max(0, y-window); j <= min(A.h-1, y+window); j++ {
		for q := max(0, x-window); q <= min(A.w-1, x+window); q++ {
			for k := range 4 {
				e := B.bilinear(k, q+ox, j+oy, ax, ay) - A.c[k][j*A.w+q]
				s += e * e
			}
		}
	}
	return s
}

// propagate gives each pixel, in place, whichever of its own flow, no motion and the flows of the neighbours just visited matches its window best, sweeping down and right and then back up and left, so a good match spreads across a region in two sweeps (PatchMatch's propagation step).
func propagate(A, B *plane, u, v []float64) {
	w, h := A.w, A.h
	try := func(x, y, nx, ny int, cost *float64) {
		i := y*w + x
		cu, cv := 0.0, 0.0
		if nx >= 0 && ny >= 0 && nx < w && ny < h {
			cu, cv = u[ny*w+nx], v[ny*w+nx]
		}
		if cu == u[i] && cv == v[i] {
			return
		}
		if c := mismatch(A, B, x, y, cu, cv); c < *cost {
			*cost, u[i], v[i] = c, cu, cv
		}
	}
	for y := range h {
		for x := range w {
			cost := mismatch(A, B, x, y, u[y*w+x], v[y*w+x])
			try(x, y, -1, -1, &cost)
			try(x, y, x-1, y, &cost)
			try(x, y, x, y-1, &cost)
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			cost := mismatch(A, B, x, y, u[y*w+x], v[y*w+x])
			try(x, y, -1, -1, &cost)
			try(x, y, x+1, y, &cost)
			try(x, y, x, y+1, &cost)
		}
	}
}

// regularise is the flow nearest the estimate f where the frame is confident of it and smooth across neighbours of like colour elsewhere: Gauss-Seidel sweeps of each pixel to the mean of its estimate, weighted by its confidence, and its four neighbours, weighted by smoothness and how close their colour in A is. Flat regions so take the motion of their edges without it leaking across colour edges into a part that moves differently.
func regularise(f, conf []float64, A *plane) []float64 {
	w, h := A.w, A.h
	// Neighbour weights, right and down of each pixel.
	right, down := make([]float64, len(f)), make([]float64, len(f))
	like := func(i, j int) float64 {
		d := 0.0
		for k := range 4 {
			e := A.c[k][j] - A.c[k][i]
			d += e * e
		}
		return smoothness * math.Exp(-d/colourSpread)
	}
	for y := range h {
		for x := range w {
			i := y*w + x
			if x+1 < w {
				right[i] = like(i, i+1)
			}
			if y+1 < h {
				down[i] = like(i, i+w)
			}
		}
	}
	out := append([]float64(nil), f...)
	for range smoothPasses {
		for y := range h {
			for x := range w {
				i := y*w + x
				s, ws := conf[i]*f[i], conf[i]
				if x > 0 {
					s, ws = s+right[i-1]*out[i-1], ws+right[i-1]
				}
				if x+1 < w {
					s, ws = s+right[i]*out[i+1], ws+right[i]
				}
				if y > 0 {
					s, ws = s+down[i-w]*out[i-w], ws+down[i-w]
				}
				if y+1 < h {
					s, ws = s+down[i]*out[i+w], ws+down[i]
				}
				if ws > 0 {
					out[i] = s / ws
				}
			}
		}
	}
	return out
}

// upsample doubles a coarse level's flow onto the next finer level of w x h pixels, bilinearly.
func upsample(f []float64, cw, ch, w, h int) []float64 {
	p := &plane{w: cw, h: ch}
	p.c[0] = f
	out := make([]float64, w*h)
	for y := range h {
		for x := range w {
			sx := min(max((float64(x)+0.5)/2-0.5, 0), float64(cw-1))
			sy := min(max((float64(y)+0.5)/2-0.5, 0), float64(ch-1))
			out[y*w+x] = 2 * p.sample(0, sx, sy)
		}
	}
	return out
}
