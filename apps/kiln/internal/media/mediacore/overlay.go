package mediacore

import (
	"image"
	"image/color"
	"math"
	"strconv"
)

// MotionPathPoint is one projected frame point along an object's motion path.
type MotionPathPoint struct {
	X, Y    int
	InFront bool
}

// MotionPath holds the projected screen-space trajectory of one object over every frame of a clip.
type MotionPath struct {
	ID     string
	Points []MotionPathPoint
}

// MotionPathOptions controls how DrawMotionPaths draws trajectories onto a rendered frame.
type MotionPathOptions struct {
	// FPS sets the per-second labelled tick interval (frame 1, 1+FPS, 1+2*FPS, ...).
	FPS int
	// Loop closes the polyline with a segment from the last frame back to frame 1.
	Loop bool
	// CurrentFrame is the 1-based frame highlighted with a ring (0 disables the ring).
	CurrentFrame int
}

// motionPathPalette is the fixed per-id colour sequence assigned in id order.
var motionPathPalette = []color.RGBA{
	{R: 255, G: 215, B: 0, A: 255},   // gold
	{R: 0, G: 229, B: 255, A: 255},   // cyan
	{R: 255, G: 90, B: 165, A: 255},  // magenta
	{R: 120, G: 255, B: 90, A: 255},  // lime
	{R: 255, G: 140, B: 40, A: 255},  // orange
	{R: 175, G: 130, B: 255, A: 255}, // violet
}

var (
	motionPathDark  = color.RGBA{R: 16, G: 18, B: 24, A: 255}
	motionPathWhite = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

// MotionPathColor returns the deterministic colour assigned to the idx-th id.
func MotionPathColor(idx int) color.RGBA {
	return motionPathPalette[idx%len(motionPathPalette)]
}

// DrawMotionPaths draws each projected motion path directly onto dst (*image.RGBA or *image.RGBA64) in pure integer rasterisation:
// a 1 px non-anti-aliased polyline (closed under opts.Loop), a small square tick at every frame, a larger tick and frame number every opts.FPS frames, and a ring at opts.CurrentFrame.
// Segments with either endpoint behind the camera (InFront == false) are skipped.
func DrawMotionPaths(dst image.Image, paths []MotionPath, opts MotionPathOptions) {
	if len(paths) == 0 || dst == nil {
		return
	}
	var c canvas
	switch im := dst.(type) {
	case *image.RGBA:
		c = canvas{rgba: im, bounds: im.Bounds()}
	case *image.RGBA64:
		c = canvas{rgba64: im, bounds: im.Bounds()}
	default:
		return
	}
	for i, p := range paths {
		col := MotionPathColor(i)
		n := len(p.Points)
		if n == 0 {
			continue
		}
		// 1. 1 px Bresenham polyline segments.
		for k := 0; k < n-1; k++ {
			a, b := p.Points[k], p.Points[k+1]
			if a.InFront && b.InFront {
				c.line(a.X, a.Y, b.X, b.Y, col)
			}
		}
		if opts.Loop && n >= 2 {
			a, b := p.Points[n-1], p.Points[0]
			if a.InFront && b.InFront {
				c.line(a.X, a.Y, b.X, b.Y, col)
			}
		}
		// 2. Per-frame ticks and per-second larger ticks + frame numbers.
		for k := range n {
			pt := p.Points[k]
			if !pt.InFront {
				continue
			}
			frameNum := k + 1
			isSec := opts.FPS > 0 && k%opts.FPS == 0
			if isSec {
				c.fillRect(image.Rect(pt.X-2, pt.Y-2, pt.X+3, pt.Y+3), col)
				c.label(pt.X+4, pt.Y-2, frameNum, col)
			} else {
				c.fillRect(image.Rect(pt.X-1, pt.Y-1, pt.X+2, pt.Y+2), col)
			}
		}
		// 3. Current-frame ring.
		if opts.CurrentFrame >= 1 && opts.CurrentFrame <= n {
			pt := p.Points[opts.CurrentFrame-1]
			if pt.InFront {
				c.ring(pt.X, pt.Y, 6, motionPathDark)
				c.ring(pt.X, pt.Y, 5, motionPathWhite)
				c.ring(pt.X, pt.Y, 4, col)
			}
		}
	}
}

type canvas struct {
	rgba   *image.RGBA
	rgba64 *image.RGBA64
	bounds image.Rectangle
}

func (c *canvas) set(x, y int, col color.RGBA) {
	if !image.Pt(x, y).In(c.bounds) {
		return
	}
	if c.rgba != nil {
		off := c.rgba.PixOffset(x, y)
		c.rgba.Pix[off+0] = col.R
		c.rgba.Pix[off+1] = col.G
		c.rgba.Pix[off+2] = col.B
		c.rgba.Pix[off+3] = col.A
		return
	}
	off := c.rgba64.PixOffset(x, y)
	r := uint16(col.R) * 257
	g := uint16(col.G) * 257
	b := uint16(col.B) * 257
	a := uint16(col.A) * 257
	c.rgba64.Pix[off+0], c.rgba64.Pix[off+1] = uint8(r>>8), uint8(r)
	c.rgba64.Pix[off+2], c.rgba64.Pix[off+3] = uint8(g>>8), uint8(g)
	c.rgba64.Pix[off+4], c.rgba64.Pix[off+5] = uint8(b>>8), uint8(b)
	c.rgba64.Pix[off+6], c.rgba64.Pix[off+7] = uint8(a>>8), uint8(a)
}

func (c *canvas) fillRect(r image.Rectangle, col color.RGBA) {
	r = r.Intersect(c.bounds)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c.set(x, y, col)
		}
	}
}

func (c *canvas) label(x, y, n int, col color.RGBA) {
	sz := numberSize(n, 1)
	pad := 1
	// Keep label inside the frame when the tick is near the right or bottom edge.
	if x+sz.X+pad > c.bounds.Max.X {
		x = max(c.bounds.Min.X+pad, x-sz.X-8)
	}
	if y-pad < c.bounds.Min.Y {
		y = c.bounds.Min.Y + pad
	}
	if y+sz.Y+pad > c.bounds.Max.Y {
		y = max(c.bounds.Min.Y+pad, c.bounds.Max.Y-sz.Y-pad)
	}
	c.fillRect(image.Rect(x-pad, y-pad, x+sz.X+pad, y+sz.Y+pad), motionPathDark)
	cx := x
	for _, d := range strconv.Itoa(n) {
		g := digitGlyphs[d-'0']
		for row := range glyphH {
			for colIdx := range glyphW {
				if g[row]&(1<<(glyphW-1-colIdx)) != 0 {
					c.set(cx+colIdx, y+row, col)
				}
			}
		}
		cx += glyphW + glyphGap
	}
}

// line draws a 1 px non-anti-aliased Bresenham line clipped to c.bounds.
func (c *canvas) line(x0, y0, x1, y1 int, col color.RGBA) {
	cx0, cy0, cx1, cy1, ok := clipSegment(x0, y0, x1, y1, c.bounds)
	if !ok {
		return
	}
	dx := cx1 - cx0
	sx := 1
	if dx < 0 {
		dx = -dx
		sx = -1
	}
	dy := cy1 - cy0
	sy := 1
	if dy < 0 {
		dy = -dy
		sy = -1
	}
	err := dx - dy
	x, y := cx0, cy0
	for {
		c.set(x, y, col)
		if x == cx1 && y == cy1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
	}
}

// ring draws a 1 px integer midpoint circle centered at (cx, cy) with radius r.
func (c *canvas) ring(cx, cy, r int, col color.RGBA) {
	if r <= 0 {
		c.set(cx, cy, col)
		return
	}
	x, y := r, 0
	d := 1 - r
	for x >= y {
		c.set(cx+x, cy+y, col)
		c.set(cx+y, cy+x, col)
		c.set(cx-y, cy+x, col)
		c.set(cx-x, cy+y, col)
		c.set(cx-x, cy-y, col)
		c.set(cx-y, cy-x, col)
		c.set(cx+y, cy-x, col)
		c.set(cx+x, cy-y, col)
		y++
		if d < 0 {
			d += 2*y + 1
		} else {
			x--
			d += 2*(y-x) + 1
		}
	}
}

// clipSegment clips (x0,y0)-(x1,y1) to r using Cohen-Sutherland so points far offscreen never cause huge Bresenham loops.
func clipSegment(x0, y0, x1, y1 int, r image.Rectangle) (int, int, int, int, bool) {
	if r.Empty() {
		return 0, 0, 0, 0, false
	}
	xmin, ymin := float64(r.Min.X), float64(r.Min.Y)
	xmax, ymax := float64(r.Max.X-1), float64(r.Max.Y-1)
	const (
		left   = 1 << 0
		right  = 1 << 1
		bottom = 1 << 2
		top    = 1 << 3
	)
	outcode := func(x, y float64) int {
		code := 0
		if x < xmin {
			code |= left
		} else if x > xmax {
			code |= right
		}
		if y < ymin {
			code |= top
		} else if y > ymax {
			code |= bottom
		}
		return code
	}
	fx0, fy0, fx1, fy1 := float64(x0), float64(y0), float64(x1), float64(y1)
	c0, c1 := outcode(fx0, fy0), outcode(fx1, fy1)
	for range 16 {
		if (c0 | c1) == 0 {
			return int(math.Round(fx0)), int(math.Round(fy0)), int(math.Round(fx1)), int(math.Round(fy1)), true
		}
		if (c0 & c1) != 0 {
			return 0, 0, 0, 0, false
		}
		out := c0
		if out == 0 {
			out = c1
		}
		var x, y float64
		switch {
		case out&top != 0:
			x = fx0 + (fx1-fx0)*(ymin-fy0)/(fy1-fy0)
			y = ymin
		case out&bottom != 0:
			x = fx0 + (fx1-fx0)*(ymax-fy0)/(fy1-fy0)
			y = ymax
		case out&right != 0:
			y = fy0 + (fy1-fy0)*(xmax-fx0)/(fx1-fx0)
			x = xmax
		case out&left != 0:
			y = fy0 + (fy1-fy0)*(xmin-fx0)/(fx1-fx0)
			x = xmin
		}
		if out == c0 {
			fx0, fy0 = x, y
			c0 = outcode(fx0, fy0)
		} else {
			fx1, fy1 = x, y
			c1 = outcode(fx1, fy1)
		}
	}
	return 0, 0, 0, 0, false
}
