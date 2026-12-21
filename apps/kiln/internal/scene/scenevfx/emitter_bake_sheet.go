package scenevfx

import (
	"image"
	"image/color"
	"math"
)

// Layout of TrailSheet.
const (
	TrailSheetCols   = 4
	TrailSheetRows   = 2
	TrailSheetTile   = 256
	TrailSheetLength = 8
	trailSheetMaxTri = 20000
)

// TrailSheet draws a contact sheet of the bake: TrailSheetCols x TrailSheetRows panels of TrailSheetTile pixels at evenly spaced frames from the first to the last, each a front view (X right, Y up) of every live particle as a dot in its colour with a fading trail through its previous TrailSheetLength frames, over the ground plane and the collider's edges, with spheres hiding the particles behind them, with a bar along the bottom for the frame's time.
func (b *ParticleBake) TrailSheet() *image.NRGBA {
	const cols, rows, tile = TrailSheetCols, TrailSheetRows, TrailSheetTile
	out := image.NewNRGBA(image.Rect(0, 0, cols*tile, rows*tile))
	lo, hi := b.Stats.Bounds.Min, b.Stats.Bounds.Max
	grow := func(x, y float64) {
		lo[0], hi[0] = math.Min(lo[0], x), math.Max(hi[0], x)
		lo[1], hi[1] = math.Min(lo[1], y), math.Max(hi[1], y)
	}
	if g := b.Options.Ground; g != nil {
		grow(lo[0], *g)
	}
	for _, s := range b.Options.Spheres {
		grow(s.Center[0]-s.Radius, s.Center[1]-s.Radius)
		grow(s.Center[0]+s.Radius, s.Center[1]+s.Radius)
	}
	// Frame each particle's dot as well as its centre, so a large particle that barely moves is drawn within its panel instead of as a disc tens of thousands of pixels wide.
	for _, f := range b.Frames {
		for i, p := range f.Positions {
			r := 0.5 * f.Sizes[i]
			grow(p[0]-r, p[1]-r)
			grow(p[0]+r, p[1]+r)
		}
	}
	cx, cy := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
	half := 0.5 * math.Max(math.Max(hi[0]-lo[0], hi[1]-lo[1]), 1e-3) * 1.12
	if hi[1]-lo[1] <= 1.6*half {
		// A wide, low effect sits near the bottom of its panel rather than floating in the middle.
		cy = lo[1] + 0.7*half
	}
	scale := float64(tile) / (2 * half)
	view := func(p [3]float64) (float64, float64) {
		return float64(tile)/2 + (p[0]-cx)*scale, float64(tile)/2 - (p[1]-cy)*scale
	}

	index := make([]map[int]int, len(b.Frames))
	for fi, f := range b.Frames {
		index[fi] = make(map[int]int, len(f.IDs))
		for i, id := range f.IDs {
			index[fi][id] = i
		}
	}
	n := cols * rows
	for k := range n {
		fi := 0
		if len(b.Frames) > 1 {
			fi = int(math.Round(float64(k) * float64(len(b.Frames)-1) / float64(n-1)))
		}
		c := newTrailCanvas(tile)
		if g := b.Options.Ground; g != nil {
			_, gy := view([3]float64{0, *g, 0})
			for y := max(0, int(math.Ceil(gy))); y < tile; y++ {
				for x := range tile {
					c.add(x, y, [3]float64{0.05, 0.055, 0.06}, 1)
				}
			}
			c.line(0, gy, float64(tile), gy, [3]float64{0.35, 0.37, 0.4}, 1)
		}
		if len(b.Options.Triangles) <= trailSheetMaxTri {
			edges := newTrailCanvas(tile)
			for i := range edges.rgb {
				edges.rgb[i] = [3]float64{}
			}
			for _, t := range b.Options.Triangles {
				for e := range 3 {
					x0, y0 := view(t[e])
					x1, y1 := view(t[(e+1)%3])
					edges.line(x0, y0, x1, y1, [3]float64{1, 1, 1}, 1)
				}
			}
			// Edges shared by several triangles cover their pixels once, as a capped mask.
			for i, e := range edges.rgb {
				w := 0.2 * emitterClamp01(e[0])
				for k, v := range [3]float64{0.8, 0.85, 1} {
					c.rgb[i][k] += v * w
				}
			}
		}
		f := b.Frames[fi]
		// Particles behind a sphere draw first and the spheres over them, so the front view keeps their depth order.
		behind := func(p [3]float64) bool {
			for _, s := range b.Options.Spheres {
				if p[2] < s.Center[2] && math.Hypot(p[0]-s.Center[0], p[1]-s.Center[1]) < s.Radius {
					return true
				}
			}
			return false
		}
		for _, back := range []bool{true, false} {
			for i, id := range f.IDs {
				if behind(f.Positions[i]) != back {
					continue
				}
				col := f.Colors[i]
				rgb := [3]float64{col[0], col[1], col[2]}
				a := math.Max(0.25, col[3])
				px, py := view(f.Positions[i])
				for k := 1; k <= TrailSheetLength && fi-k >= 0; k++ {
					j, ok := index[fi-k][id]
					if !ok {
						break
					}
					qx, qy := view(b.Frames[fi-k].Positions[j])
					fade := a * 0.55 * (1 - float64(k-1)/float64(TrailSheetLength))
					c.line(qx, qy, px, py, rgb, fade)
					px, py = qx, qy
				}
				dx, dy := view(f.Positions[i])
				c.dot(dx, dy, math.Max(1.2, 0.5*f.Sizes[i]*scale), rgb, a)
			}
			if back {
				for _, s := range b.Options.Spheres {
					sx, sy := view(s.Center)
					c.disc(sx, sy, s.Radius*scale, [3]float64{0.09, 0.1, 0.13})
				}
			}
		}
		progress := 1.0
		if len(b.Frames) > 1 {
			progress = float64(fi) / float64(len(b.Frames)-1)
		}
		for y := tile - 4; y < tile-1; y++ {
			for x := 2; x < 2+int(progress*float64(tile-4)); x++ {
				c.add(x, y, [3]float64{0.55, 0.6, 0.68}, 1)
			}
		}
		c.blit(out, (k%cols)*tile, (k/cols)*tile)
	}
	return out
}

// trailCanvas accumulates additive colour over a dark background.
type trailCanvas struct {
	size int
	rgb  [][3]float64
}

func newTrailCanvas(size int) *trailCanvas {
	c := &trailCanvas{size: size, rgb: make([][3]float64, size*size)}
	for y := range size {
		v := 0.018 + 0.02*float64(y)/float64(size)
		for x := range size {
			c.rgb[y*size+x] = [3]float64{v, v * 1.05, v * 1.2}
		}
	}
	return c
}

func (c *trailCanvas) add(x, y int, col [3]float64, w float64) {
	if x < 0 || y < 0 || x >= c.size || y >= c.size || !(w > 0) {
		return
	}
	p := &c.rgb[y*c.size+x]
	for k := range 3 {
		p[k] += col[k] * w
	}
}

// splat adds col at the fractional pixel x, y, spread bilinearly over its four nearest pixels.
func (c *trailCanvas) splat(x, y float64, col [3]float64, w float64) {
	x, y = x-0.5, y-0.5
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	ix, iy := int(x0), int(y0)
	c.add(ix, iy, col, w*(1-fx)*(1-fy))
	c.add(ix+1, iy, col, w*fx*(1-fy))
	c.add(ix, iy+1, col, w*(1-fx)*fy)
	c.add(ix+1, iy+1, col, w*fx*fy)
}

func (c *trailCanvas) line(x0, y0, x1, y1 float64, col [3]float64, w float64) {
	l := math.Hypot(x1-x0, y1-y0)
	if l > 4*float64(c.size) {
		return
	}
	steps := max(1, int(math.Ceil(l*2)))
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		c.splat(x0+(x1-x0)*t, y0+(y1-y0)*t, col, w*0.5)
	}
}

// span is the range of pixel rows or columns within the canvas that a disc of radius r centred at v can touch.
func (c *trailCanvas) span(v, r float64) (int, int) {
	lo := math.Max(0, math.Floor(v-r-1))
	hi := math.Min(float64(c.size-1), math.Ceil(v+r+1))
	return int(lo), int(hi)
}

func (c *trailCanvas) dot(x, y, r float64, col [3]float64, w float64) {
	y0, y1 := c.span(y, r)
	x0, x1 := c.span(x, r)
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
			if cover := emitterClamp01(r + 0.5 - d); cover > 0 {
				c.add(px, py, col, w*cover)
			}
		}
	}
}

func (c *trailCanvas) disc(x, y, r float64, col [3]float64) {
	y0, y1 := c.span(y, r)
	x0, x1 := c.span(x, r)
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
			if cover := emitterClamp01(r + 0.5 - d); cover > 0 {
				p := &c.rgb[py*c.size+px]
				for k := range 3 {
					p[k] += (col[k] - p[k]) * cover
				}
			}
		}
	}
}

// blit writes the canvas into out at ox, oy, compressing bright additive sums with x / (1 + x) above 0.8.
func (c *trailCanvas) blit(out *image.NRGBA, ox, oy int) {
	tone := func(v float64) uint8 {
		if v > 0.8 {
			e := v - 0.8
			v = 0.8 + 0.2*e/(0.2+e)
		}
		return uint8(math.Round(emitterClamp01(v) * 255))
	}
	for y := range c.size {
		for x := range c.size {
			p := c.rgb[y*c.size+x]
			out.SetNRGBA(ox+x, oy+y, color.NRGBA{R: tone(p[0]), G: tone(p[1]), B: tone(p[2]), A: 255})
		}
	}
}
