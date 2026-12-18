package fontatlas

import (
	"image"
	"math"

	"golang.org/x/image/vector"
)

// cell places a glyph on the pixel grid: its box spans pixels [left, left+w) x [bottom, bottom+h) on a grid of scale pixels per em with the origin on the baseline at the pen position, Y up.
type cell struct {
	left, bottom int
	w, h         int
	scale        float64
}

// center is the em-space centre of pixel (i, j), j counted from the bottom row.
func (c cell) center(i, j int) vec {
	return vec{(float64(c.left+i) + 0.5) / c.scale, (float64(c.bottom+j) + 0.5) / c.scale}
}

// field holds a cell's distances normalised so that 0.5 lies on the outline and a change of 1 spans pxRange pixels, larger inside; channels has 1 (sdf), 3 (msdf) or 4 (mtsdf, true SDF last) values per pixel, rows from the top.
type field struct {
	w, h, channels int
	v              []float64
}

func (f *field) at(i, row int) []float64 {
	o := (row*f.w + i) * f.channels
	return f.v[o : o+f.channels]
}

// sdfField computes the true signed distance field.
func sdfField(s *shape, c cell, pxRange float64) *field {
	f := &field{w: c.w, h: c.h, channels: 1, v: make([]float64, c.w*c.h)}
	norm := c.scale / pxRange
	fill := newFiller(s)
	var row []crossing
	for j := range c.h {
		r := c.h - 1 - j
		row = fill.row(c.center(0, j).y, row)
		for i := range c.w {
			p := c.center(i, j)
			best := farDist
			for ci := range s.contours {
				for ei := range s.contours[ci].edges {
					if d, _ := s.contours[ci].edges[ei].signedDistance(p); d.less(best) {
						best = d
					}
				}
			}
			v := 0.5 + best.dist*norm
			// Correct the sign against the fill test, which holds where contours overlap or wind inconsistently.
			if (v > 0.5) != filledAt(row, p.x) && v != 0.5 {
				v = 1 - v
			}
			f.v[r*c.w+i] = v
		}
	}
	return f
}

// msdfField computes the multi-channel field: per channel, the pseudo-distance to the nearest edge of that channel's colour; with withTrue it also stores the true SDF as a fourth channel.
func msdfField(s *shape, c cell, pxRange float64, withTrue bool) *field {
	ch := 3
	if withTrue {
		ch = 4
	}
	f := &field{w: c.w, h: c.h, channels: ch, v: make([]float64, c.w*c.h*ch)}
	norm := c.scale / pxRange
	fill := newFiller(s)
	var row []crossing
	type channelMin struct {
		d     signedDist
		e     *edge
		param float64
	}
	// trueV is the true SDF of each texel; flipped marks texels where the fill test overruled its sign, where the outline overlaps itself and the exact distance cannot be trusted.
	trueV := make([]float64, c.w*c.h)
	flipped := make([]bool, c.w*c.h)
	for j := range c.h {
		r := c.h - 1 - j
		row = fill.row(c.center(0, j).y, row)
		for i := range c.w {
			p := c.center(i, j)
			var mins [3]channelMin
			for k := range mins {
				mins[k].d = farDist
			}
			trueMin := farDist
			for ci := range s.contours {
				for ei := range s.contours[ci].edges {
					e := &s.contours[ci].edges[ei]
					d, param := e.signedDistance(p)
					if d.less(trueMin) {
						trueMin = d
					}
					for k := range mins {
						if e.color&(1<<k) != 0 && d.less(mins[k].d) {
							mins[k] = channelMin{d, e, param}
						}
					}
				}
			}
			px := f.at(i, r)
			for k := range mins {
				if mins[k].e != nil {
					mins[k].e.toPseudo(&mins[k].d, p, mins[k].param)
				}
				px[k] = 0.5 + mins[k].d.dist*norm
			}
			// Sign correction as in msdfgen's distanceSignCorrection: when the median disagrees with the fill test, every channel flips.
			filled := filledAt(row, p.x)
			if med := median(px[0], px[1], px[2]); med != 0.5 && (med > 0.5) != filled {
				for k := range 3 {
					px[k] = 1 - px[k]
				}
			}
			tv := 0.5 + trueMin.dist*norm
			if tv != 0.5 && (tv > 0.5) != filled {
				tv = 1 - tv
				flipped[r*c.w+i] = true
			}
			trueV[r*c.w+i] = tv
			if withTrue {
				px[3] = tv
			}
		}
	}
	correctClashes(f, 1.001/pxRange)
	fixArtifacts(f, s, c, norm, trueV, flipped)
	return f
}

// artifactTolerance is how far, in texels, a sample may lie on the wrong side of the outline before its quad counts as an artifact.
const artifactTolerance = 0.1

// fixArtifacts is a distance check in the spirit of msdfgen's newer error correction: inside every 2x2 quad of texels whose channels straddle the outline, the median of the bilinearly filtered channels is compared with the exact distance at nine sample points, and when it puts a sample clearly on the wrong side, the quad's texels fall back to the true SDF, which has no such artifacts. Correct corners pass the check and stay sharp.
func fixArtifacts(f *field, s *shape, c cell, norm float64, trueV []float64, flipped []bool) {
	tol := artifactTolerance * norm / c.scale
	trueAt := func(p vec) float64 {
		best := farDist
		for ci := range s.contours {
			for ei := range s.contours[ci].edges {
				if d, _ := s.contours[ci].edges[ei].signedDistance(p); d.less(best) {
					best = d
				}
			}
		}
		return 0.5 + best.dist*norm
	}
	steps := [3]float64{0.25, 0.5, 0.75}
	fixed := make([]bool, f.w*f.h)
	for range 4 {
		var bad []int
		for r := 0; r+1 < f.h; r++ {
			for i := 0; i+1 < f.w; i++ {
				quad := [4]int{r*f.w + i, r*f.w + i + 1, (r+1)*f.w + i, (r+1)*f.w + i + 1}
				lo, hi, skip, done := 1.0, 0.0, false, true
				for _, q := range quad {
					skip = skip || flipped[q]
					done = done && fixed[q]
					for _, v := range f.v[q*f.channels:][:3] {
						lo, hi = min(lo, v), max(hi, v)
					}
				}
				if skip || done || lo > 0.5 || hi < 0.5 {
					continue
				}
			samples:
				for _, ty := range steps {
					for _, tx := range steps {
						var ch [3]float64
						for k := range 3 {
							top := f.v[quad[0]*f.channels+k]*(1-tx) + f.v[quad[1]*f.channels+k]*tx
							bottom := f.v[quad[2]*f.channels+k]*(1-tx) + f.v[quad[3]*f.channels+k]*tx
							ch[k] = top*(1-ty) + bottom*ty
						}
						m := median(ch[0], ch[1], ch[2])
						p := vec{(float64(c.left+i) + 0.5 + tx) / c.scale, (float64(c.bottom+c.h-1-r) + 0.5 - ty) / c.scale}
						if tv := trueAt(p); (m > 0.5) != (tv > 0.5) && math.Abs(tv-0.5) > tol {
							bad = append(bad, quad[:]...)
							break samples
						}
					}
				}
			}
		}
		if len(bad) == 0 {
			return
		}
		for _, q := range bad {
			fixed[q] = true
			px := f.v[q*f.channels:][:3]
			px[0], px[1], px[2] = trueV[q], trueV[q], trueV[q]
		}
	}
}

func median(a, b, c float64) float64 {
	return max(min(a, b), min(max(a, b), c))
}

// detectClash is msdfgen's legacy clash test: the channels of two neighbouring texels change by more than a distance field can between them, in a way the median would turn into an artifact.
func detectClash(a, b []float64, threshold float64) bool {
	a0, a1, a2 := a[0], a[1], a[2]
	b0, b1, b2 := b[0], b[1], b[2]
	if math.Abs(b0-a0) < math.Abs(b1-a1) {
		a0, a1, b0, b1 = a1, a0, b1, b0
	}
	if math.Abs(b1-a1) < math.Abs(b2-a2) {
		a1, a2, b1, b2 = a2, a1, b2, b1
		if math.Abs(b0-a0) < math.Abs(b1-a1) {
			a0, a1, b0, b1 = a1, a0, b1, b0
		}
	}
	return math.Abs(b1-a1) >= threshold && !(b0 == b1 && b0 == b2) && math.Abs(a2-0.5) >= math.Abs(b2-0.5)
}

// correctClashes replaces the colour channels of every clashing texel by their median, first against edge neighbours, then diagonal ones.
func correctClashes(f *field, threshold float64) {
	apply := func(offsets [][2]int, th float64) {
		var clashes []int
		for row := range f.h {
			for i := range f.w {
				px := f.at(i, row)
				for _, o := range offsets {
					ni, nr := i+o[0], row+o[1]
					if ni < 0 || nr < 0 || ni >= f.w || nr >= f.h {
						continue
					}
					if detectClash(px, f.at(ni, nr), th) {
						clashes = append(clashes, row*f.w+i)
						break
					}
				}
			}
		}
		for _, idx := range clashes {
			px := f.at(idx%f.w, idx/f.w)
			m := median(px[0], px[1], px[2])
			px[0], px[1], px[2] = m, m, m
		}
	}
	apply([][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}, threshold)
	apply([][2]int{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}}, 2*threshold)
}

// coverage rasterises the glyph's area coverage into the cell, the plain alpha bitmap.
func coverage(s *shape, c cell) *image.Alpha {
	dst := image.NewAlpha(image.Rect(0, 0, c.w, c.h))
	if len(s.contours) == 0 {
		return dst
	}
	var z vector.Rasterizer
	z.Reset(c.w, c.h)
	tx := func(p vec) (float32, float32) {
		return float32(p.x*c.scale - float64(c.left)), float32(float64(c.h) - (p.y*c.scale - float64(c.bottom)))
	}
	for ci := range s.contours {
		edges := s.contours[ci].edges
		if len(edges) == 0 {
			continue
		}
		z.MoveTo(tx(edges[0].p[0]))
		for ei := range edges {
			e := &edges[ei]
			switch e.order {
			case 1:
				z.LineTo(tx(e.p[1]))
			case 2:
				bx, by := tx(e.p[1])
				cx, cy := tx(e.p[2])
				z.QuadTo(bx, by, cx, cy)
			default:
				bx, by := tx(e.p[1])
				cx, cy := tx(e.p[2])
				dx, dy := tx(e.p[3])
				z.CubeTo(bx, by, cx, cy, dx, dy)
			}
		}
		z.ClosePath()
	}
	z.Draw(dst, dst.Bounds(), image.Opaque, image.Point{})
	return dst
}

func toByte(v float64) uint8 {
	return uint8(math.Round(max(0, min(1, v)) * 255))
}
