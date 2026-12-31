package scenelodshell

import (
	"context"
	"math"
	"slices"
	"sync"
)

// node is a place the redrawn shell may have a ring: one of its own rings, or a corner where the lines of two strips meet beyond the narrow ones between them, which turns a bevel back into a sharp edge.
type node struct {
	// lo and hi are the first and the last ring the node stands for, the same one twice for a ring of the shell.
	lo, hi int
	pos    []Vec
	pole   bool
	// below and above say where in the strips on either side the node takes its attributes from; strip is -1 where the cap or the border of that end lies.
	below, above place
	// cut is how far the node lies from the rings it stands for.
	cut float64
}

// place is a spot in a strip: 0 at its lower ring, 1 at its upper one and beyond either past them.
type place struct {
	strip int
	t     float64
}

// Fit is one way to redraw a shell: the rings and columns it keeps.
type Fit struct {
	r     *Rings
	nodes []int32
	// pos holds the rings of nodes where ease moved them, nil where they stay.
	pos [][]Vec
	// columns are places along the ring, in columns of the source, ascending from the first; bulge is how much farther out than the source the corners between its sides lie, so the flat sides cut as much inside it as the corners stand out.
	columns []float64
	bulge   float64
	// round is set when the corners lie on the circle or ellipse through the source's rather than on the source's own columns.
	round bool
	// Triangles is how many triangles the redrawn shell has, and Error the farthest it lies from the source.
	Triangles int
	Error     float64
	// Whole is set when the fit keeps every ring and column.
	Whole bool
}

const (
	// cornerReach is how many rings a sharp corner may stand for.
	cornerReach = 8
	// bulge is the share of a side's sagitta its corners are moved out by.
	bulge = 0.5
	// slender is how many times its own radius a shell has to be long to keep as few as three sides.
	slender = 10
	// stubby is how many times its own radius a tiny detail has to be long for the same, more than a bolt's head is.
	stubby = 1.8
	// profile is how many times worse a wrong outline looks than wrong sides, which only show from the ends.
	profile = 1.3
)

// prepare lists the nodes the rings of r may be redrawn from.
func (r *Rings) prepare() {
	if r.nodes != nil {
		return
	}
	last := len(r.pos) - 1
	for k := range r.pos {
		nd := node{lo: k, hi: k, pos: r.pos[k], pole: r.pole[k], below: place{k - 1, 1}, above: place{k, 0}}
		if k == last {
			nd.above.strip = -1
		}
		r.nodes = append(r.nodes, nd)
	}
	if r.closed {
		r.nodes[0].below = place{last - 1, 1}
		r.nodes[last].above = place{0, 0}
	}
	for lo := range r.pos {
		for hi := lo + 1; hi <= min(last, lo+cornerReach); hi++ {
			if nd, ok := r.corner(lo, hi); ok {
				r.nodes = append(r.nodes, nd)
			}
		}
	}
	slices.SortStableFunc(r.nodes, func(a, b node) int { return (a.lo + a.hi) - (b.lo + b.hi) })
	r.at = make([]int32, len(r.pos))
	for i, nd := range r.nodes {
		if nd.lo == nd.hi {
			r.at[nd.lo] = int32(i)
		}
	}
	r.costs, r.settled, r.rounds = map[[2]int32]spanCost{}, map[float64]eased{}, map[[2]float64][2]float64{}
	if len(r.src.UVs) > 0 {
		r.seams, r.splits = make([]bool, len(r.pos)), make([]bool, r.n)
		for k := range r.seams {
			r.seams[k] = r.ringSeam(k)
		}
		for i := range r.splits {
			r.splits[i] = r.columnSeam(i)
		}
	}
}

// parted reports whether ring k parts two materials, so it has to stay.
func (r *Rings) parted(k int) bool {
	last := len(r.pos) - 1
	below, above := k-1, k
	if r.closed && (k == 0 || k == last) {
		below, above = last-1, 0
	}
	part := func(end, strip int) int32 {
		switch {
		case strip >= 0 && strip < last:
			return r.strips[strip][0].part
		case r.caps[end] != nil:
			return r.caps[end].part
		}
		return -1
	}
	a, b := part(0, below), part(1, above)
	return a >= 0 && b >= 0 && a != b
}

// corner returns the node where the strip below ring lo and the one above ring hi, carried on, meet, when they do so close by in every column. At an end closed by a cap the cap takes the place of one of them.
func (r *Rings) corner(lo, hi int) (node, bool) {
	last := len(r.pos) - 1
	atStart, atEnd := lo == 0, hi == last
	if atStart && atEnd || r.closed && (atStart || atEnd) || r.pole[lo] || r.pole[hi] || atStart && r.caps[0] == nil || atEnd && r.caps[1] == nil {
		return node{}, false
	}
	for k := lo; k <= hi; k++ {
		if r.parted(k) {
			return node{}, false
		}
	}
	nd := node{lo: lo, hi: hi, pos: make([]Vec, r.n), below: place{strip: lo - 1}, above: place{strip: hi}}
	var normal, middle Vec
	var rim, from, to []Vec
	switch {
	case atStart:
		rim, from, to = r.pos[lo], r.pos[hi+1], r.pos[hi]
	case atEnd:
		nd.above.strip = -1
		rim, from, to = r.pos[hi], r.pos[lo-1], r.pos[lo]
	}
	if rim != nil {
		normal, middle = ringNormal(rim), mean(rim)
	}
	for i := range r.n {
		var p Vec
		var below, above float64
		if rim != nil {
			d := sub(to[i], from[i])
			along := dot(d, normal)
			if math.Abs(along) < 0.2*length(d) || length(d) == 0 {
				return node{}, false
			}
			t := dot(sub(rim[i], from[i]), normal) / along
			if t < 1 {
				return node{}, false
			}
			p, below, above = lerp(from[i], to[i], t), t, 1-t
		} else {
			var ok bool
			if p, below, above, ok = meet(r.pos[lo-1][i], r.pos[lo][i], r.pos[hi+1][i], r.pos[hi][i]); !ok {
				return node{}, false
			}
			above = 1 - above
		}
		wide := dist(r.pos[lo][i], r.pos[hi][i])
		if max(dist(p, r.pos[lo][i]), dist(p, r.pos[hi][i])) > 1.5*wide {
			return node{}, false
		}
		nd.pos[i] = p
		nd.below.t += below / float64(r.n)
		nd.above.t += above / float64(r.n)
		cut := math.Inf(1)
		for k := lo; k < hi; k++ {
			cut = min(cut, segDist(p, r.pos[k][i], r.pos[k+1][i]))
		}
		nd.cut = max(nd.cut, cut)
		// The rings it stands for lie off the two strips that meet in it, or off the strip and the cap.
		before, after := middle, middle
		if !atStart {
			before = r.pos[lo-1][i]
		}
		if !atEnd {
			after = r.pos[hi+1][i]
		}
		for k := lo; k <= hi; k++ {
			nd.cut = max(nd.cut, min(segDist(r.pos[k][i], before, p), segDist(r.pos[k][i], p, after)))
		}
	}
	return nd, true
}

// ringNormal returns the normal of the plane ring lies in.
func ringNormal(ring []Vec) Vec {
	c := mean(ring)
	var n Vec
	for i, p := range ring {
		n = add(n, cross(sub(p, c), sub(ring[(i+1)%len(ring)], c)))
	}
	return unit(n)
}

// meet returns where the line from a0 through a1 and the one from b0 through b1 meet past both, how far along each that is, and whether they do: lines that pass each other by or run nearly the same way do not.
func meet(a0, a1, b0, b1 Vec) (p Vec, s, t float64, ok bool) {
	d, e := sub(a1, a0), sub(b1, b0)
	dd, ee, de := dot(d, d), dot(e, e), dot(d, e)
	det := dd*ee - de*de
	if dd == 0 || ee == 0 || det < 0.03*dd*ee {
		return Vec{}, 0, 0, false
	}
	w := sub(b0, a0)
	s = (dot(w, d)*ee - dot(w, e)*de) / det
	t = (dot(w, d)*de - dot(w, e)*dd) / det
	if s < 1 || t < 1 {
		return Vec{}, 0, 0, false
	}
	pa, pb := lerp(a0, a1, s), lerp(b0, b1, t)
	if dist(pa, pb) > 0.05*(dist(pa, a1)+dist(pb, b1))+1e-6*(math.Sqrt(dd)+math.Sqrt(ee)) {
		return Vec{}, 0, 0, false
	}
	return lerp(pa, pb, 0.5), s, t, true
}

// spanCost is what span found between two nodes; past is set where it stopped at a bound, so that the cost is at least far.
type spanCost struct {
	far  float64
	past bool
}

// span returns how far the rings between nodes a and b lie from the straight strip that would join them, or infinity when it may not. Past bound it returns the first distance it finds that is.
func (r *Rings) span(a, b int32, bound float64) float64 {
	key := [2]int32{a, b}
	if c, ok := r.costs[key]; ok && (!c.past || c.far > bound) {
		return c.far
	}
	na, nb := &r.nodes[a], &r.nodes[b]
	cost := 0.0
	if na.hi >= nb.lo || na.pole && nb.pole {
		cost = math.Inf(1)
	}
	for k := na.hi + 1; k < nb.lo && !math.IsInf(cost, 1); k++ {
		if r.parted(k) {
			cost = math.Inf(1)
		}
	}
	// The ring halfway comes first: along a bend it lies the farthest off, which settles most of the pairs that are too far apart.
	for at := 0; at <= nb.lo-na.hi && cost <= bound; at++ {
		k := na.hi + (at+(nb.lo-na.hi)/2)%(nb.lo-na.hi+1)
		if k == na.hi && na.lo == na.hi || k == nb.lo && nb.lo == nb.hi {
			continue
		}
		for i := 0; i < r.n && cost <= bound; i++ {
			cost = max(cost, segDist(r.pos[k][i], na.pos[i], nb.pos[i]))
		}
	}
	past := cost > bound && !math.IsInf(cost, 1)
	if cost <= bound {
		cost = max(cost, r.seamCost(na, nb))
	}
	r.costs[key] = spanCost{cost, past}
	return cost
}

// seamCost is the price of a strip that runs over a seam in the texture: the share of it that lies past the seam shows texels from beyond its chart.
func (r *Rings) seamCost(a, b *node) float64 {
	if len(r.src.UVs) == 0 {
		return 0
	}
	for k := a.hi + 1; k < b.lo; k++ {
		if r.seams[k] {
			_, outside := r.mainStrip(a.hi, b.lo)
			return 0.25 * outside
		}
	}
	return 0
}

// ringSeam reports whether the texture coordinates jump at ring k.
func (r *Rings) ringSeam(k int) bool {
	if k <= 0 || k >= len(r.pos)-1 {
		return false
	}
	uvs := r.src.UVs
	for i := range r.n {
		a, b := uvs[r.strips[k-1][i].hi0], uvs[r.strips[k][i].lo0]
		if math.Hypot(a[0]-b[0], a[1]-b[1]) > 1e-4 {
			return true
		}
	}
	return false
}

// mainStrip returns the longest strip between rings lo and hi and how much of the way between them lies outside it.
func (r *Rings) mainStrip(lo, hi int) (int, float64) {
	best, bestLen, sum := lo, -1.0, 0.0
	for k := lo; k < hi; k++ {
		l := dist(r.pos[k][0], r.pos[k+1][0])
		sum += l
		if l > bestLen {
			best, bestLen = k, l
		}
	}
	return best, sum - bestLen
}

// pick returns the fewest nodes, first to last, whose strips all lie within bound of the source, and the largest distance they reach, or none when there are none or ctx ends.
func (r *Rings) pick(ctx context.Context, bound float64) ([]int32, float64) {
	last := len(r.pos) - 1
	type state struct {
		count      int
		sum, worst float64
		from       int32
	}
	best := make([]state, len(r.nodes))
	// reached holds the nodes by how many it takes to reach them. The search goes from those that take the fewest on and ends at the first a node can be reached from, which on a straight body spares it the many pairs in between.
	reached := make([][]int32, 2)
	for j := range r.nodes {
		if ctx.Err() != nil {
			return nil, 0
		}
		best[j] = state{count: math.MaxInt32, from: -1}
		nd := &r.nodes[j]
		if nd.cut > bound {
			continue
		}
		if nd.lo == 0 {
			best[j] = state{count: 1, worst: nd.cut, sum: nd.cut * nd.cut, from: -1}
			reached[1] = append(reached[1], int32(j))
			continue
		}
		// Rings within bound of a strip lie within twice that of the one from any ring under it on, so where a ring below is farther off than that, no strip reaches from it or from before it. Along a bend this leaves only the rings close by.
		from := -1
		for back := 1; back < nd.lo; back *= 2 {
			if k := nd.lo - back; r.span(r.at[k], int32(j), 2*bound) > 2*bound {
				from = k
				break
			}
		}
		for n := 1; n < len(reached) && best[j].count == math.MaxInt32; n++ {
			for _, i := range slices.Backward(reached[n]) {
				below := &r.nodes[i]
				if below.lo+below.hi <= 2*from-cornerReach {
					break
				}
				// A torus keeps at least three rings.
				if below.hi <= from || r.closed && nd.hi-below.lo > (last+2)/3 {
					continue
				}
				c := r.span(i, int32(j), bound)
				if c > bound {
					continue
				}
				if s := (state{count: n + 1, sum: best[i].sum + c*c + nd.cut*nd.cut, worst: max(best[i].worst, c, nd.cut), from: i}); best[j].count == math.MaxInt32 || s.sum < best[j].sum {
					best[j] = s
				}
			}
		}
		if n := best[j].count; n < math.MaxInt32 {
			if n == len(reached) {
				reached = append(reached, nil)
			}
			reached[n] = append(reached[n], int32(j))
		}
	}
	end := -1
	for j := range r.nodes {
		if r.nodes[j].hi != last || best[j].count == math.MaxInt32 {
			continue
		}
		if end < 0 || best[j].count < best[end].count || best[j].count == best[end].count && best[j].sum < best[end].sum {
			end = j
		}
	}
	if end < 0 {
		return nil, 0
	}
	var out []int32
	for j := int32(end); j >= 0; j = best[j].from {
		out = append(out, j)
	}
	slices.Reverse(out)
	return out, best[end].worst
}

// polyErrors caches polyError.
var polyErrors sync.Map

// polyError is the farthest a regular polygon of m sides, moved out by its bulge, lies from one of n sides in a circle of radius 1, both with a corner at angle 0.
func polyError(n, m int) float64 {
	if n == m {
		return 0
	}
	key := [2]int{n, m}
	if v, ok := polyErrors.Load(key); ok {
		return v.(float64)
	}
	out := outward(n, m)
	radius := func(sides int, t float64) float64 {
		step := 2 * math.Pi / float64(sides)
		return math.Cos(step/2) / math.Cos(math.Mod(t, step)-step/2)
	}
	worst := 0.0
	for i := range 1440 {
		t := 2 * math.Pi * float64(i) / 1440
		worst = max(worst, math.Abs(radius(n, t)-out*radius(m, t)))
	}
	polyErrors.Store(key, worst)
	return worst
}

// outward is how far out the corners of m sides that stand for n lie.
func outward(n, m int) float64 {
	return 1 + bulge*(math.Cos(math.Pi/float64(n))-math.Cos(math.Pi/float64(m)))
}

// Sides returns how many sides the rings of r may be redrawn with, the most first. Only the sides of regular rings can be redrawn in any number, and only a thin rod, or one that is a tiny detail, down to three.
func (r *Rings) Sides(tiny bool) []int {
	out := []int{r.n}
	if !r.nearly {
		return out
	}
	least := 4
	if r.tall > slender*r.widest || tiny && r.tall > stubby*r.widest {
		least = 3
	}
	for m := r.n - 1; m >= least; m-- {
		if m%2 == 0 || r.n%m == 0 {
			out = append(out, m)
		}
	}
	return out
}

// Look is what a redrawn shell has to keep to.
type Look struct {
	// Bound is how far it may lie from the source, and Shape how far it may lie before it no longer reads as what it is.
	Bound, Shape float64
	// Sides is how many sides it gets, 0 for as many as serve it best. Rings that are not regular always choose for themselves.
	Sides int
	// Front is the direction the middle of one side faces, so that the shell stands square to it, unless its texture has a seam an edge has to follow.
	Front Vec
	// Fixed keeps the rings where they are, for a shell that fits closely around or in another.
	Fixed bool
	// Tiny is set for a detail so small that its number of sides does not show.
	Tiny bool
}

// At returns the plainest way to redraw r as l has it, or false when there is none or ctx ends.
func (r *Rings) At(ctx context.Context, l Look) (Fit, bool) {
	r.prepare()
	tight := min(l.Bound, l.Shape)
	if ctx.Err() != nil {
		return Fit{}, false
	}
	if !r.nearly {
		return r.outline(ctx, tight)
	}
	if l.Sides == 0 {
		best, ok, least := Fit{}, false, 0
		if !r.regular {
			// Even sides look made on purpose, so its own columns have to save a good deal to win.
			best, ok = r.outline(ctx, tight)
			least = best.Triangles * 4 / 3
		}
		for _, m := range r.Sides(l.Tiny) {
			l.Sides = m
			if f, fits := r.At(ctx, l); fits && (!ok || f.Triangles < least || f.Triangles == least && f.Error < best.Error) {
				best, ok, least = f, true, f.Triangles
			}
		}
		return best, ok
	}
	sides := min(l.Sides, r.n)
	columns := make([]float64, sides)
	start, seam := r.start()
	round := 0.0
	if sides < r.n {
		if !seam {
			start = r.turned(l.Front, sides, 0.5)
		}
		var uneven float64
		round, uneven = r.rounded(sides, start)
		if !seam && !r.regular {
			// A bulge the sides would cut off may fit a corner.
			at := r.turned(l.Front, sides, 0)
			if whole, part := r.rounded(sides, at); part < 0.75*uneven {
				start, round = at, whole
			}
		}
	}
	if r.few(sides, l.Tiny)*round > tight {
		return Fit{}, false
	}
	for i := range columns {
		columns[i] = start + float64(i)*float64(r.n)/float64(sides)
	}
	f, ok := r.fit(ctx, tight, round, columns, outward(r.n, sides), l.Fixed)
	f.round = sides < r.n
	return f, ok
}

// turned returns the column the first of sides sides starts at when the spot share along one of them faces front.
func (r *Rings) turned(front Vec, sides int, share float64) float64 {
	side := float64(r.n) / float64(sides)
	start := math.Mod(r.toward(front)-share*side, side)
	if start < -1e-6 {
		start += side
	}
	if i := math.Round(start); math.Abs(start-i) < 0.03 {
		start = i
	}
	return start
}

// rounded returns the farthest the rings lie from as many regular ones of sides sides, the first of which starts at column start, and the farthest of those that are not regular themselves.
func (r *Rings) rounded(sides int, start float64) (worst, uneven float64) {
	key := [2]float64{float64(sides), start}
	if v, ok := r.rounds[key]; ok {
		return v[0], v[1]
	}
	for k, w := range r.wide {
		if r.off[k] < 0.005*w {
			worst = max(worst, w*polyError(r.n, sides)+r.off[k])
			continue
		}
		ring := r.pos[k]
		columns := make([]float64, sides)
		for i := range columns {
			columns[i] = start + float64(i)*float64(r.n)/float64(sides)
		}
		drawn := resample(ring, columns, outward(r.n, sides))
		for way, rings := range [2][2][]Vec{{ring, drawn}, {drawn, ring}} {
			from, onto := rings[0], rings[1]
			for i, p := range from {
				// Outward from the side about there, only until one lies no farther off than the farthest so far: the rest cannot change that.
				u := (float64(i) - start) * float64(sides) / float64(r.n)
				if way == 1 {
					u = start + float64(i)*float64(r.n)/float64(sides)
				}
				m := len(onto)
				home := (int(math.Floor(u))%m + m) % m
				for _, q := range [2]Vec{p, lerp(p, from[(i+1)%len(from)], 0.5)} {
					d := math.Inf(1)
					for s := 0; s < m && d > uneven; s++ {
						j := home + (s+1)/2
						if s%2 == 0 {
							j = home - s/2 + m
						}
						d = min(d, segDist(q, onto[j%m], onto[(j+1)%m]))
					}
					uneven = max(uneven, d)
				}
			}
		}
	}
	worst = max(worst, uneven)
	r.rounds[key] = [2]float64{worst, uneven}
	return worst, uneven
}

// resample returns the corners a ring of as many even sides as there are columns has on the circle or ellipse through ring, moved out by out. Where the ring itself lies off that, so do they.
func resample(ring []Vec, columns []float64, out float64) []Vec {
	n := len(ring)
	center, a, b, _ := harmonic(ring)
	on := func(u float64) Vec {
		t := 2 * math.Pi * u / float64(n)
		return add(scale(a, math.Cos(t)), scale(b, math.Sin(t)))
	}
	off := func(i int) Vec { return sub(sub(ring[i%n], center), on(float64(i))) }
	corners := make([]Vec, len(columns))
	for j, u := range columns {
		i := math.Floor(u)
		corners[j] = add(center, scale(add(on(u), lerp(off(int(i)), off(int(i)+1), u-i)), out))
	}
	return corners
}

// few is how many times worse a round shell with so few sides looks than the distance it lies from the source says.
func (r *Rings) few(sides int, tiny bool) float64 {
	switch {
	case tiny || r.n < 6 || sides > 5:
		return 1
	case sides == 5:
		return 1.4
	case r.tall < 2*r.widest:
		// A wheel or a disc shows its sides more than a post.
		return 3.5
	}
	return 2.4
}

// start is the column the sides start at when they have to follow a seam of the texture, and whether they have to.
func (r *Rings) start() (float64, bool) {
	if len(r.src.UVs) > 0 {
		for i := range r.n {
			if r.splits[i] {
				return float64(i), true
			}
		}
	}
	return 0, false
}

// columnSeam reports whether the texture coordinates jump at column i.
func (r *Rings) columnSeam(i int) bool {
	uvs := r.src.UVs
	for k := range r.strips {
		a, b := r.strips[k][(i+r.n-1)%r.n], r.strips[k][i]
		p, q := uvs[a.lo1], uvs[b.lo0]
		if r.pole[k] {
			p, q = uvs[a.hi1], uvs[b.hi0]
		}
		if math.Hypot(p[0]-q[0], p[1]-q[1]) > 1e-4 {
			return true
		}
	}
	return false
}

func (r *Rings) fit(ctx context.Context, bound, round float64, columns []float64, out float64, fixed bool) (Fit, bool) {
	left := max(bound-0.5*round, 0.5*bound) / profile
	var nodes []int32
	var pos [][]Vec
	var worst float64
	if fixed || r.closed || len(r.src.UVs) > 0 {
		nodes, worst = r.pick(ctx, left)
	} else if e, ok := r.settle(ctx, left); ok {
		nodes, pos, worst = e.nodes, e.pos, e.worst
	}
	if nodes == nil {
		return Fit{}, false
	}
	m := len(columns)
	f := Fit{r: r, nodes: nodes, pos: pos, columns: columns, bulge: out, Error: max(round, worst) + 0.5*min(round, worst)}
	for i := 1; i < len(nodes); i++ {
		f.Triangles += 2 * m
		if r.nodes[nodes[i-1]].pole || r.nodes[nodes[i]].pole {
			f.Triangles -= m
		}
	}
	for _, c := range r.caps {
		if c != nil {
			f.Triangles += m - 2
		}
	}
	f.Whole = m == r.n && len(nodes) == len(r.pos) && worst == 0
	return f, true
}

// outline redraws rings that are not regular, such as those of an extruded outline, with the fewest of their own columns within bound.
func (r *Rings) outline(ctx context.Context, bound float64) (Fit, bool) {
	n := r.n
	at := func(k, i int) Vec { return r.pos[k][i%n] }
	// The first column kept is the one the rings turn at most sharply.
	start, sharp := 0, -1.0
	for i := range n {
		turn := 0.0
		for k := range r.pos {
			if !r.pole[k] {
				turn = max(turn, 1-dot(unit(sub(at(k, i), at(k, i+n-1))), unit(sub(at(k, i+1), at(k, i)))))
			}
		}
		if turn > sharp*(1+1e-6)+1e-9 {
			start, sharp = i, turn
		}
	}
	span := func(i, j int) float64 {
		cost := 0.0
		for k := range r.pos {
			if r.pole[k] {
				continue
			}
			for c := i + 1; c < j; c++ {
				if cost = max(cost, segDist(at(k, c), at(k, i), at(k, j))); cost > bound {
					return cost
				}
			}
		}
		if len(r.src.UVs) > 0 {
			for c := i + 1; c < j; c++ {
				if r.splits[c%n] {
					cost = max(cost, 0.25*min(dist(at(0, i), at(0, c)), dist(at(0, c), at(0, j))))
				}
			}
		}
		return cost
	}
	columns, worst, ok := around(ctx, n, start, bound, span)
	if ok {
		// The corner it started at stays whether it is needed or not, so a second round starts from another that is.
		if again, w, fits := around(ctx, n, int(columns[len(columns)/2]), bound, span); fits && len(again) < len(columns) {
			columns, worst = again, w
		}
	}
	if !ok {
		return Fit{}, false
	}
	return r.fit(ctx, bound, worst, columns, 1, true)
}

// around returns the fewest columns of n, from start on, with no more than bound between one and the next by span, and the most there is.
func around(ctx context.Context, n, start int, bound float64, span func(i, j int) float64) ([]float64, float64, bool) {
	type state struct {
		count      int
		sum, worst float64
		from       int
	}
	// best[k][j] is the plainest way to column j over more than k sides, so that the whole way round has at least three.
	var best [3][]state
	for k := range best {
		best[k] = make([]state, n+1)
		for j := range best[k] {
			best[k][j].count = math.MaxInt32
		}
	}
	best[0][0].count = 0
	for j := 1; j <= n; j++ {
		if ctx.Err() != nil {
			return nil, 0, false
		}
		misses := 0
		for i := j - 1; i >= 0; i-- {
			c := span(start+i, start+j)
			if c > bound {
				// Past a few misses the way across only gets longer.
				if misses++; misses > 8 {
					break
				}
				continue
			}
			for k := range best {
				from := best[max(k-1, 0)][i]
				if from.count == math.MaxInt32 || k > 0 && i == 0 {
					continue
				}
				s := state{count: from.count + 1, sum: from.sum + c*c, worst: max(from.worst, c), from: i}
				if at := &best[k][j]; s.count < at.count || s.count == at.count && s.sum < at.sum {
					*at = s
				}
			}
		}
	}
	if best[2][n].count == math.MaxInt32 {
		return nil, 0, false
	}
	var columns []float64
	for j, k := n, 2; j > 0; k = max(k-1, 0) {
		j = best[k][j].from
		columns = append(columns, float64((start+j)%n))
	}
	slices.Sort(columns)
	return columns, best[2][n].worst, true
}
