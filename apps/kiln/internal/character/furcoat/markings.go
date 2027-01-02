package furcoat

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// markStep is the difference of a colour channel, in sRGB, from which the eye sees a marking in the wrong place, and markShare the share of the fur it has to be wrong on before the coat gets a colour map.
	markStep  = 0.12
	markShare = 0.02
	// boldStep and boldShare are the same for the few bold lines of a face, such as a mouth and brows.
	boldStep  = 0.3
	boldShare = 0.0008
	// markPad is how many texels keep the charts of a colour map apart, and markSide the longest side it may have.
	markPad  = 4
	markSide = 4096
	// edgeBare is how bare a place may be before its colour is no longer the fur's.
	edgeBare = 0.1
	// bareFade is how bare a place is where the last strand of the coat ends.
	bareFade = 0.5
	// carryStride is the stride, in cells, from which a strand shows the colour of its root alone.
	carryStride = 2.0
	// lineNear is how near a painted line, as Cover says it, the coat starts to turn into the plain surface the line is drawn on, and lineFlat where it has.
	lineNear, lineFlat = 0.78, 0.9
)

// blurs reports whether the corners of c, which carry one colour each, are too far apart for the markings of the surface, or for the border to bare skin, which only a colour map can follow. Fur with colours of its own has none.
func (s *source) blurs(c *coarse, o Options) bool {
	for _, covers := range s.covers {
		if slices.ContainsFunc(covers, func(c Cover) bool { return c.Root != nil || c.Tip != nil }) {
			return false
		}
	}
	if slices.ContainsFunc(c.line, func(l float64) bool { return l > lineNear }) {
		return true
	}
	if slices.ContainsFunc(c.bare, func(b float64) bool { return b > edgeBare }) {
		return true
	}
	flat := make([][3][3]float64, len(c.idx)/3)
	for t := range flat {
		for k, i := range c.idx[3*t : 3*t+3] {
			flat[t][k] = c.pos[i]
		}
	}
	mesh := scenecore8.NewSurfaceBVH(flat)
	// seen are, of each triangle, its area, the looks taken at it and how many of them show a colour that is off, and boldly off.
	type seen struct {
		area               float64
		looks, wrong, bold int
	}
	at := make([]seen, len(s.tris))
	scenesculpt.ParallelChunks(len(s.tris), func(lo, hi int) {
		for ti := lo; ti < hi; ti++ {
			t := s.tris[ti]
			if s.edge(t) {
				continue
			}
			w := &s.world[ti]
			area := norm(cross(sub(w[1], w[0]), sub(w[2], w[0]))) / 2
			// A large triangle can hold a whole drawing in its texture.
			looks := min(max(int(math.Ceil(area/(16*o.cell()*o.cell()))), 1), 64)
			at[ti] = seen{area: area, looks: looks}
			for k := range looks {
				u, v := math.Sqrt((float64(k)+0.5)/float64(looks)), math.Mod((float64(k)+0.5)*0.6180339887498949, 1)
				bc := [3]float64{1 - u, u * (1 - v), u * v}
				p := add(add(scale(w[0], bc[0]), scale(w[1], bc[1])), scale(w[2], bc[2]))
				near, _ := mesh.Closest(p, nil)
				f := &flat[near]
				_, a, b := scenecore4.ClosestPointOnTri(p, f[0], f[1], f[2])
				i := c.idx[3*near : 3*near+3]
				has := add(add(scale(c.root[i[0]], 1-a-b), scale(c.root[i[1]], a)), scale(c.root[i[2]], b))
				wants := s.color(t, bc)
				off := 0.0
				for ch := range 3 {
					off = max(off, math.Abs(scenecore1.InternalLinearToSRGB(has[ch])-scenecore1.InternalLinearToSRGB(wants[ch])))
				}
				if off > markStep {
					at[ti].wrong++
				}
				if off > boldStep {
					at[ti].bold++
				}
			}
		}
	})
	wrong, bold, all := 0.0, 0.0, 0.0
	for i := range at {
		all += at[i].area
		for range at[i].wrong {
			wrong += at[i].area / float64(at[i].looks)
		}
		for range at[i].bold {
			bold += at[i].area / float64(at[i].looks)
		}
	}
	return wrong > markShare*all || bold > boldShare*all
}

// chart is a piece of the unfolded fur: its triangles, its place in the strand pattern and its place in the colour map, both in texels of the map.
type chart struct {
	tris         []int
	lo, size, at [2]int
}

// colourMap draws the strands of the whole coat once, each in the colour the surface has at its root, and moves the coordinates of c, in metres, onto that picture. It is nil when the coat is too large for a picture with enough texels for each strand.
func (s *source) colourMap(c *coarse, o Options) image.Image {
	charts, p := c.charts(), c.strides(o)
	for _, by := range []struct{ step, side int }{{1, markSide / 4}, {2, markSide / 2}, {2, markSide}, {4, markSide}} {
		texel := o.cell() / patternTexels * float64(by.step)
		for i := range charts {
			charts[i].measure(c, texel)
		}
		if w, h, ok := pack(charts, by.side); ok {
			img := image.NewNRGBA(image.Rect(0, 0, w, h))
			s.draw(img, c, charts, p, o, by.step)
			for i := range charts {
				ch := &charts[i]
				done := map[uint32]bool{}
				for _, t := range ch.tris {
					for _, v := range c.idx[3*t : 3*t+3] {
						if done[v] {
							continue
						}
						done[v] = true
						for k, side := range [2]int{w, h} {
							c.uv[v][k] = (c.uv[v][k]/texel - float64(ch.lo[k]) + float64(ch.at[k])) / float64(side)
						}
					}
				}
			}
			return img
		}
	}
	return nil
}

// charts are the connected pieces of the unfolded triangles, in the order of their first ones.
func (c *coarse) charts() []chart {
	root := make([]uint32, len(c.pos))
	for i := range root {
		root[i] = uint32(i)
	}
	find := func(v uint32) uint32 {
		for root[v] != v {
			root[v] = root[root[v]]
			v = root[v]
		}
		return v
	}
	for t := 0; t < len(c.idx); t += 3 {
		for k := 1; k < 3; k++ {
			a, b := find(c.idx[t]), find(c.idx[t+k])
			root[max(a, b)] = min(a, b)
		}
	}
	at := map[uint32]int{}
	var out []chart
	for t := range len(c.idx) / 3 {
		r := find(c.idx[3*t])
		i, ok := at[r]
		if !ok {
			i = len(out)
			at[r], out = i, append(out, chart{})
		}
		out[i].tris = append(out[i].tris, t)
	}
	return out
}

// measure gives ch the texels its triangles and a margin round them take.
func (ch *chart) measure(c *coarse, texel float64) {
	for k := range 2 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, t := range ch.tris {
			for _, v := range c.idx[3*t : 3*t+3] {
				lo, hi = min(lo, c.uv[v][k]), max(hi, c.uv[v][k])
			}
		}
		ch.lo[k] = int(math.Floor(lo/texel)) - markPad
		ch.size[k] = int(math.Ceil(hi/texel)) + markPad - ch.lo[k]
	}
}

// pack places the charts on shelves, the tallest first, in a picture no larger than side each way, and returns its size.
func pack(charts []chart, side int) (w, h int, ok bool) {
	order, area, widest := make([]int, len(charts)), 0, 0
	for i := range charts {
		order[i] = i
		area += charts[i].size[0] * charts[i].size[1]
		widest = max(widest, charts[i].size[0])
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(charts[b].size[1], charts[a].size[1]) })
	w = 128
	for w < side && (w < widest || w*w < area) {
		w *= 2
	}
	if widest > w {
		return 0, 0, false
	}
	x, y, shelf := 0, 0, 0
	for _, i := range order {
		ch := &charts[i]
		if x+ch.size[0] > w {
			x, y, shelf = 0, y+shelf, 0
		}
		ch.at = [2]int{x, y}
		x, shelf = x+ch.size[0], max(shelf, ch.size[1])
	}
	h = (y + shelf + 63) / 64 * 64
	return w, h, h <= side
}

// draw paints every chart of c with the strands of the pattern of byStride for each place, step texels of the pattern to one of the picture.
func (s *source) draw(img *image.NRGBA, c *coarse, charts []chart, byStride []*strands, o Options, step int) {
	var mean [3]float64
	for i := range c.root {
		for k := range 3 {
			mean[k] += scenecore1.InternalLinearToSRGB(c.root[i][k]) / float64(len(c.root))
		}
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte8(mean[0]), byte8(mean[1]), byte8(mean[2]), byte8(patternCutoff+(1-patternCutoff)*undercoat)
	}
	for i := range charts {
		ch := &charts[i]
		roots, plain := s.rootColours(c, ch, o, step), s.lines(c, ch, o.cell()/patternTexels*float64(step))
		scenesculpt.Parallel(ch.size[1], func(y int) {
			for x := range ch.size[0] {
				// The texel shows the highest strand in it, and is as high as they are on average.
				cell := func(px int) int { return int(math.Floor((float64(px*step) + 0.5) / patternTexels)) }
				root := roots.index(cell(ch.lo[0]+x), cell(ch.lo[1]+y))
				level := roots.level[root]
				p := byStride[level]
				high, top, at, tx, ty := 0.0, -1.0, 0, 0, 0
				for b := range step {
					for a := range step {
						px, py := (ch.lo[0]+x)*step+a, (ch.lo[1]+y)*step+b
						j := wrap(py, patternSize)*patternSize + wrap(px, patternSize)
						high += p.high[j]
						if p.high[j] > top {
							top, at, tx, ty = p.high[j], j, px, py
						}
					}
				}
				// A strand that lies down carries the colour of its root along; the top of one that stands is over its root, and has the colour of the very place, or each marking would end in the blocks of the strands' cells.
				far := min(float64(level)*strideStep/carryStride, 1)
				col, own := roots.at((float64(tx)+0.5)/patternTexels+far*p.toRoot[at][0], (float64(ty)+0.5)/patternTexels+far*p.toRoot[at][1])
				bright, rise := scale(p.shine(at, own), p.ticks(at, own, contrast(roots.long[root]))), high/float64(step*step)
				if plain != nil && plain[y*ch.size[0]+x].flat > 0 {
					// Round a painted line the coat is the surface itself: no hair, no gap and nothing out of its place.
					q := &plain[y*ch.size[0]+x]
					col = add(scale(col, 1-q.flat), scale(q.col, q.flat))
					bright, rise = add(scale(bright, 1-q.flat), scale(p.even(linearOf(col)), q.flat*(1-(1-p.mean)*ticking(linearOf(col))))), rise+(1-rise)*q.flat
				}
				if plain != nil {
					// The coat ends where the surface says and not along the edges of its triangles.
					rise *= 1 - min(plain[y*ch.size[0]+x].bare/bareFade, 1)
				}
				texel := img.Pix[img.PixOffset(ch.at[0]+x, ch.at[1]+y):]
				for k := range 3 {
					texel[k] = byte8(col[k] * bright[k])
				}
				texel[3] = byte8(patternCutoff + (1-patternCutoff)*rise)
			}
		})
	}
}

// inRows runs fn over n rows, a few at a time, on every core: what a triangle leaves in one row says nothing of another, and every row sees the triangles in their order.
func inRows(n int, fn func(lo, hi int)) {
	const rows = 16
	scenesculpt.Parallel((n+rows-1)/rows, func(i int) { fn(i*rows, min(i*rows+rows, n)) })
}

// linearOf is the linear colour of c, in sRGB.
func linearOf(c [3]float64) [3]float64 {
	return [3]float64{scenecore1.SrgbToLinear(c[0]), scenecore1.SrgbToLinear(c[1]), scenecore1.SrgbToLinear(c[2])}
}

// plainTexel is the surface's own colour, in sRGB, at a texel of the coat, how much of the texel it takes from the hair, and how bare the skin is there.
type plainTexel struct {
	col              [3]float64
	flat, deep, bare float64
}

// lines are the texels of ch, of a side of texel metres, near the painted lines the fur leaves clear and the bare skin it ends at, nil without any.
func (s *source) lines(c *coarse, ch *chart, texel float64) []plainTexel {
	var near []int
	for _, t := range ch.tris {
		if v := c.idx[3*t : 3*t+3]; max(c.line[v[0]], c.line[v[1]], c.line[v[2]], c.bare[v[0]], c.bare[v[1]], c.bare[v[2]]) > 0 {
			near = append(near, t)
		}
	}
	if len(near) == 0 {
		return nil
	}
	out := make([]plainTexel, ch.size[0]*ch.size[1])
	for i := range out {
		out[i].deep = math.Inf(-1)
	}
	inRows(ch.size[1], func(lo, hi int) {
		for _, t := range near {
			v := c.idx[3*t : 3*t+3]
			var q [3][2]float64
			for k, i := range v {
				q[k] = [2]float64{c.uv[i][0]/texel - float64(ch.lo[0]), c.uv[i][1]/texel - float64(ch.lo[1])}
			}
			d := (q[1][0]-q[0][0])*(q[2][1]-q[0][1]) - (q[1][1]-q[0][1])*(q[2][0]-q[0][0])
			if math.Abs(d) < 1e-9 {
				continue
			}
			// The texels just outside an edge show along a seam.
			long := 0.0
			for k := range 3 {
				long = max(long, math.Hypot(q[(k+1)%3][0]-q[k][0], q[(k+1)%3][1]-q[k][1]))
			}
			rim := 2 * long / math.Abs(d)
			for y := max(int(min(q[0][1], q[1][1], q[2][1]))-2, lo); y <= min(int(max(q[0][1], q[1][1], q[2][1]))+2, hi-1); y++ {
				for x := max(int(min(q[0][0], q[1][0], q[2][0]))-2, 0); x <= min(int(max(q[0][0], q[1][0], q[2][0]))+2, ch.size[0]-1); x++ {
					px, py := float64(x)+0.5-q[0][0], float64(y)+0.5-q[0][1]
					a := (px*(q[2][1]-q[0][1]) - py*(q[2][0]-q[0][0])) / d
					b := ((q[1][0]-q[0][0])*py - (q[1][1]-q[0][1])*px) / d
					to := &out[y*ch.size[0]+x]
					deep := min(a, b, 1-a-b, 0)
					if deep < -rim || deep <= to.deep {
						continue
					}
					ti, bc, _ := s.nearest(add(add(scale(c.pos[v[0]], 1-a-b), scale(c.pos[v[1]], a)), scale(c.pos[v[2]], b)))
					tri := s.tris[ti]
					line, bare := 0.0, 0.0
					for k, j := range tri.v {
						cv := &s.covers[tri.part][j]
						line += bc[k] * cv.Line
						if cv.Share == 0 {
							bare += bc[k]
						} else {
							bare += bc[k] * cv.Bare
						}
					}
					*to = plainTexel{deep: deep, bare: bare}
					if line <= lineNear || bare > edgeBare {
						continue
					}
					h := min((line-lineNear)/(lineFlat-lineNear), 1)
					to.flat = h * h * (3 - 2*h)
					// A line is few texels wide: the mean over the texel keeps its edges from breaking into beads.
					var own [3]float64
					for k := range 4 {
						sx, sy := px+0.5*float64(k%2)-0.25, py+0.5*float64(k/2)-0.25
						a := (sx*(q[2][1]-q[0][1]) - sy*(q[2][0]-q[0][0])) / d
						b := ((q[1][0]-q[0][0])*sy - (q[1][1]-q[0][1])*sx) / d
						ti, bc, _ := s.nearest(add(add(scale(c.pos[v[0]], 1-a-b), scale(c.pos[v[1]], a)), scale(c.pos[v[2]], b)))
						own = add(own, scale(s.color(s.tris[ti], bc), 0.25))
					}
					for k := range 3 {
						to.col[k] = scenecore1.InternalLinearToSRGB(own[k])
					}
				}
			}
		}
	})
	return out
}

// cells are the colours, in sRGB, of the strands in a rectangle of the pattern, by the cell each has its root in, and the strideLevel of the coat and the length of its hair, as a share of Options.Length, there.
type cells struct {
	lo, size [2]int
	col, lin [][3]float64
	level    []int
	long     []float64
}

// index is the place of cell x, y, or of the nearest one of the rectangle.
func (g *cells) index(x, y int) int {
	return min(max(y-g.lo[1], 0), g.size[1]-1)*g.size[0] + min(max(x-g.lo[0], 0), g.size[0]-1)
}

// at is the colour at x, y, in cells, in sRGB and linear: that of the roots round it by how near they are, as if each stood in the middle of its cell.
func (g *cells) at(x, y float64) (col, lin [3]float64) {
	x, y = x-0.5, y-0.5
	cx, cy := math.Floor(x), math.Floor(y)
	fx, fy := x-cx, y-cy
	for k, w := range [4]float64{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy} {
		i := g.index(int(cx)+k%2, int(cy)+k/2)
		for ch := range 3 {
			col[ch] += w * g.col[i][ch]
			lin[ch] += w * g.lin[i][ch]
		}
	}
	return col, lin
}

// rootColours are the colours the surface has at the roots of the strands of ch. A root beside the chart or on bare skin takes that of the nearest ones.
func (s *source) rootColours(c *coarse, ch *chart, o Options, step int) *cells {
	g, cell, roots := &cells{}, o.cell(), rootPlaces(o)
	for k := range 2 {
		g.lo[k] = int(math.Floor(float64(ch.lo[k]*step)/patternTexels)) - 1
		g.size[k] = int(math.Ceil(float64((ch.lo[k]+ch.size[k])*step)/patternTexels)) + 1 - g.lo[k]
	}
	n := g.size[0] * g.size[1]
	g.col = make([][3]float64, n)
	known, within := make([]bool, n), make([]bool, n)
	g.level, g.long = make([]int, n), make([]float64, n)
	for i := range g.level {
		g.level[i], g.long[i] = strideLevel(c.stride[c.idx[3*ch.tris[0]]]), c.len[c.idx[3*ch.tris[0]]]/o.Length
	}
	inRows(g.size[1], func(lo, hi int) {
		for _, t := range ch.tris {
			v := c.idx[3*t : 3*t+3]
			var q [3][2]float64
			for k, i := range v {
				q[k] = [2]float64{c.uv[i][0] / cell, c.uv[i][1] / cell}
			}
			d := (q[1][0]-q[0][0])*(q[2][1]-q[0][1]) - (q[1][1]-q[0][1])*(q[2][0]-q[0][0])
			if math.Abs(d) < 1e-12 {
				continue
			}
			for y := max(int(math.Floor(min(q[0][1], q[1][1], q[2][1]))), g.lo[1]+lo); y <= min(int(math.Floor(max(q[0][1], q[1][1], q[2][1]))), g.lo[1]+hi-1); y++ {
				for x := int(math.Floor(min(q[0][0], q[1][0], q[2][0]))); x <= int(math.Floor(max(q[0][0], q[1][0], q[2][0]))); x++ {
					i := (y-g.lo[1])*g.size[0] + x - g.lo[0]
					if known[i] {
						continue
					}
					in := roots[wrap(y, patternCells)*patternCells+wrap(x, patternCells)]
					px, py := float64(x)+in[0]-q[0][0], float64(y)+in[1]-q[0][1]
					a := (px*(q[2][1]-q[0][1]) - py*(q[2][0]-q[0][0])) / d
					b := ((q[1][0]-q[0][0])*py - (q[1][1]-q[0][1])*px) / d
					inside := a >= -1e-9 && b >= -1e-9 && a+b <= 1+1e-9
					if !within[i] {
						// Strands whose roots are just outside the chart reach into it.
						wa, wb := max(a, 0), max(b, 0)
						wa, wb = wa/max(wa+wb, 1), wb/max(wa+wb, 1)
						g.level[i], within[i] = strideLevel((1-wa-wb)*c.stride[v[0]]+wa*c.stride[v[1]]+wb*c.stride[v[2]]), inside
						g.long[i] = ((1-wa-wb)*c.len[v[0]] + wa*c.len[v[1]] + wb*c.len[v[2]]) / o.Length
					}
					if !inside {
						continue
					}
					ti, bc, _ := s.nearest(add(add(scale(c.pos[v[0]], 1-a-b), scale(c.pos[v[1]], a)), scale(c.pos[v[2]], b)))
					tri, bare := s.tris[ti], 0.0
					for k, j := range tri.v {
						if cv := &s.covers[tri.part][j]; cv.Share == 0 {
							bare += bc[k]
						} else {
							bare += bc[k] * cv.Bare
						}
					}
					if bare > edgeBare {
						continue
					}
					own := s.color(tri, bc)
					for k := range 3 {
						g.col[i][k] = scenecore1.InternalLinearToSRGB(own[k])
					}
					known[i] = true
				}
			}
		}
	})
	g.fill(known, c.root[c.idx[3*ch.tris[0]]])
	g.lin = make([][3]float64, n)
	for i, own := range g.col {
		g.lin[i] = linearOf(own)
	}
	return g
}

// fill gives the cells that are not known the mean colour of those beside them, ring by ring, or else, in linear RGB, other.
func (g *cells) fill(known []bool, other [3]float64) {
	var ring []int
	for i := range known {
		if !known[i] {
			ring = append(ring, i)
		}
	}
	for len(ring) > 0 {
		var left, done []int
		for _, i := range ring {
			x, y := i%g.size[0], i/g.size[0]
			var sum [3]float64
			n := 0.0
			for dy := max(y-1, 0); dy <= min(y+1, g.size[1]-1); dy++ {
				for dx := max(x-1, 0); dx <= min(x+1, g.size[0]-1); dx++ {
					if j := dy*g.size[0] + dx; known[j] {
						sum, n = add(sum, g.col[j]), n+1
					}
				}
			}
			if n == 0 {
				left = append(left, i)
				continue
			}
			g.col[i] = scale(sum, 1/n)
			done = append(done, i)
		}
		if len(done) == 0 {
			for _, i := range left {
				for k := range 3 {
					g.col[i][k] = scenecore1.InternalLinearToSRGB(other[k])
				}
			}
			return
		}
		for _, i := range done {
			known[i] = true
		}
		ring = left
	}
}

func byte8(v float64) uint8 { return uint8(math.Round(255 * min(max(v, 0), 1))) }
