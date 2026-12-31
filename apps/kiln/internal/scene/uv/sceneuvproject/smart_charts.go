package sceneuvproject

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// smartReach is the part of the angle limit a face may tilt from the direction its chart is projected along while charts grow, and smartJoin the part when two are joined; the limit itself is for the edges a chart grows across and for the slivers absorbed into it. A face tilted by t is squeezed to cos t in one direction.
	smartReach, smartJoin = 0.74, 0.85
	// smartRounds bounds the rounds of growing charts and turning their directions to the faces they got.
	smartRounds = 12
	// smartSliver is the share of the surface below which a chart joins a neighbour it fits within the angle limit.
	smartSliver = 0.002
	// smartLevels is how finely growing tells tilts apart.
	smartLevels = 256
)

// smartMesh is the faces charts are made of. next holds, for each face, those across its edges, where a chart may grow.
type smartMesh struct {
	normal [][3]float64
	area   []float64
	start  []int32
	next   []int32
}

// smartGroup is a set of faces that hang together and the charts it is cut into, which are numbered from zero.
type smartGroup struct {
	*smartMesh
	faces []int32
	// chart is each face's, for all the faces of the mesh; the group writes only to its own.
	chart []int32
	axes  [][3]float64
	seeds []int32
	// reach, join and limit are the cosines of the angle limit's parts smartReach and smartJoin and of the whole.
	reach, join, limit float64
}

// cutCharts groups the faces of m into charts to project flat, each connected, tilted from its axis by little enough, and, seen along the axis, nowhere on top of itself. It returns each face's chart and the charts' axes.
func cutCharts(pos [][3]float64, corners [][3]int32, m *smartMesh, limitDeg float64) ([]int, [][3]float64) {
	n := len(m.area)
	chart := make([]int32, n)
	for i := range chart {
		chart[i] = -1
	}
	// The groups of connected faces are cut apart from one another.
	var groups []*smartGroup
	seen := make([]bool, n)
	for f := range int32(n) {
		if seen[f] {
			continue
		}
		seen[f] = true
		faces := []int32{f}
		for i := 0; i < len(faces); i++ {
			for _, g := range m.around(faces[i]) {
				if !seen[g] {
					seen[g] = true
					faces = append(faces, g)
				}
			}
		}
		groups = append(groups, &smartGroup{smartMesh: m, faces: faces, chart: chart, reach: math.Cos(limitDeg * smartReach * math.Pi / 180), join: math.Cos(limitDeg * smartJoin * math.Pi / 180), limit: math.Cos(limitDeg * math.Pi / 180)})
	}
	total := 0.0
	for _, a := range m.area {
		total += a
	}
	eachParallel(len(groups), func(i int) {
		g := groups[i]
		g.cut()
		g.merge(total * smartSliver)
		g.unfold(pos, corners)
	})
	// Charts are numbered by their first face.
	out := make([]int, n)
	var axes [][3]float64
	first := make([]int32, len(groups))
	for i, g := range groups {
		first[i] = int32(len(axes))
		axes = append(axes, g.axes...)
	}
	for i, g := range groups {
		for _, f := range g.faces {
			out[f] = int(first[i] + chart[f])
		}
	}
	number := make([]int, len(axes))
	for i := range number {
		number[i] = -1
	}
	var kept [][3]float64
	for f, c := range out {
		if number[c] < 0 {
			number[c] = len(kept)
			kept = append(kept, axes[c])
		}
		out[f] = number[c]
	}
	return out, kept
}

func (m *smartMesh) around(f int32) []int32 { return m.next[m.start[f]:m.start[f+1]] }

// cut covers the group with charts: it grows them from their seeds, plants another where a face is left over, turns every axis to the mean of its faces' normals and starts again from there until nothing is left over and the charts settle. A surface too rough for that, where much is left over round after round, has the rest filled as it comes.
func (g *smartGroup) cut() {
	seed := g.faces[0]
	for _, f := range g.faces {
		if g.area[f] > g.area[seed] {
			seed = f
		}
	}
	g.plant(seed)
	for round := 0; ; round++ {
		g.grow()
		left := g.plantLeft()
		if left == 0 {
			if round >= smartRounds || !g.turn() {
				return
			}
			continue
		}
		if round >= 4*smartRounds || round >= 2*smartRounds && left > len(g.faces)/100 {
			g.fill()
			return
		}
	}
}

// fill gives the faces left over to charts that do not turn any more: each grows from a seed over all it reaches that no other has, first from the seeds just planted and then from every face still left.
func (g *smartGroup) fill() {
	var set []int32
	spread := func(c int32) {
		set = append(set[:0], g.seeds[c])
		g.chart[g.seeds[c]] = c
		for i := 0; i < len(set); i++ {
			for _, n := range g.around(set[i]) {
				if g.chart[n] < 0 && (g.area[n] == 0 || UvDot3(g.normal[n], g.axes[c]) >= g.reach) {
					g.chart[n] = c
					set = append(set, n)
				}
			}
		}
	}
	for c, f := range g.seeds {
		if g.chart[f] < 0 {
			spread(int32(c))
		}
	}
	// Faces without a side come last, as they have no direction to grow along.
	for _, flat := range [2]bool{false, true} {
		for _, f := range g.faces {
			if g.chart[f] < 0 && (g.area[f] == 0) == flat {
				g.plant(f)
				spread(int32(len(g.seeds) - 1))
			}
		}
	}
}

func (g *smartGroup) plant(f int32) {
	g.seeds = append(g.seeds, f)
	g.axes = append(g.axes, g.normal[f])
}

// grow gives every face within reach of a chart's axis to the chart that gets to it with the least tilt, starting from the seeds.
func (g *smartGroup) grow() {
	type step struct{ face, chart int32 }
	var queue [smartLevels][]step
	for _, f := range g.faces {
		g.chart[f] = -1
	}
	level := func(f, c int32) int {
		if g.area[f] == 0 {
			return 0
		}
		d := UvDot3(g.normal[f], g.axes[c])
		if d < g.reach {
			return -1
		}
		return min(int((1-d)/(1-g.reach)*(smartLevels-1)), smartLevels-1)
	}
	at := 0
	push := func(f, c int32) {
		for _, n := range g.around(f) {
			if g.chart[n] >= 0 {
				continue
			}
			if l := level(n, c); l >= 0 {
				// The queue only moves on, so a face of less tilt than the present is taken now.
				queue[max(l, at)] = append(queue[max(l, at)], step{n, c})
			}
		}
	}
	for c, f := range g.seeds {
		g.chart[f] = int32(c)
	}
	for c, f := range g.seeds {
		push(f, int32(c))
	}
	for ; at < smartLevels; at++ {
		for i := 0; i < len(queue[at]); i++ {
			s := queue[at][i]
			if g.chart[s.face] < 0 {
				g.chart[s.face] = s.chart
				push(s.face, s.chart)
			}
		}
	}
}

// plantLeft plants a seed in every connected set of faces no chart reached, on the face nearest their mean normal, and returns how many faces there were.
func (g *smartGroup) plantLeft() int {
	left := 0
	var set []int32
	for _, f := range g.faces {
		if g.chart[f] != -1 {
			continue
		}
		g.chart[f] = -2
		set = append(set[:0], f)
		var sum [3]float64
		for i := 0; i < len(set); i++ {
			sum = UvAdd3(sum, UvScale3(g.normal[set[i]], g.area[set[i]]))
			for _, n := range g.around(set[i]) {
				if g.chart[n] == -1 {
					g.chart[n] = -2
					set = append(set, n)
				}
			}
		}
		left += len(set)
		g.plant(g.nearest(set, UvNorm3(sum, g.normal[f])))
	}
	return left
}

// nearest is the face of set whose normal is nearest axis, the largest of those as good as equally near, then the first.
func (g *smartGroup) nearest(set []int32, axis [3]float64) int32 {
	best, bestDot := set[0], -2.0
	for _, f := range set {
		if g.area[f] == 0 {
			continue
		}
		if d := UvDot3(g.normal[f], axis); d > bestDot+1e-9 || d > bestDot-1e-9 && g.area[f] > g.area[best]*(1+1e-9) {
			best, bestDot = f, max(d, bestDot)
		}
	}
	return best
}

// turn points each chart's axis along the mean normal of its faces and moves its seed to the face nearest that, and reports whether anything moved.
func (g *smartGroup) turn() bool {
	sums := make([][3]float64, len(g.axes))
	sets := g.sets()
	moved := false
	for c, set := range sets {
		for _, f := range set {
			sums[c] = UvAdd3(sums[c], UvScale3(g.normal[f], g.area[f]))
		}
		axis := UvNorm3(sums[c], g.axes[c])
		if UvDot3(axis, g.axes[c]) < 1-1e-5 {
			moved = true
		}
		g.axes[c] = axis
		g.seeds[c] = g.nearest(set, axis)
	}
	return moved
}

// sets lists the faces of each chart.
func (g *smartGroup) sets() [][]int32 {
	counts := make([]int32, len(g.axes))
	for _, f := range g.faces {
		counts[g.chart[f]]++
	}
	all := make([]int32, len(g.faces))
	sets := make([][]int32, len(g.axes))
	at := int32(0)
	for c, n := range counts {
		sets[c] = all[at : at : at+n]
		at += n
	}
	for _, f := range g.faces {
		c := g.chart[f]
		sets[c] = append(sets[c], f)
	}
	return sets
}

// smartTilt is how far the faces of a chart tilt from an axis: dot is the cosine of the most tilted one's angle, or a little less, and face that face, -1 when none has a side.
type smartTilt struct {
	dot  float64
	face int32
}

// tilt is the tilt of set from axis, below any other when it is less than atLeast.
func (g *smartGroup) tilt(set []int32, axis [3]float64, atLeast float64) smartTilt {
	t := smartTilt{1, -1}
	for _, f := range set {
		if g.area[f] == 0 {
			continue
		}
		if d := UvDot3(g.normal[f], axis); d < t.dot || t.face < 0 {
			if t = (smartTilt{min(d, 1), f}); d < atLeast {
				return smartTilt{-2, f}
			}
		}
	}
	return t
}

// tiltWith is the larger tilt from axis of w and that of set, which is known from another axis. Charts of a rough surface have thousands of neighbours of a few faces each, for which a large chart's axis hardly turns, so its faces are gone through only when the turn leaves its tilt in doubt.
func (g *smartGroup) tiltWith(w smartTilt, set []int32, known smartTilt, from, axis [3]float64, atLeast float64) smartTilt {
	if len(set) > 1024 && known.face >= 0 {
		d := UvAdd3(axis, UvScale3(from, -1))
		turn := 2 * math.Asin(min(math.Sqrt(UvDot3(d, d))/2, 1))
		high := UvDot3(g.normal[known.face], axis)
		low := math.Cos(min(math.Acos(max(min(known.dot, 1), -1))+turn, math.Pi))
		switch {
		case high < atLeast:
			return smartTilt{-2, known.face}
		case low >= w.dot:
			return w
		case high-low < 1e-4:
			if low < atLeast {
				return smartTilt{-2, known.face}
			}
			return smartTilt{low, known.face}
		}
	}
	if t := g.tilt(set, axis, atLeast); t.dot < w.dot {
		return t
	}
	return w
}

// merge joins charts, the smallest first, to the neighbour whose faces and its own tilt least from their common axis, while all of them stay close enough to it. A chart smaller than sliver joins one within the angle limit.
func (g *smartGroup) merge(sliver float64) {
	sets := g.sets()
	sums := make([][3]float64, len(sets))
	areas := make([]float64, len(sets))
	for c, set := range sets {
		for _, f := range set {
			sums[c] = UvAdd3(sums[c], UvScale3(g.normal[f], g.area[f]))
			areas[c] += g.area[f]
		}
	}
	tilts := make([]smartTilt, len(sets))
	for c, set := range sets {
		tilts[c] = g.tilt(set, g.axes[c], -1)
	}
	// seen[d] is the last chart d was looked at as a neighbour of, by the count of charts looked at.
	seen, looks := make([]int, len(sets)), 0
	order := make([]int32, len(sets))
	for c := range order {
		order[c] = int32(c)
	}
	for merged := true; merged; {
		merged = false
		slices.SortStableFunc(order, func(a, b int32) int {
			switch {
			case areas[a] < areas[b]:
				return -1
			case areas[a] > areas[b]:
				return 1
			}
			return int(a - b)
		})
		for _, c := range order {
			if len(sets[c]) == 0 {
				continue
			}
			limit := g.join
			if areas[c] < sliver {
				limit = g.limit
			}
			looks++
			best, bestTilt, bestAxis := int32(-1), smartTilt{dot: -1}, [3]float64{}
			for _, f := range sets[c] {
				for _, n := range g.around(f) {
					d := g.chart[n]
					if d == c || seen[d] == looks {
						continue
					}
					seen[d] = looks
					axis := UvNorm3(UvAdd3(sums[c], sums[d]), g.axes[d])
					small, large := c, d
					if len(sets[small]) > len(sets[large]) {
						small, large = large, small
					}
					atLeast := max(limit, bestTilt.dot)
					w := g.tilt(sets[small], axis, atLeast)
					if w.dot > bestTilt.dot {
						w = g.tiltWith(w, sets[large], tilts[large], g.axes[large], axis, atLeast)
					}
					if w.dot > bestTilt.dot {
						best, bestTilt, bestAxis = d, w, axis
					}
				}
			}
			if best < 0 {
				continue
			}
			for _, f := range sets[c] {
				g.chart[f] = best
			}
			sets[best] = append(sets[best], sets[c]...)
			sets[c] = nil
			tilts[best] = bestTilt
			sums[best], areas[best], g.axes[best] = UvAdd3(sums[best], sums[c]), areas[best]+areas[c], bestAxis
			merged = true
		}
	}
	// Number what is left without gaps.
	kept := g.axes[:0]
	for c, set := range sets {
		if len(set) == 0 {
			continue
		}
		for _, f := range set {
			g.chart[f] = int32(len(kept))
		}
		kept = append(kept, g.axes[c])
	}
	g.axes = kept
}

// unfold takes the faces of a chart that lie over others of it, seen along its axis, into charts of their own.
func (g *smartGroup) unfold(pos [][3]float64, corners [][3]int32) {
	sets := g.sets()
	for c := 0; c < len(sets); c++ {
		p := newPlan(g, sets[c], g.axes[c], pos, corners)
		if p.simple() {
			continue
		}
		left := p.lay()
		if len(left) == 0 {
			continue
		}
		for _, f := range left {
			g.chart[f] = -1
		}
		sets[c] = slices.DeleteFunc(sets[c], func(f int32) bool { return g.chart[f] < 0 })
		for _, f := range left {
			if g.chart[f] >= 0 {
				continue
			}
			set := []int32{f}
			g.chart[f] = int32(len(sets))
			var sum [3]float64
			for i := 0; i < len(set); i++ {
				sum = UvAdd3(sum, UvScale3(g.normal[set[i]], g.area[set[i]]))
				for _, n := range g.around(set[i]) {
					if g.chart[n] == -1 {
						g.chart[n] = int32(len(sets))
						set = append(set, n)
					}
				}
			}
			axis := UvNorm3(sum, g.axes[c])
			for _, f := range set {
				if g.area[f] > 0 && UvDot3(g.normal[f], axis) < g.limit {
					// The faces are all within the limit of the axis they were seen along.
					axis = g.axes[c]
					break
				}
			}
			sets, g.axes = append(sets, set), append(g.axes, axis)
		}
	}
}

// plan is a chart seen along its axis.
type plan struct {
	*smartGroup
	set     []int32
	corners [][3]int32
	at      map[int32][2]float64
	// cell is the width of the squares near things are looked up by.
	cell float64
}

func newPlan(g *smartGroup, set []int32, axis [3]float64, pos [][3]float64, corners [][3]int32) *plan {
	p := &plan{smartGroup: g, set: set, corners: corners, at: make(map[int32][2]float64, len(set)/2+3)}
	u, v := ChartBasis(axis)
	area := 0.0
	for _, f := range set {
		area += g.area[f]
		for _, c := range corners[f] {
			if _, ok := p.at[c]; !ok {
				p.at[c] = [2]float64{UvDot3(pos[c], u), UvDot3(pos[c], v)}
			}
		}
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, q := range p.at {
		lo, hi = [2]float64{min(lo[0], q[0]), min(lo[1], q[1])}, [2]float64{max(hi[0], q[0]), max(hi[1], q[1])}
	}
	// A long sliver among small faces is not to be looked up in millions of squares.
	if p.cell = max(2*math.Sqrt(area/float64(len(set))), max(hi[0]-lo[0], hi[1]-lo[1])/512); p.cell == 0 {
		p.cell = 1
	}
	return p
}

type square struct{ x, y int32 }

func (p *plan) squareOf(q [2]float64) square {
	return square{int32(math.Floor(q[0] / p.cell)), int32(math.Floor(q[1] / p.cell))}
}

// simple reports whether the chart covers no place twice. All its faces face the viewer, so that is so when its outline does not cross itself and winds once around the faces inside each of its loops, and only the outline has to be looked at.
func (p *plan) simple() bool {
	if len(p.set) < 3 {
		return true
	}
	type edge struct{ a, b int32 }
	inner := make(map[edge]bool, 3*len(p.set))
	for _, f := range p.set {
		c := p.corners[f]
		for k := range 3 {
			e := edge{c[k], c[(k+1)%3]}
			if p.area[f] == 0 || inner[e] {
				// An edge used twice the same way, or a face without a side, leaves the outline unsure.
				return false
			}
			inner[e] = true
		}
	}
	var rim []edge
	from := map[int32]bool{}
	for _, f := range p.set {
		c := p.corners[f]
		for k := range 3 {
			if e := (edge{c[k], c[(k+1)%3]}); !inner[edge{e.b, e.a}] {
				if from[e.a] {
					// Two loops meet at this corner. One may lie inside the other, and the look into a loop below would take both for one.
					return false
				}
				from[e.a] = true
				rim = append(rim, e)
			}
		}
	}
	squares := map[square][]int32{}
	root := map[int32]int32{}
	find := func(v int32) int32 {
		for {
			r, ok := root[v]
			if !ok || r == v {
				return v
			}
			v = r
		}
	}
	for i, e := range rim {
		a, b := p.at[e.a], p.at[e.b]
		lo := p.squareOf([2]float64{min(a[0], b[0]), min(a[1], b[1])})
		hi := p.squareOf([2]float64{max(a[0], b[0]), max(a[1], b[1])})
		if int64(hi.x-lo.x+1)*int64(hi.y-lo.y+1) > 1<<12 {
			return false
		}
		for y := lo.y; y <= hi.y; y++ {
			for x := lo.x; x <= hi.x; x++ {
				s := square{x, y}
				for _, j := range squares[s] {
					o := rim[j]
					if o.a != e.a && o.a != e.b && o.b != e.a && o.b != e.b && segmentsCross(a, b, p.at[o.a], p.at[o.b]) {
						return false
					}
				}
				squares[s] = append(squares[s], int32(i))
			}
		}
		if x, y := find(e.a), find(e.b); x != y {
			root[max(x, y)] = min(x, y)
		}
	}
	// One place just inside each loop is looked at from the longest edge of it.
	longest := map[int32]int{}
	length := func(i int) float64 {
		a, b := p.at[rim[i].a], p.at[rim[i].b]
		return math.Hypot(b[0]-a[0], b[1]-a[1])
	}
	for i, e := range rim {
		r := find(e.a)
		if j, ok := longest[r]; !ok || length(i) > length(j) {
			longest[r] = i
		}
	}
	for _, i := range longest {
		a, b := p.at[rim[i].a], p.at[rim[i].b]
		const in = 1e-6
		q := [2]float64{(a[0]+b[0])/2 - in*(b[1]-a[1]), (a[1]+b[1])/2 + in*(b[0]-a[0])}
		winding := 0
		for _, e := range rim {
			s, t := p.at[e.a], p.at[e.b]
			if (s[1] <= q[1]) == (t[1] <= q[1]) {
				continue
			}
			left := (t[0]-s[0])*(q[1]-s[1]) - (t[1]-s[1])*(q[0]-s[0])
			switch {
			case s[1] <= q[1] && left > 0:
				winding++
			case t[1] <= q[1] && left < 0:
				winding--
			}
		}
		if winding != 1 {
			return false
		}
	}
	return true
}

// segmentsCross reports whether the segments a-b and c-d pass through one another.
func segmentsCross(a, b, c, d [2]float64) bool {
	side := func(p, q, r [2]float64) float64 {
		return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0])
	}
	return side(a, b, c)*side(a, b, d) < 0 && side(c, d, a)*side(c, d, b) < 0
}

// lay puts the faces down one by one, from the one that faces the axis most and on to their neighbours, the least tilted first, and returns those that would lie on another.
func (p *plan) lay() []int32 {
	axisOf := p.axes[p.chart[p.set[0]]]
	const waiting, down, out = 1, 2, 3
	state := make(map[int32]int8, len(p.set))
	squares := map[square][]int32{}
	corner := func(f int32) (t [3][2]float64) {
		for k, c := range p.corners[f] {
			t[k] = p.at[c]
		}
		return t
	}
	fits := func(f int32) bool {
		t := corner(f)
		lo := p.squareOf([2]float64{min(t[0][0], t[1][0], t[2][0]), min(t[0][1], t[1][1], t[2][1])})
		hi := p.squareOf([2]float64{max(t[0][0], t[1][0], t[2][0]), max(t[0][1], t[1][1], t[2][1])})
		for y := lo.y; y <= hi.y; y++ {
			for x := lo.x; x <= hi.x; x++ {
				for _, o := range squares[square{x, y}] {
					if trianglesOverlap(t, corner(o)) {
						return false
					}
				}
			}
		}
		for y := lo.y; y <= hi.y; y++ {
			for x := lo.x; x <= hi.x; x++ {
				squares[square{x, y}] = append(squares[square{x, y}], f)
			}
		}
		return true
	}
	var queue [smartLevels][]int32
	push := func(f int32, at int) {
		if state[f] != 0 {
			return
		}
		state[f] = waiting
		l := at
		if p.area[f] > 0 {
			l = min(max(int((1-UvDot3(p.normal[f], axisOf))/(1-p.limit)*(smartLevels-1)), at), smartLevels-1)
		}
		queue[l] = append(queue[l], f)
	}
	own := p.chart[p.set[0]]
	for _, f := range p.set {
		p.chart[f] = own
	}
	push(p.nearest(p.set, axisOf), 0)
	for at := range queue {
		for i := 0; i < len(queue[at]); i++ {
			f := queue[at][i]
			if p.area[f] > 0 && !fits(f) {
				state[f] = out
				continue
			}
			state[f] = down
			for _, n := range p.around(f) {
				if p.chart[n] == own {
					push(n, at)
				}
			}
		}
	}
	var left []int32
	for _, f := range p.set {
		if state[f] != down {
			left = append(left, f)
		}
	}
	return left
}

// trianglesOverlap reports whether two triangles share more than their rims: no side of either has the other wholly beyond it, by more than rounding.
func trianglesOverlap(a, b [3][2]float64) bool {
	for range 2 {
		for k := range 3 {
			p, q, r := a[k], a[(k+1)%3], a[(k+2)%3]
			dx, dy := q[0]-p[0], q[1]-p[1]
			side := func(s [2]float64) float64 { return dx*(s[1]-p[1]) - dy*(s[0]-p[0]) }
			own := side(r)
			sign := 1.0
			if own < 0 {
				sign = -1
			}
			if max(sign*side(b[0]), sign*side(b[1]), sign*side(b[2])) <= 1e-7*math.Abs(own) {
				return false
			}
		}
		a, b = b, a
	}
	return true
}

func eachParallel(n int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

// SmartProjectChartsSeams is SmartProjectCharts whose charts never grow across the welded edges in seams.
func SmartProjectChartsSeams(m render3d.Mesh, world math3d.Mat4, angleLimitDeg float64, seams map[[2]int]bool) ([][2]float64, []int) {
	pos, tri, normals, areas, edges := ExtractWeldedMesh(m, world)
	n := len(tri)
	if n == 0 {
		return nil, nil
	}
	indexed := len(m.Indices) >= 3
	vertex := func(corner int) int {
		if indexed {
			return int(m.Indices[corner])
		}
		return corner
	}
	welded := make([][3]float64, len(pos))
	corners := make([][3]int32, n)
	for t := range tri {
		for k, id := range tri[t] {
			corners[t][k] = int32(id)
			if v := vertex(3*t + k); v < len(pos) {
				welded[id] = pos[v]
			}
		}
		if areas[t] <= 1e-18 {
			areas[t], normals[t] = 0, [3]float64{}
		}
	}
	cosLimit := math.Cos(angleLimitDeg * math.Pi / 180)
	s := &smartMesh{normal: normals, area: areas, start: make([]int32, n+1)}
	for t := range tri {
		for k := range 3 {
			a, b := tri[t][k], tri[t][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if seams[e] {
				continue
			}
			for _, o := range edges[e] {
				if o != t && (areas[t] == 0 || areas[o] == 0 || UvDot3(normals[t], normals[o]) >= cosLimit) {
					s.next = append(s.next, int32(o))
				}
			}
		}
		s.start[t+1] = int32(len(s.next))
	}
	triChart, axes := cutCharts(welded, corners, s, angleLimitDeg)
	bases := make([][2][3]float64, len(axes))
	for c, axis := range axes {
		bases[c][0], bases[c][1] = ChartBasis(axis)
	}
	cornerUV := make([][2]float64, 3*n)
	for i := range cornerUV {
		if v := vertex(i); v < len(pos) {
			b := &bases[triChart[i/3]]
			// Project with V pointing down (-vAxis) so faces read unmirrored in glTF UV space.
			cornerUV[i] = [2]float64{UvDot3(pos[v], b[0]), -UvDot3(pos[v], b[1])}
		}
	}
	return cornerUV, triChart
}
