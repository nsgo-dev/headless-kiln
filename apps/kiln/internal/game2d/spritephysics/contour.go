package spritephysics

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"math"
)

// Vec is a point in pixels, y down.
type Vec [2]float64

// hpt is a contour point in half pixels: pixel centres sit on odd coordinates and pixel edges on even ones, so every marching-squares vertex is exact.
type hpt struct{ x, y int32 }

func (p hpt) key() int64 { return int64(p.x)<<32 | int64(uint32(p.y)) }

// dilateMask grows the w x h mask by dilate pixels: a pixel joins when its centre lies within dilate of a set pixel's centre. The mask never grows past its own bounds.
func dilateMask(mask []bool, w, h int, dilate float64) []bool {
	if dilate <= 0 {
		return mask
	}
	d := mediacore.MaskEDT(mask, w, h)
	out := make([]bool, len(d))
	for i, v := range d {
		out[i] = v <= dilate+1e-9
	}
	return out
}

// traceLoops runs marching squares over the pixel centres of the w x h mask, treating everything outside it as empty, and returns its closed boundary loops in half pixels without collinear vertices. Diagonal pixels count as joined, as media.Mask.Parts joins them, so a saddle cell keeps its two filled corners connected. Every loop has the filled side on the same hand, so outer boundaries have positive shoelace area with y down and holes negative; loops never touch each other.
func traceLoops(mask []bool, w, h int) [][]hpt {
	at := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h && mask[y*w+x] }
	next := map[int64]hpt{}
	var starts []hpt
	add := func(a, b, fill hpt) {
		// Orient so the filled side has a positive cross product.
		if int64(b.x-a.x)*int64(fill.y-a.y)-int64(b.y-a.y)*int64(fill.x-a.x) < 0 {
			a, b = b, a
		}
		next[a.key()] = b
		starts = append(starts, a)
	}
	for cy := -1; cy < h; cy++ {
		for cx := -1; cx < w; cx++ {
			tl, tr, br, bl := at(cx, cy), at(cx+1, cy), at(cx+1, cy+1), at(cx, cy+1)
			c := 0
			if tl {
				c |= 1
			}
			if tr {
				c |= 2
			}
			if br {
				c |= 4
			}
			if bl {
				c |= 8
			}
			if c == 0 || c == 15 {
				continue
			}
			x2, y2 := int32(2*cx), int32(2*cy)
			T, R, B, L := hpt{x2 + 2, y2 + 1}, hpt{x2 + 3, y2 + 2}, hpt{x2 + 2, y2 + 3}, hpt{x2 + 1, y2 + 2}
			pTL, pTR, pBR, pBL := hpt{x2 + 1, y2 + 1}, hpt{x2 + 3, y2 + 1}, hpt{x2 + 3, y2 + 3}, hpt{x2 + 1, y2 + 3}
			mid := hpt{x2 + 2, y2 + 2}
			// fillPt returns a filled corner, or the cell's centre when the segment cuts off an empty corner.
			pick := func(corner hpt, filled bool, opposite hpt) hpt {
				if filled {
					return corner
				}
				return opposite
			}
			switch c {
			case 1, 14:
				add(T, L, pick(pTL, tl, pBR))
			case 2, 13:
				add(T, R, pick(pTR, tr, pBL))
			case 4, 11:
				add(R, B, pick(pBR, br, pTL))
			case 8, 7:
				add(B, L, pick(pBL, bl, pTR))
			case 3, 12:
				add(L, R, pick(pTL, tl, pBL))
			case 6, 9:
				add(T, B, pick(pTR, tr, pTL))
			case 5:
				// Top left and bottom right filled: cut off the two empty corners, keeping the filled ones joined.
				add(T, R, mid)
				add(B, L, mid)
			case 10:
				add(T, L, mid)
				add(R, B, mid)
			}
		}
	}
	seen := map[int64]bool{}
	var loops [][]hpt
	for _, s := range starts {
		if seen[s.key()] {
			continue
		}
		var loop []hpt
		for p := s; !seen[p.key()]; p = next[p.key()] {
			seen[p.key()] = true
			loop = append(loop, p)
		}
		if l := dropCollinear(loop); len(l) >= 3 {
			loops = append(loops, l)
		}
	}
	return loops
}

// dropCollinear removes the vertices of a closed loop that lie on the line through their neighbours, pointing on.
func dropCollinear(loop []hpt) []hpt {
	n := len(loop)
	if n < 3 {
		return loop
	}
	out := make([]hpt, 0, n)
	for i := range n {
		a, b, c := loop[(i+n-1)%n], loop[i], loop[(i+1)%n]
		cr := int64(b.x-a.x)*int64(c.y-b.y) - int64(b.y-a.y)*int64(c.x-b.x)
		if cr != 0 {
			out = append(out, b)
		}
	}
	return out
}

func toPixels(loop []hpt) []Vec {
	out := make([]Vec, len(loop))
	for i, p := range loop {
		out[i] = Vec{float64(p.x) / 2, float64(p.y) / 2}
	}
	return out
}

// signedArea is the shoelace area, positive for a loop clockwise on screen (y down), as traceLoops orients outer boundaries.
func signedArea(p []Vec) float64 {
	s := 0.0
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		s += a[0]*b[1] - a[1]*b[0]
	}
	return s / 2
}

// cross is (a - o) x (b - o): positive when b lies on the filled side of the edge o -> a of a positively oriented loop.
func cross(o, a, b Vec) float64 {
	return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
}

// insideLoop reports whether p lies inside the closed loop by the even-odd rule.
func insideLoop(loop []Vec, p Vec) bool {
	in := false
	for i, j := 0, len(loop)-1; i < len(loop); j, i = i, i+1 {
		a, b := loop[i], loop[j]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

// rawIsland is an outer loop with the holes inside it, in pixels.
type rawIsland struct {
	outer []Vec
	holes [][]Vec
}

// islands traces the mask and groups its loops into islands, dropping loops (and the holes of a dropped island) of less than minArea square pixels and returning the dropped islands as specks. Islands and specks come in the order of their first contour point, row by row from the top left.
func islands(mask []bool, w, h int, minArea float64) ([]rawIsland, []Speck) {
	var outs []rawIsland
	var outArea []float64
	var holes [][]Vec
	var specks []Speck
	for _, l := range traceLoops(mask, w, h) {
		p := toPixels(l)
		a := signedArea(p)
		if a > 0 && a < minArea {
			x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			for _, q := range p {
				x0, y0, x1, y1 = min(x0, q[0]), min(y0, q[1]), max(x1, q[0]), max(y1, q[1])
			}
			specks = append(specks, Speck{Area: a, Center: [2]float64{(x0 + x1) / 2, (y0 + y1) / 2}})
		}
		if math.Abs(a) < minArea || a == 0 {
			continue
		}
		if a > 0 {
			outs = append(outs, rawIsland{outer: p})
			outArea = append(outArea, a)
		} else {
			holes = append(holes, p)
		}
	}
	for _, hole := range holes {
		best := -1
		for i, o := range outs {
			if (best < 0 || outArea[i] < outArea[best]) && insideLoop(o.outer, hole[0]) {
				best = i
			}
		}
		if best >= 0 {
			outs[best].holes = append(outs[best].holes, hole)
		}
	}
	return outs, specks
}
