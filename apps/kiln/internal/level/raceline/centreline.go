package raceline

import (
	"math"
)

// centreline is the resampled track: its stations, the bound the line keeps within on each side, and the left and right bounds as closed polylines.
type centreline struct {
	f           []frame
	lap         float64
	bound       []float64
	left, right []vec
	// window is how many stations either side of a match project and rays search: three of the widest half widths, so a ray never reaches past the track's edges, while the far side of a figure eight's crossing stays out of reach.
	window int
}

func newCentreline(fs []frame, lap, margin, spacing float64) *centreline {
	n := len(fs)
	cl := &centreline{f: fs, lap: lap, bound: make([]float64, n), left: make([]vec, n), right: make([]vec, n)}
	widest := 0.0
	for i, f := range fs {
		cl.bound[i] = max(0, f.width/2-margin)
		cl.left[i] = f.pos.sub(f.right.scale(cl.bound[i]))
		cl.right[i] = f.pos.add(f.right.scale(cl.bound[i]))
		widest = max(widest, f.width/2)
	}
	cl.window = min(n/2-1, int(math.Ceil(3*widest/spacing))+4)
	return cl
}

// segLen is the length of centreline segment j, from station j to the next.
func (cl *centreline) segLen(j int) float64 {
	n := len(cl.f)
	if j == n-1 {
		return cl.lap - cl.f[j].s
	}
	return cl.f[j+1].s - cl.f[j].s
}

// at interpolates the centreline's frame, width and banking at parameter u of segment j; its tangent is the segment's own direction.
func (cl *centreline) at(j int, u float64) frame {
	n := len(cl.f)
	a, b := cl.f[j], cl.f[(j+1)%n]
	right := lerp(a.right, b.right, u)
	tan := b.pos.sub(a.pos).norm()
	right = right.sub(tan.scale(right.dot(tan))).norm()
	return frame{
		pos:   lerp(a.pos, b.pos, u),
		tan:   tan,
		right: right,
		up:    right.cross(tan).norm(),
		width: a.width + (b.width-a.width)*u,
		bank:  a.bank + (b.bank-a.bank)*u,
		s:     a.s + cl.segLen(j)*u,
	}
}

// project returns the centreline segment and parameter of the point nearest p among the segments within the window after hint, and a couple before it, so matches move forward around the lap as a line's stations do.
func (cl *centreline) project(p vec, hint int) (int, float64) {
	n := len(cl.f)
	bestJ, bestU, bestD := hint, 0.0, math.Inf(1)
	for d := -2; d <= cl.window; d++ {
		j := ((hint+d)%n + n) % n
		a, b := cl.f[j].pos, cl.f[(j+1)%n].pos
		ab := b.sub(a)
		u := 0.0
		if l2 := ab.dot(ab); l2 > 0 {
			u = min(max(p.sub(a).dot(ab)/l2, 0), 1)
		}
		if dist := p.sub(a.add(ab.scale(u))).length(); dist < bestD {
			bestJ, bestU, bestD = j, u, dist
		}
	}
	return bestJ, bestU
}

// crossing returns where the ray from q along dir crosses the closed polyline poly nearest q, as a signed distance along dir, searching poly's segments within the window around j. Both are flattened onto the plane through q normal to up, where the ray lies. ok is false when no segment crosses the ray's line.
func (cl *centreline) crossing(poly []vec, q, dir, up vec, j int) (float64, bool) {
	n := len(poly)
	fwd := up.cross(dir).norm()
	best, ok := 0.0, false
	for d := -cl.window; d <= cl.window; d++ {
		k := ((j+d)%n + n) % n
		a, b := poly[k].sub(q), poly[(k+1)%n].sub(q)
		ya, yb := a.dot(fwd), b.dot(fwd)
		if (ya > 0) == (yb > 0) || ya == yb {
			continue
		}
		xa, xb := a.dot(dir), b.dot(dir)
		x := xa + (xb-xa)*ya/(ya-yb)
		if !ok || math.Abs(x) < math.Abs(best) {
			best, ok = x, true
		}
	}
	return best, ok
}

// rays resamples the closed line p, which starts on the start/finish line, into as many stations evenly spaced by arc length, and returns each station's ray across the track (the line's own lateral direction, but the start/finish line's direction at station 0 so the line keeps starting there), the road's up, and the box each station may move in along its ray between the left and right bounds.
func (cl *centreline) rays(p []vec) (q, dir, up []vec, lo, hi []float64) {
	n := len(p)
	cum := make([]float64, n+1)
	for i := range n {
		cum[i+1] = cum[i] + p[(i+1)%n].sub(p[i]).length()
	}
	q = make([]vec, n)
	seg := 0
	for k := range n {
		s := cum[n] * float64(k) / float64(n)
		for seg < n-1 && cum[seg+1] <= s {
			seg++
		}
		u := 0.0
		if l := cum[seg+1] - cum[seg]; l > 0 {
			u = (s - cum[seg]) / l
		}
		q[k] = lerp(p[seg], p[(seg+1)%n], u)
	}
	dir, up = make([]vec, n), make([]vec, n)
	lo, hi = make([]float64, n), make([]float64, n)
	hint := 0
	for i := range n {
		j, u := cl.project(q[i], hint)
		hint = j
		f := cl.at(j, u)
		up[i] = f.up
		if i == 0 {
			dir[i] = cl.f[0].right
		} else {
			dir[i] = q[(i+1)%n].sub(q[i-1]).norm().cross(f.up).norm()
		}
		if x, ok := cl.crossing(cl.left, q[i], dir[i], up[i], j); ok {
			lo[i] = x
		}
		if x, ok := cl.crossing(cl.right, q[i], dir[i], up[i], j); ok {
			hi[i] = x
		}
	}
	return q, dir, up, lo, hi
}

// positions returns the stations' points.
func (cl *centreline) positions() []vec {
	out := make([]vec, len(cl.f))
	for i, f := range cl.f {
		out[i] = f.pos
	}
	return out
}
