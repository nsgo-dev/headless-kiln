package cadlay

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/coverlay"
)

// meridians is how many lines a curved patch is read along.
const meridians = 96

// Chart is a patch unrolled: x runs level along its rows, y up from row to row.
type Chart struct {
	id int
	p  *Patch
	// A flat patch has axes a, s and n, lies at d along n and is what its outlines hold.
	a, s, n vec
	d       float64
	Region  [][]cadcore.Vec2
	// A curved one is a map, closed when it goes all the way round. Crossed rows run up its meridians, and sign turns its normal outwards.
	m               *coverlay.Map
	closed, crossed bool
	sign            float64
	// lo and hi are the y it reaches and wide its length along a row.
	lo, hi, wide float64
	// left and right are the turns to the walls beside it at its two ends, as turnsAt gives them, and the walls' numbers.
	left, right   turn
	leftO, rightO int
	// o and axis are what a closed map goes round, and holes the solids over the openings of a map, once bored.
	o, axis vec
	holes   []*cadcore.PolyMesh
	bored   bool
}

// turn is how a wall meets the one beside it.
type turn int

const (
	free turn = iota
	outer
	inner
)

// newChart unrolls patch id of ps with its rows climbing along up as nearly as it allows. ok is false when it has no extent that way.
func newChart(ps []Patch, id int, up vec) (*Chart, bool) {
	p := &ps[id]
	c := &Chart{id: id, p: p, sign: 1, leftO: -1, rightO: -1}
	if !p.flat {
		if c.round(up) {
			return c, true
		}
	}
	c.n = p.mean.Norm()
	c.s = up.Sub(c.n.Scale(up.Dot(c.n)))
	if c.s.Len() < .15 {
		// What lies flat has its rows go back, and what up points along has them go up.
		c.s = vec{Z: -1}
		if math.Abs(up.Y) < .5 {
			c.s = vec{Y: 1}
		}
		c.s = c.s.Sub(c.n.Scale(c.s.Dot(c.n)))
	}
	c.s = c.s.Norm()
	c.a = c.s.Cross(c.n)
	if !p.flat {
		return c, c.slope()
	}
	c.lo, c.hi = span(p.verts, c.s)
	xl, xr := span(p.verts, c.a)
	c.d, c.wide = p.verts[0].Dot(c.n), xr-xl
	eps := 1e-5 * (c.wide + c.hi - c.lo)
	for _, l := range p.Loops {
		ring := make([]cadcore.Vec2, len(l))
		for i, r := range l {
			ring[i] = cadcore.Vec2{X: r.A.Dot(c.a), Y: r.A.Dot(c.s)}
			upright := math.Abs(r.B.Dot(c.a)-ring[i].X) < eps
			if !upright || r.Other < 0 || r.N.Dot(r.OtherN) > .35 {
				continue
			}
			t := inner
			if r.OtherN.Dot(r.B.Add(r.A).Scale(.5).Sub(c.middle())) > 0 {
				t = outer
			}
			switch {
			case ring[i].X < xl+eps:
				c.left, c.leftO = t, r.Other
			case ring[i].X > xr-eps:
				c.right, c.rightO = t, r.Other
			}
		}
		c.Region = append(c.Region, ring)
	}
	// The ring that reaches furthest is the outline, the others are openings.
	slices.SortStableFunc(c.Region, func(a, b []cadcore.Vec2) int {
		return int(math.Copysign(1, math.Abs(area2(b))-math.Abs(area2(a))))
	})
	return c, c.wide > 0 && c.hi > c.lo && len(c.Region) > 0
}

func (c *Chart) middle() vec {
	b := cadcore.EmptyBBox()
	for _, v := range c.p.verts {
		b.Expand(v)
	}
	return b.Center()
}

func span(vs []vec, d vec) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range vs {
		lo, hi = min(lo, v.Dot(d)), max(hi, v.Dot(d))
	}
	return lo, hi
}

func area2(r []cadcore.Vec2) float64 {
	sum := 0.0
	for i, p := range r {
		sum += p.Cross(r[(i+1)%len(r)])
	}
	return sum / 2
}

// round reads a patch that goes all the way round an axis, one through the middle of one of its rims.
func (c *Chart) round(up vec) bool {
	p := c.p
	type axis struct {
		o, d vec
		rim  *notched
	}
	var try []axis
	for _, l := range p.Loops {
		if r, ok := notch(l); ok {
			try = append(try, axis{r.o, r.n, &r})
			continue
		}
		var mid, sum vec
		for _, r := range l {
			mid = mid.Add(r.A.Scale(1 / float64(len(l))))
		}
		for _, r := range l {
			sum = sum.Add(r.A.Sub(mid).Cross(r.B.Sub(mid)))
		}
		try = append(try, axis{mid, sum.Norm(), nil})
	}
	for _, ax := range try {
		d := ax.d
		if d.Y < -1e-6 || math.Abs(d.Y) <= 1e-6 && d.X+d.Z < 0 {
			d = d.Neg()
		}
		// On every side of the axis the faces look away from it, or on every side towards it.
		u := across(vec{Z: 1}, d)
		if math.Abs(d.Z) > .9 {
			u = across(vec{Y: 1}, d)
		}
		v := d.Cross(u)
		const sectors = 12
		var out, all [sectors]float64
		for _, f := range p.faces {
			// A facet counts for every sector a side of it crosses.
			for i, q := range f.pts {
				e := f.pts[(i+1)%len(f.pts)]
				for k := range 4 {
					r := q.Lerp(e, float64(k)/4).Sub(ax.o)
					r = r.Sub(d.Scale(r.Dot(d)))
					if r.Len() == 0 {
						continue
					}
					at := math.Atan2(r.Dot(v), r.Dot(u)) / (2 * math.Pi)
					s := int((at-math.Floor(at))*sectors) % sectors
					out[s], all[s] = out[s]+f.n.Dot(r.Norm()), all[s]+1
				}
			}
		}
		least, most := math.Inf(1), math.Inf(-1)
		for s := range out {
			if all[s] == 0 {
				least, most = -1, 1
				break
			}
			least, most = min(least, out[s]/all[s]), max(most, out[s]/all[s])
		}
		if least < .2 && most > -.2 {
			continue
		}
		c.o, c.axis = ax.o, d
		c.closed, c.m = true, &coverlay.Map{Ms: make([]coverlay.Meridian, meridians)}
		// The middle of a rim that an opening breaks into is an estimate, and the tip of a dome may lie a hair behind it.
		behind := 0.0
		if ax.rim != nil {
			behind = 1e-3
		}
		for k := range c.m.Ms {
			th := 2 * math.Pi * float64(k) / meridians
			r := u.Scale(math.Cos(th)).Add(v.Scale(math.Sin(th)))
			c.m.Ms[k] = p.slice(ax.o, r.Cross(d), d, r, behind)
		}
		if ax.rim != nil {
			ax.rim.mend(c.m.Ms, d)
		}
		if most < 0 {
			c.sign = -1
		}
		c.crossed = math.Abs(up.Dot(d)) < .5 && up.Y < .5
		return c.measure()
	}
	return false
}

// slope reads a curved patch that does not close, such as a roof with flared eaves, along lines side by side.
func (c *Chart) slope() bool {
	lo, hi := span(c.p.verts, c.a)
	if !(hi > lo) {
		return false
	}
	c.m = &coverlay.Map{Ms: make([]coverlay.Meridian, meridians+1), Open: true}
	at := func(k int) float64 { return min(max(float64(k)/meridians, 1e-5), 1-1e-5) }
	for k := range c.m.Ms {
		c.m.Ms[k] = c.p.slice(c.a.Scale(lo+(hi-lo)*at(k)), c.a, c.s, vec{}, 0)
	}
	whole := func(m coverlay.Meridian, g gable) bool {
		return len(m.P) > 1 && m.Length() > .97*g.head.Sub(g.foot).Len()
	}
	left, right, ok := c.ends()
	if !ok || whole(c.m.Ms[0], left) && whole(c.m.Ms[meridians], right) {
		return c.measure()
	}
	// A line straight up the slope runs into an end that leans, if only by a hair, and rows squeezed between the two would fold: these go from one end to the other.
	for k := range c.m.Ms {
		g := gable{left.foot.Lerp(right.foot, at(k)), left.head.Lerp(right.head, at(k)), left.n.Lerp(right.n, at(k))}
		side := g.head.Sub(g.foot).Norm()
		// An end that bulges leaves the outermost lines in pieces, and measure gives them their neighbour's.
		if c.m.Ms[k] = c.p.slice(g.foot, across(g.n, side), side, vec{}, 0); !whole(c.m.Ms[k], g) {
			c.m.Ms[k] = coverlay.Meridian{}
		}
	}
	return c.measure()
}

// gable is an end of an open patch, from its foot to its head, and the normal of the plane it lies in, which looks along the rows.
type gable struct{ foot, head, n vec }

// ends are the left and the right end of an open patch. ok is false for one that comes to a point, which has no two.
func (c *Chart) ends() (left, right gable, ok bool) {
	var ring []vec
	longest := 0.0
	for _, l := range c.p.Loops {
		sum := 0.0
		pts := make([]vec, len(l))
		for i, r := range l {
			pts[i] = r.A
			sum += r.B.Sub(r.A).Len()
		}
		if sum > longest {
			ring, longest = pts, sum
		}
	}
	if len(ring) < 4 {
		return left, right, false
	}
	x0, x1 := span(ring, c.a)
	y0, y1 := span(ring, c.s)
	if !(x1 > x0 && y1 > y0) {
		return left, right, false
	}
	// The corners reach farthest along the diagonals.
	corner := func(x, y float64) int {
		best, most := 0, math.Inf(-1)
		for i, p := range ring {
			if d := x*(p.Dot(c.a)-x0)/(x1-x0) + y*(p.Dot(c.s)-y0)/(y1-y0); d > most {
				best, most = i, d
			}
		}
		return best
	}
	end := func(from, to int) gable {
		a, b := ring[from], ring[to]
		var sum vec
		for i := from; i != to; i = (i + 1) % len(ring) {
			sum = sum.Add(ring[i].Sub(a).Cross(ring[(i+1)%len(ring)].Sub(a)))
		}
		// A straight end leaves its plane open, and one square to the slope is as good as any.
		if d := b.Sub(a); sum.Len() < .02*d.LenSq() {
			sum = d.Cross(c.n)
		}
		n := sum.Norm()
		if n.Dot(c.a) < 0 {
			n = n.Neg()
		}
		return gable{a, b, n}
	}
	bl, br, tr, tl := corner(-1, -1), corner(1, -1), corner(1, 1), corner(-1, 1)
	left, right = end(tl, bl), end(br, tr)
	left.foot, left.head = left.head, left.foot
	foot, head := right.foot.Sub(left.foot).Dot(c.a), right.head.Sub(left.head).Dot(c.a)
	return left, right, min(foot, head) > .25*max(foot, head)
}

// measure finishes a map: meridians that met nothing take their neighbour's, and the mean length follows.
func (c *Chart) measure() bool {
	ms := c.m.Ms
	first := slices.IndexFunc(ms, func(m coverlay.Meridian) bool { return len(m.P) > 1 })
	if first < 0 {
		return false
	}
	last, sum := ms[first], 0.0
	for k := range ms {
		if len(ms[k].P) < 2 {
			ms[k] = last
		}
		last = ms[k]
		sum += ms[k].Length()
	}
	c.m.Mean = sum / float64(len(ms))
	turn := 1.0
	if c.closed {
		turn = 2 * math.Pi
	}
	// The sign that turns the map's normal outwards is right at most places.
	votes := 0.0
	if !c.closed {
		for k := range 5 {
			_, n := c.at(turn*(.1+.2*float64(k)), .5)
			votes += n.Dot(c.p.mean)
		}
	} else {
		ring := c.m.At(0, .5)
		_, n := c.at(0, .5)
		out := point(ring).Sub(point(c.m.At(math.Pi, .5)))
		votes = n.Dot(out) * c.sign
		c.sign = 1
	}
	if votes < 0 {
		c.sign = -1
	}
	r := c.m.Ring(0, turn, .5, c.closed)
	c.wide, c.lo, c.hi = r.Length(), 0, c.m.Mean
	if c.crossed {
		c.wide, c.hi = c.hi, c.wide
	}
	return c.wide > 0 && c.hi > 0
}

// slice is the line on which the plane through o with normal m meets the patch, in order along up; only on the side r points to when it has a length, and as little past o as the fraction behind of the patch.
func (p *Patch) slice(o, m, up, r vec, behind float64) coverlay.Meridian {
	size := 0.0
	for _, v := range p.verts {
		size = max(size, v.Sub(o).Len())
	}
	// A hair to the side, or the plane would run through corners and along edges.
	o = o.Add(m.Scale(1.37e-7 * size))
	var pts []vec
	for _, f := range p.faces {
		for i, a := range f.pts {
			b := f.pts[(i+1)%len(f.pts)]
			da, db := a.Sub(o).Dot(m), b.Sub(o).Dot(m)
			if da > 0 == (db > 0) {
				continue
			}
			q := a.Lerp(b, da/(da-db))
			if r.Len() > 0 && q.Sub(o).Dot(r) <= -behind*size {
				continue
			}
			pts = append(pts, q)
		}
	}
	slices.SortStableFunc(pts, func(a, b vec) int {
		switch d := a.Dot(up) - b.Dot(up); {
		case d < 0:
			return -1
		case d > 0:
			return 1
		}
		return 0
	})
	var out coverlay.Meridian
	for _, q := range pts {
		at := [3]float64{q.X, q.Y, q.Z}
		if n := len(out.P); n > 0 {
			step := q.Sub(point(out.P[n-1])).Len()
			if step < 1e-6*size {
				continue
			}
			out.Cum = append(out.Cum, out.Cum[n-1]+step)
		} else {
			out.Cum = append(out.Cum, 0)
		}
		out.P = append(out.P, at)
	}
	return out
}

// bore is a convex solid over each opening of a curved patch, reaching far to both sides of it.
func (c *Chart) bore(far float64) []*cadcore.PolyMesh {
	if c.m == nil {
		return nil
	}
	length := func(r []Rim) (sum float64) {
		for _, e := range r {
			sum += e.B.Sub(e.A).Len()
		}
		return sum
	}
	longest := 0.0
	for _, r := range c.p.Loops {
		longest = max(longest, length(r))
	}
	var out []*cadcore.PolyMesh
	for i, r := range c.p.Loops {
		if r, ok := notch(c.p.Loops[i]); ok && c.closed {
			out = append(out, r.hulls(c.p.Loops[i], far)...)
			continue
		}
		if c.closed {
			// A rim goes round the axis, an opening beside it.
			turn := 0.0
			for _, e := range r {
				a, b := across(e.A.Sub(c.o), c.axis), across(e.B.Sub(c.o), c.axis)
				turn += math.Atan2(a.Cross(b).Dot(c.axis), a.Dot(b))
			}
			if math.Abs(turn) > math.Pi {
				continue
			}
		} else if length(r) == longest {
			continue
		}
		m := cadcore.NewPolyMesh()
		for _, e := range r {
			m.AddVert(e.A.Add(e.N.Scale(far)))
			m.AddVert(e.A.Sub(e.N.Scale(far)))
		}
		if h, err := cadcore.Hull([]*cadcore.PolyMesh{m}); err == nil {
			out = append(out, h)
		}
	}
	return out
}

func point(a [3]float64) vec { return vec{X: a[0], Y: a[1], Z: a[2]} }

// across is the unit part of v square to the unit vector n.
func across(v, n vec) vec { return v.Sub(n.Scale(v.Dot(n))).Norm() }

// on is the map's point at place x across and fraction w up, run on straight beyond both ends.
func (c *Chart) on(x, w float64) vec {
	if w > 1 {
		end := point(c.m.At(x, 1))
		return end.Add(end.Sub(point(c.m.At(x, .97))).Scale((w - 1) / .03))
	}
	if c.m.Open && (x < 0 || x > 1) {
		e := min(max(x, 0), 1)
		end, in := point(c.m.At(e, w)), point(c.m.At(.97*e+.015, w))
		return end.Add(end.Sub(in).Scale(math.Abs(x-e) / math.Abs(e-.97*e-.015)))
	}
	return point(c.m.At(x, w))
}

// at is a point of a curved patch and its outward normal, read over a fiftieth of the patch so that facets do not show in it.
func (c *Chart) at(x, w float64) (p, n vec) {
	dx := .02
	if c.closed {
		dx *= 2 * math.Pi
	}
	tx := c.on(x+dx, w).Sub(c.on(x-dx, w))
	ty := c.on(x, w+.02).Sub(c.on(x, w-.02))
	return c.on(x, w), tx.Cross(ty).Norm().Scale(c.sign)
}

// row is one course of a chart from x0 to x1, going round when closed: at is the surface at x along it and y, and the normal there.
type row struct {
	x0, x1 float64
	closed bool
	at     func(x, y float64) (p, n vec)
}

// row is the course whose middle is at y.
func (c *Chart) row(y float64) row {
	switch {
	case c.m == nil:
		x0, x1 := span(c.p.verts, c.a)
		return row{x0, x1, false, func(x, y float64) (vec, vec) {
			return c.a.Scale(x).Add(c.s.Scale(y)).Add(c.n.Scale(c.d)), c.n
		}}
	case c.crossed:
		ring := c.m.Ring(0, 2*math.Pi, .5, true)
		return row{0, c.wide, false, func(x, y float64) (vec, vec) { return c.at(ring.Azimuth(y), x/c.wide) }}
	}
	turn := 1.0
	if c.closed {
		turn = 2 * math.Pi
	}
	ring := c.m.Ring(0, turn, y/c.m.Mean, c.closed)
	l := ring.Length()
	return row{0, l, c.closed, func(x, y float64) (vec, vec) {
		az := ring.Azimuth(x)
		if !c.closed {
			az = ring.Azimuth(min(max(x, 0), l)) + (x-min(max(x, 0), l))/l
		}
		return c.at(az, y/c.m.Mean)
	}}
}
