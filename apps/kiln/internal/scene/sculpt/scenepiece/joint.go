package scenepiece

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// jointGap is the width of the joint cut between two plates, in the sum of their thicknesses, jointCells how many cells of the grid a cut outline is traced on span the plate's longer side, and jointTrue how far the traced outline may stray, in thicknesses.
const (
	jointGap   = .03
	jointCells = 64
	jointTrue  = .02
	// stripWide is the width over the length up to which what two plates share counts as a strip, and stripOn how far past the strip's ends the joint goes on, in its length.
	stripWide = .4
	stripOn   = .1
)

// rival is a plate beside another, or its reflection across flip, -1 for the plate itself, and the box it fills.
type rival struct {
	cp     *scenesculpt.CompiledPrim
	flip   int
	lo, hi [3]float64
}

// CutJoints cuts the plates of prims that lie edge to edge in one group where they run into each other, along the middle of what they share, so that two of them meet in an even joint. Left to cross, the one that shows would change from triangle to triangle along their rims. Plates of different groups may lie over each other, as the rim of a shell does over the plates above it.
func CutJoints(prims []scenesculpt.CompiledPrim) {
	var all []rival
	var at []int
	for i := range prims {
		cp := &prims[i]
		if !cp.Edge || cp.Panel == nil {
			continue
		}
		r := rival{cp: cp, flip: -1}
		r.lo, r.hi = scenesculpt.PrimBounds(cp)
		at, all = append(at, len(all)), append(all, r)
		if cp.MirrorAxis != "" {
			a := scenesculpt.AxisIdx(cp.MirrorAxis)
			r.flip, r.lo[a], r.hi[a] = a, -r.hi[a], -r.lo[a]
			all = append(all, r)
		}
	}
	cut := make([][][2]float64, len(at))
	scenesculpt.Parallel(len(at), func(k int) {
		own := &all[at[k]]
		var near []rival
		for o := range all {
			if o != at[k] && all[o].cp.Group == own.cp.Group && touch(own.lo, own.hi, all[o].lo, all[o].hi) {
				near = append(near, all[o])
			}
		}
		if len(near) > 0 {
			cut[k] = cutOutline(own, near)
		}
	})
	for k, poly := range cut {
		if poly != nil {
			pn := all[at[k]].cp.Panel
			pn.Poly = poly
			pn.Bounds()
		}
	}
}

// within is how far p lies inside the outline of the plate, less where it is further off the sheet than another plate beside it can be.
func (r *rival) within(p [3]float64) float64 {
	if r.flip >= 0 {
		p[r.flip] = -p[r.flip]
	}
	in, off := r.cp.Inset(p)
	return min(in, 8*(1.5*scenesculpt.PrimThickness(r.cp)-math.Abs(off)))
}

// place is the point in the middle of the plate's sheet at (u, v) of its outline.
func (r *rival) place(u, v float64) [3]float64 {
	pn := r.cp.Panel
	p := scenesculpt.Scale3(pn.Place(u, v, 0), pn.Scale)
	if r.cp.Rotated {
		m := &r.cp.Rot
		p = [3]float64{scenecore3.Dot3(m[0], p), scenecore3.Dot3(m[1], p), scenecore3.Dot3(m[2], p)}
	}
	p = scenecore3.Vec3Add(p, r.cp.Pos)
	if r.flip >= 0 {
		p[r.flip] = -p[r.flip]
	}
	return p
}

// rimIn is where the longest stretch of the plate's rim inside plate o begins and ends, in steps no longer than step.
func (r *rival) rimIn(o *rival, step float64) (from, to [3]float64, ok bool) {
	type run struct {
		from, to [3]float64
		long     float64
	}
	var runs []run
	poly := r.cp.Panel.Poly
	first := o.within(r.place(poly[len(poly)-1][0], poly[len(poly)-1][1])) > 0
	was := first
	for k, b := range poly {
		a := poly[(k+len(poly)-1)%len(poly)]
		at := func(t float64) [3]float64 { return r.place(a[0]+t*(b[0]-a[0]), a[1]+t*(b[1]-a[1])) }
		n := int(math.Hypot(b[0]-a[0], b[1]-a[1])*r.cp.Panel.Scale/step) + 1
		p := at(0)
		for i := 1; i <= n; i++ {
			t := float64(i) / float64(n)
			q := at(t)
			is := o.within(q) > 0
			edge := q
			if is != was {
				lo, hi := t-1/float64(n), t
				for range 12 {
					if mid := (lo + hi) / 2; (o.within(at(mid)) > 0) == was {
						lo = mid
					} else {
						hi = mid
					}
				}
				edge = at(hi)
			}
			switch {
			case is && (!was || len(runs) == 0):
				start := edge
				if was {
					start = p
				}
				runs = append(runs, run{start, q, scenesculpt.Dist3(start, q)})
			case was && len(runs) == 0:
				runs = append(runs, run{p, edge, scenesculpt.Dist3(p, edge)})
			case was:
				l := &runs[len(runs)-1]
				l.to, l.long = edge, l.long+scenesculpt.Dist3(p, edge)
			}
			p, was = q, is
		}
	}
	if n := len(runs); first && was && n > 1 {
		// The first stretch goes on from the last.
		runs[0].from, runs[0].long = runs[n-1].from, runs[0].long+runs[n-1].long
		runs = runs[:n-1]
	}
	best := run{}
	for _, l := range runs {
		if l.long > best.long {
			best = l
		}
	}
	return best.from, best.to, best.long > 0
}

// meeting is a plate that own runs into: the joint runs through at, side is the direction across it into own, and on is how far past the other's rim it goes on.
type meeting struct {
	*rival
	at, side [3]float64
	gap, on  float64
}

// meet is the joint of own and o. It runs along what they share where that is a strip, as between two sides that overlap, and from one point where their rims cross to the other where it is as wide as long, as at a corner; where their edges run on in one line, those points are the middles of what they share of it.
func (own *rival) meet(o *rival, step float64) (m meeting, ok bool) {
	a, b, one := own.rimIn(o, step)
	c, d, two := o.rimIn(own, step)
	if !one || !two {
		return m, false
	}
	if scenesculpt.Dist3(a, c)+scenesculpt.Dist3(b, d) < scenesculpt.Dist3(a, d)+scenesculpt.Dist3(b, c) {
		c, d = d, c
	}
	p, q := scenesculpt.Scale3(scenecore3.Vec3Add(a, d), .5), scenesculpt.Scale3(scenecore3.Vec3Add(b, c), .5)
	m.at = scenesculpt.Scale3(scenecore3.Vec3Add(p, q), .5)
	along := scenecore3.Sub3(q, p)
	if st, ok := own.shared(o); ok {
		// From a strip half as wide as long on, the joint turns into the line between the crossings.
		if long := scenesculpt.Norm3(along); long > 0 {
			along = scenesculpt.Scale3(along, 1/long)
		}
		if scenecore3.Dot3(along, st.along) < 0 {
			st.along = scenesculpt.Scale3(st.along, -1)
		}
		w := 1 - scenesculpt.ClampF64((st.wide-stripWide)/(stripWide/2), 0, 1)
		along = scenecore3.Vec3Add(scenesculpt.Scale3(along, 1-w), scenesculpt.Scale3(st.along, w))
		m.at = scenecore3.Vec3Add(scenesculpt.Scale3(m.at, 1-w), scenesculpt.Scale3(st.middle, w))
		m.on = w * stripOn * st.long
	}
	side := scenecore3.Cross3(own.out(m.at), along)
	l := scenesculpt.Norm3(side)
	if !(l > 1e-12) {
		return m, false
	}
	if scenecore3.Dot3(side, scenecore3.Sub3(own.middle(), o.middle())) < 0 {
		l = -l
	}
	m.rival, m.side = o, scenesculpt.Scale3(side, 1/l)
	m.gap = jointGap * (scenesculpt.PrimThickness(own.cp) + scenesculpt.PrimThickness(o.cp))
	return m, true
}

// strip is what two plates share: its middle, the direction it is longest in, how long it is, and its width over its length.
type strip struct {
	middle, along [3]float64
	long, wide    float64
}

// shared measures what the two plates share on a grid over each of them, so that both find the same.
func (own *rival) shared(o *rival) (st strip, ok bool) {
	var n float64
	var sum [3]float64
	var sq [3][3]float64
	from := own.middle()
	for _, pair := range [2][2]*rival{{own, o}, {o, own}} {
		lo, hi := pair[0].span()
		cell := max(hi[0]-lo[0], hi[1]-lo[1]) / jointCells
		area := cell * pair[0].cp.Panel.Scale
		area *= area
		for v := lo[1] + cell/2; v < hi[1]; v += cell {
			for u := lo[0] + cell/2; u < hi[0]; u += cell {
				p := pair[0].place(u, v)
				if pair[1].within(p) <= 0 || pair[0].within(p) <= 0 {
					continue
				}
				p = scenecore3.Sub3(p, from)
				n += area
				for a := range 3 {
					sum[a] += area * p[a]
					for b := range 3 {
						sq[a][b] += area * p[a] * p[b]
					}
				}
			}
		}
	}
	if n == 0 {
		return st, false
	}
	mid := scenesculpt.Scale3(sum, 1/n)
	for a := range 3 {
		for b := range 3 {
			sq[a][b] = sq[a][b]/n - mid[a]*mid[b]
		}
	}
	vals, vecs := scenesculpt.JacobiEigen3(sq)
	first, second := 0, 0
	for k := range 3 {
		if vals[k] > vals[first] {
			first = k
		}
	}
	second = (first + 1) % 3
	if k := (first + 2) % 3; vals[k] > vals[second] {
		second = k
	}
	if !(vals[first] > 0) {
		return st, false
	}
	// A line of length l spreads by l²/12.
	st = strip{middle: scenecore3.Vec3Add(from, mid), along: [3]float64{vecs[0][first], vecs[1][first], vecs[2][first]}, long: math.Sqrt(12 * vals[first]), wide: math.Sqrt(max(vals[second], 0) / vals[first])}
	return st, true
}

// middle is the middle of the plate's outline on its sheet.
func (r *rival) middle() [3]float64 {
	lo, hi := r.span()
	return r.place((lo[0]+hi[0])/2, (lo[1]+hi[1])/2)
}

// span is the rectangle round the plate's outline.
func (r *rival) span() (lo, hi [2]float64) {
	lo, hi = r.cp.Panel.Poly[0], r.cp.Panel.Poly[0]
	for _, c := range r.cp.Panel.Poly {
		for a := range 2 {
			lo[a], hi[a] = min(lo[a], c[a]), max(hi[a], c[a])
		}
	}
	return lo, hi
}

// out is a direction straight off the sheet of the plate, which is not a reflection, at p.
func (r *rival) out(p [3]float64) (n [3]float64) {
	_, off := r.cp.Inset(p)
	h := .1 * scenesculpt.PrimThickness(r.cp)
	for a := range n {
		q := p
		q[a] += h
		_, o := r.cp.Inset(q)
		n[a] = (o - off) / h
	}
	return n
}

// cutOutline is the outline of plate own cut where it runs into those of near, or nil where it meets none of them.
func cutOutline(own *rival, near []rival) [][2]float64 {
	pn := own.cp.Panel
	lo, hi := own.span()
	cell := max(hi[0]-lo[0], hi[1]-lo[1]) / jointCells
	step := cell * pn.Scale
	var meets []meeting
	for i := range near {
		if m, ok := own.meet(&near[i], step); ok {
			meets = append(meets, m)
		}
	}
	if len(meets) == 0 {
		return nil
	}
	nu, nv := int((hi[0]-lo[0])/cell)+4, int((hi[1]-lo[1])/cell)+4
	place := func(i, j int) [2]float64 {
		return [2]float64{lo[0] + (float64(i)-1)*cell, lo[1] + (float64(j)-1)*cell}
	}
	val := make([]float64, nu*nv)
	for j := range nv {
		for i := range nu {
			uv := place(i, j)
			p := own.place(uv[0], uv[1])
			d, _ := own.cp.Inset(p)
			if d > -2*step {
				for k := range meets {
					m := &meets[k]
					// Well beyond the other's rim the plate is whole.
					d = min(d, max(-m.within(p)-m.gap-m.on, scenecore3.Dot3(scenecore3.Sub3(p, m.at), m.side)-m.gap/2))
				}
			}
			val[j*nu+i] = d
		}
	}
	return simpler(longest(trace(val, nu, nv, place)), jointTrue*scenesculpt.PrimThickness(own.cp)/pn.Scale)
}

// trace is the loops around where val, given on a grid of nu by nv points, is positive, each counter-clockwise.
func trace(val []float64, nu, nv int, place func(i, j int) [2]float64) [][][2]float64 {
	// An edge of the grid is known by its lower point and its direction, and every crossed one starts one segment, which keeps the positive side on its left.
	type edge struct{ i, j, dir int }
	next := make(map[edge]edge)
	var starts []edge
	at := func(i, j int) float64 { return val[j*nu+i] }
	for j := range nv - 1 {
		for i := range nu - 1 {
			c := [4]bool{at(i, j) > 0, at(i+1, j) > 0, at(i+1, j+1) > 0, at(i, j+1) > 0}
			sides := [4]edge{{i, j, 0}, {i + 1, j, 1}, {i, j + 1, 0}, {i, j, 1}}
			// Going round the cell, the line enters where the positive corners end and leaves where they start.
			var from, to []edge
			for k := range 4 {
				switch a, b := c[k], c[(k+1)%4]; {
				case a && !b:
					from = append(from, sides[k])
				case !a && b:
					to = append(to, sides[k])
				}
			}
			for k := range from {
				// A saddle's two lines each cut off one positive corner.
				o := to[k]
				if len(from) == 2 && c[0] {
					o = to[1-k]
				}
				next[from[k]] = o
				starts = append(starts, from[k])
			}
		}
	}
	point := func(e edge) [2]float64 {
		i, j := e.i+1-e.dir, e.j+e.dir
		a, b := at(e.i, e.j), at(i, j)
		t := a / (a - b)
		p, q := place(e.i, e.j), place(i, j)
		return [2]float64{p[0] + t*(q[0]-p[0]), p[1] + t*(q[1]-p[1])}
	}
	var loops [][][2]float64
	for _, s := range starts {
		var loop [][2]float64
		for e := s; ; {
			to, ok := next[e]
			if !ok {
				break
			}
			delete(next, e)
			loop, e = append(loop, point(e)), to
		}
		if len(loop) > 2 {
			loops = append(loops, loop)
		}
	}
	return loops
}

// longest is the loop round the largest area, nil without any.
func longest(loops [][][2]float64) [][2]float64 {
	var best [][2]float64
	most := 0.0
	for _, l := range loops {
		area := 0.0
		for k, b := range l {
			a := l[(k+len(l)-1)%len(l)]
			area += a[0]*b[1] - b[0]*a[1]
		}
		if area > most {
			best, most = l, area
		}
	}
	return best
}

// simpler is the closed line l without the points that lie within tol of it, or nil where less than a triangle is left.
func simpler(l [][2]float64, tol float64) [][2]float64 {
	if len(l) < 3 {
		return nil
	}
	// It starts from the two points farthest apart across the first, which are corners.
	far := func(from int) int {
		best, most := from, 0.0
		for k, p := range l {
			if d := math.Hypot(p[0]-l[from][0], p[1]-l[from][1]); d > most {
				best, most = k, d
			}
		}
		return best
	}
	a := far(0)
	b := far(a)
	keep := make([]bool, len(l))
	keep[a], keep[b] = true, true
	var split func(from, to int)
	split = func(from, to int) {
		n := (to - from + len(l)) % len(l)
		p, q := l[from], l[to]
		dx, dy := q[0]-p[0], q[1]-p[1]
		e2 := dx*dx + dy*dy
		worst, most := -1, tol
		for k := 1; k < n; k++ {
			c := l[(from+k)%len(l)]
			t := scenesculpt.ClampF64(((c[0]-p[0])*dx+(c[1]-p[1])*dy)/e2, 0, 1)
			if d := math.Hypot(c[0]-p[0]-t*dx, c[1]-p[1]-t*dy); d > most {
				worst, most = (from+k)%len(l), d
			}
		}
		if worst >= 0 {
			keep[worst] = true
			split(from, worst)
			split(worst, to)
		}
	}
	split(a, b)
	split(b, a)
	var out [][2]float64
	for k, p := range l {
		if keep[k] {
			out = append(out, p)
		}
	}
	if len(out) < 3 {
		return nil
	}
	return out
}
