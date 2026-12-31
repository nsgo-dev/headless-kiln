package scenelodshell

import (
	"math"
	"slices"
)

// Rings is a shell read as a stack of closed rings of as many vertices each, joined by strips of quads. Ring i's vertices line up with ring i+1's column by column.
type Rings struct {
	src *Source
	// n is how many columns every ring has.
	n int
	// pos holds the rings' positions, ring by ring; a pole is a ring whose vertices all lie on one point.
	pos  [][]Vec
	pole []bool
	// strips[k] joins ring k to ring k+1, one cell for each column i, between columns i and i+1.
	strips [][]cell
	// caps close the shell flat over its first and its last ring; nil where it ends in a pole or an open border.
	caps [2]*ringCap
	// closed joins the last ring to the first, as in a torus: the last ring repeats the first.
	closed bool
	// regular is set where every ring is the affine image of a regular polygon, such as a circle or an ellipse, whose sides can be redrawn in any number, and nearly where some are only close to one, like a barrel with a dent. off is how far each ring lies from it.
	regular, nearly bool
	off             []float64
	// flat is set where every ring lies in a plane. Rings that are neither flat nor nearly regular are only the grid a sculpted surface came with, which says nothing about its shape.
	flat bool
	// Triangles is how many triangles the shell has.
	Triangles int

	nodes []node
	// at is the node of each ring by itself.
	at    []int32
	costs map[[2]int32]spanCost
	// seams and splits hold, once prepare has run, the rings and the columns the texture coordinates jump at.
	seams, splits []bool
	// settled holds what settle found for each bound.
	settled map[float64]eased
	// rounds holds what rounded found for each number of sides and start.
	rounds map[[2]float64][2]float64
	wide   []float64
	widest float64
	tall   float64
}

// cell is one quad of a strip: the source vertices at its corners, for a pole the same position twice, and its part.
type cell struct {
	lo0, lo1, hi1, hi0 int32
	part               int32
}

type ringCap struct {
	// at holds the source vertex over each column.
	at   []int32
	part int32
}

// walker holds the adjacency of one shell. Its vertices are the welded positions.
type walker struct {
	s    *Source
	tris []int32
	// edge holds the triangle that runs along each directed edge.
	edge  map[[2]int32]int32
	place map[int32]Vec
	// around counts the triangles at each position, and after holds the one behind it in the first of them.
	around map[int32]int
	after  map[int32]int32
	order  []int32
}

const (
	// maxColumns and maxRings bound the shells read as rings; larger ones are left to edge collapses.
	maxColumns = 512
	maxRings   = 1024
	// ringSeeds is how many loops of each kind FindRings starts from.
	ringSeeds = 6
)

// FindRings reads the shell made of tris, one of s.Shells, as a stack of rings, or returns nil when it is none.
func FindRings(s *Source, tris []int32) *Rings {
	if len(tris) < 5 || len(tris) > 2*maxColumns*maxRings {
		return nil
	}
	w := &walker{s: s, tris: tris, edge: make(map[[2]int32]int32, 3*len(tris)), place: map[int32]Vec{}, around: map[int32]int{}, after: map[int32]int32{}}
	s.Weld()
	for _, t := range tris {
		v := w.corners(t)
		if v[0] == v[1] || v[1] == v[2] || v[2] == v[0] {
			return nil
		}
		for k := range 3 {
			e := [2]int32{v[k], v[(k+1)%3]}
			if _, twice := w.edge[e]; twice {
				return nil
			}
			w.edge[e] = t
			if _, ok := w.place[v[k]]; !ok {
				w.place[v[k]] = s.Pos[s.Tris[t][k]]
				w.after[v[k]] = v[(k+1)%3]
				w.order = append(w.order, v[k])
			}
			w.around[v[k]]++
		}
	}
	var best *Rings
	for _, seed := range w.seeds() {
		// The fewest rings that cover the shell make the plainest reading: an extruded outline is two rings of many columns, not many rings of four.
		if r := w.read(seed); r != nil && (r.nearly || r.flat) && (best == nil || len(r.pos) < len(best.pos)) {
			best = r
			if len(r.pos) <= 2 {
				break
			}
		}
	}
	return best
}

func (w *walker) corners(t int32) [3]int32 {
	tri := w.s.Tris[t]
	return [3]int32{w.s.weld[tri[0]], w.s.weld[tri[1]], w.s.weld[tri[2]]}
}

// corner returns the source vertex triangle t has on position v.
func (w *walker) corner(t, v int32) int32 {
	for k, c := range w.corners(t) {
		if c == v {
			return w.s.Tris[t][k]
		}
	}
	return -1
}

// apex returns the corner of t off the edge from a to b.
func (w *walker) apex(t, a, b int32) int32 {
	for _, c := range w.corners(t) {
		if c != a && c != b {
			return c
		}
	}
	return -1
}

func (w *walker) normal(t int32) Vec {
	c := w.corners(t)
	return unit(cross(sub(w.place[c[1]], w.place[c[0]]), sub(w.place[c[2]], w.place[c[0]])))
}

// link returns the positions around v in order, when triangles close all the way round it.
func (w *walker) link(v int32) []int32 {
	start := w.after[v]
	var out []int32
	for at := start; ; {
		out = append(out, at)
		t, ok := w.edge[[2]int32{v, at}]
		if !ok || len(out) > w.around[v] {
			return nil
		}
		if at = w.apex(t, v, at); at == start {
			break
		}
	}
	if len(out) != w.around[v] {
		return nil
	}
	return out
}

// seeds returns the loops a stack of rings may start from: the open borders, the outlines of flat faces, the links of the poles and the straight lines of a grid.
func (w *walker) seeds() [][]int32 {
	var out [][]int32
	take := func(loops [][]int32) {
		slices.SortStableFunc(loops, func(a, b []int32) int { return len(b) - len(a) })
		for i, l := range loops {
			if i == ringSeeds {
				break
			}
			if len(l) >= 3 && len(l) <= maxColumns {
				out = append(out, l)
			}
		}
	}
	take(w.borders())
	take(w.outlines())
	poles := slices.Clone(w.order)
	slices.SortStableFunc(poles, func(a, b int32) int { return w.around[b] - w.around[a] })
	var links [][]int32
	for _, v := range poles[:min(len(poles), ringSeeds)] {
		if l := w.link(v); l != nil {
			links = append(links, l)
		}
	}
	take(links)
	take(w.straights())
	return out
}

// borders returns the loops of the shell's open edges, in the direction the triangles beside them run.
func (w *walker) borders() [][]int32 {
	next := map[int32]int32{}
	var starts []int32
	for _, t := range w.tris {
		c := w.corners(t)
		for k := range 3 {
			a, b := c[k], c[(k+1)%3]
			if _, ok := w.edge[[2]int32{b, a}]; ok {
				continue
			}
			if _, twice := next[a]; twice {
				return nil
			}
			next[a] = b
			starts = append(starts, a)
		}
	}
	return chains(next, starts)
}

// chains follows next from each of starts and returns the loops that close.
func chains(next map[int32]int32, starts []int32) [][]int32 {
	var out [][]int32
	seen := map[int32]bool{}
	for _, s := range starts {
		if seen[s] {
			continue
		}
		var loop []int32
		at, ok := s, true
		for ok && !seen[at] {
			seen[at] = true
			loop = append(loop, at)
			at, ok = next[at]
		}
		if ok && at == s {
			out = append(out, loop)
		}
	}
	return out
}

// outlines returns the outlines of the shell's flat faces of three triangles and more that have no hole and no corner inside.
func (w *walker) outlines() [][]int32 {
	var out [][]int32
	done := make(map[int32]bool, len(w.tris))
	for _, t := range w.tris {
		if done[t] {
			continue
		}
		done[t] = true
		n := w.normal(t)
		face := []int32{t}
		in := map[int32]bool{t: true}
		for i := 0; i < len(face); i++ {
			c := w.corners(face[i])
			for k := range 3 {
				o, ok := w.edge[[2]int32{c[(k+1)%3], c[k]}]
				if ok && !done[o] && dot(w.normal(o), n) > 0.99999 {
					done[o], in[o] = true, true
					face = append(face, o)
				}
			}
		}
		if len(face) < 3 {
			continue
		}
		next := map[int32]int32{}
		var starts []int32
		inside := map[int32]bool{}
		for _, f := range face {
			c := w.corners(f)
			for k := range 3 {
				a, b := c[k], c[(k+1)%3]
				inside[a] = true
				if o, ok := w.edge[[2]int32{b, a}]; !ok || !in[o] {
					// Reversed, so that the loop runs with the triangles outside the face.
					next[b] = a
					starts = append(starts, b)
				}
			}
		}
		if loops := chains(next, starts); len(loops) == 1 && len(loops[0]) == len(inside) && len(face) == len(inside)-2 {
			out = append(out, loops[0])
		}
	}
	return out
}

// straights returns the loops that run straight across positions of six triangles, as the lines of a grid of quads split along a diagonal do.
func (w *walker) straights() [][]int32 {
	var from int32 = -1
	for _, v := range w.order {
		if w.around[v] == 6 {
			from = v
			break
		}
	}
	if from < 0 {
		return nil
	}
	l := w.link(from)
	if len(l) != 6 {
		return nil
	}
	var out [][]int32
	for k := range 3 {
		loop := []int32{from}
		prev, at := from, l[k]
		for at != from && len(loop) <= maxColumns {
			loop = append(loop, at)
			if w.around[at] != 6 {
				break
			}
			ring := w.link(at)
			i := slices.Index(ring, prev)
			if i < 0 || len(ring) != 6 {
				break
			}
			prev, at = at, ring[(i+3)%6]
		}
		if at == from {
			out = append(out, loop)
		}
	}
	return out
}

// stack is the rings, strips and end found walking from a loop to one side.
type stack struct {
	rings  [][]int32
	strips [][]cell
	cap    *ringCap
	pole   bool
	tris   int
	closed bool
}

// read walks from the loop seed to both sides and returns the rings when they cover the whole shell.
func (w *walker) read(seed []int32) *Rings {
	n := len(seed)
	up, ok := w.walk(seed)
	if !ok {
		return nil
	}
	rings := append([][]int32{seed}, up.rings...)
	strips := up.strips
	r := &Rings{src: w.s, n: n, closed: up.closed}
	r.caps[1] = up.cap
	pole := make([]bool, len(rings))
	pole[len(rings)-1] = up.pole
	tris := up.tris
	if !up.closed {
		down, ok := w.walk(reversed(seed))
		if !ok || down.closed {
			return nil
		}
		// The columns of the reversed loop run the other way.
		flipRow := func(row []cell) []cell {
			out := make([]cell, n)
			for i, c := range row {
				// Cell i of the reversed loop lies between its columns i and i+1, which are n-1-i and n-2-i here.
				out[(2*n-2-i)%n] = cell{lo0: c.hi1, lo1: c.hi0, hi1: c.lo0, hi0: c.lo1, part: c.part}
			}
			return out
		}
		var below [][]int32
		var belowStrips [][]cell
		for i := len(down.rings) - 1; i >= 0; i-- {
			below = append(below, reversed(down.rings[i]))
			belowStrips = append(belowStrips, flipRow(down.strips[i]))
		}
		rings = append(below, rings...)
		strips = append(belowStrips, strips...)
		pole = append(make([]bool, len(below)), pole...)
		pole[0] = pole[0] || down.pole
		if down.cap != nil {
			r.caps[0] = &ringCap{at: reversed(down.cap.at), part: down.cap.part}
		}
		tris += down.tris
	}
	if tris != len(w.tris) || len(rings) < 2 {
		return nil
	}
	for _, row := range strips {
		for _, c := range row {
			if c.part != row[0].part {
				return nil
			}
		}
	}
	r.strips, r.pole, r.Triangles = strips, pole, len(w.tris)
	for _, ring := range rings {
		row := make([]Vec, n)
		for i, v := range ring {
			row[i] = w.place[v]
		}
		r.pos = append(r.pos, row)
	}
	r.finish()
	return r
}

// walk reads strip after strip from the side of loop whose triangles run along it, until the shell ends.
func (w *walker) walk(loop []int32) (stack, bool) {
	var out stack
	n := len(loop)
	seed := loop
	for {
		if len(out.rings) > maxRings {
			return out, false
		}
		base := make([]int32, n)
		open := 0
		for i := range n {
			t, ok := w.edge[[2]int32{loop[i], loop[(i+1)%n]}]
			if !ok {
				open++
				continue
			}
			base[i] = t
		}
		if open == n {
			return out, true
		}
		if open > 0 {
			return out, false
		}
		on := make(map[int32]int, n)
		for i, v := range loop {
			if _, twice := on[v]; twice {
				return out, false
			}
			on[v] = i
		}
		apexes := make([]int32, n)
		flat := false
		for i := range n {
			apexes[i] = w.apex(base[i], loop[i], loop[(i+1)%n])
			if _, ok := on[apexes[i]]; ok {
				flat = true
			}
		}
		if flat {
			c, tris, ok := w.cap(loop, base, on)
			out.cap, out.tris = c, out.tris+tris
			return out, ok
		}
		// around[i] lists the positions ring i+1 has around loop[i], from the apex of the edge before it to that of the edge after it.
		around := make([][]int32, n)
		tris := n
		for i := range n {
			seq := []int32{apexes[i]}
			for {
				at := seq[len(seq)-1]
				t, ok := w.edge[[2]int32{loop[i], at}]
				if !ok || len(seq) > 2*n+8 {
					return out, false
				}
				next := w.apex(t, loop[i], at)
				if next == loop[(i+n-1)%n] {
					break
				}
				tris++
				seq = append(seq, next)
			}
			if seq[len(seq)-1] != apexes[(i+n-1)%n] {
				return out, false
			}
			slices.Reverse(seq)
			around[i] = seq
		}
		if tris == n {
			// Every fan has one position: a pole, which all of them share.
			for _, a := range apexes {
				if a != apexes[0] {
					return out, false
				}
			}
			row := make([]cell, n)
			for i := range n {
				t, a, b := base[i], loop[i], loop[(i+1)%n]
				tip := w.corner(t, apexes[0])
				row[i] = cell{lo0: w.corner(t, a), lo1: w.corner(t, b), hi0: tip, hi1: tip, part: w.s.Parts[t]}
			}
			out.rings, out.strips = append(out.rings, slices.Repeat(apexes[:1], n)), append(out.strips, row)
			out.pole, out.tris = true, out.tris+n
			return out, true
		}
		if tris != 2*n {
			return out, false
		}
		// The next loop in order, and where each fan starts and ends in it.
		next := make([]int32, 0, n)
		from := make([]int, n)
		for i := range n {
			from[i] = len(next)
			next = append(next, around[i][:len(around[i])-1]...)
		}
		if len(next) != n {
			return out, false
		}
		// Column i goes to the position shift further along next, which has to lie in its fan.
		best, bestLen := -1, math.Inf(1)
		for shift := from[0]; shift < from[0]+len(around[0]); shift++ {
			sum, ok := 0.0, true
			for i := range n {
				v := next[(i+shift)%n]
				if !slices.Contains(around[i], v) {
					ok = false
					break
				}
				sum += dist(w.place[loop[i]], w.place[v])
			}
			if ok && sum < bestLen*(1-1e-9) {
				best, bestLen = shift, sum
			}
		}
		if best < 0 {
			return out, false
		}
		above := make([]int32, n)
		for i := range n {
			above[i] = next[(i+best)%n]
		}
		row := make([]cell, n)
		for i := range n {
			j := (i + 1) % n
			lower := base[i]
			upper, ok := w.edge[[2]int32{above[j], above[i]}]
			if !ok || w.s.Parts[lower] != w.s.Parts[upper] {
				return out, false
			}
			pick := func(v int32) int32 {
				if c := w.corner(lower, v); c >= 0 {
					return c
				}
				return w.corner(upper, v)
			}
			c := cell{lo0: pick(loop[i]), lo1: pick(loop[j]), part: w.s.Parts[lower]}
			// The upper corners come from the triangle along the upper edge.
			c.hi0, c.hi1 = w.corner(upper, above[i]), w.corner(upper, above[j])
			if min(c.lo0, c.lo1, c.hi0, c.hi1) < 0 {
				return out, false
			}
			row[i] = c
		}
		out.strips, out.tris = append(out.strips, row), out.tris+2*n
		if slices.Contains(above, seed[0]) {
			// Back at the start: a torus, whose columns have to meet without a twist.
			if !slices.Equal(above, seed) {
				return out, false
			}
			out.rings, out.closed = append(out.rings, above), true
			return out, true
		}
		out.rings = append(out.rings, above)
		loop = above
	}
}

// cap gathers the flat face inside loop from the triangles base along it, whose corners all have to lie on it.
func (w *walker) cap(loop, base []int32, on map[int32]int) (*ringCap, int, bool) {
	n := len(loop)
	in := map[int32]bool{}
	face := []int32{base[0]}
	in[base[0]] = true
	normal := w.normal(base[0])
	for i := 0; i < len(face); i++ {
		if len(face) > n-2 {
			return nil, 0, false
		}
		c := w.corners(face[i])
		if w.s.Parts[face[i]] != w.s.Parts[base[0]] || dot(w.normal(face[i]), normal) < 0.999 {
			return nil, 0, false
		}
		for k := range 3 {
			a, b := c[k], c[(k+1)%3]
			ia, ok := on[a]
			if !ok {
				return nil, 0, false
			}
			if ib, ok := on[b]; ok && ib == (ia+1)%n {
				continue
			}
			o, ok := w.edge[[2]int32{b, a}]
			if !ok {
				return nil, 0, false
			}
			if !in[o] {
				in[o] = true
				face = append(face, o)
			}
		}
	}
	if len(face) != n-2 {
		return nil, 0, false
	}
	c := &ringCap{at: make([]int32, n), part: w.s.Parts[base[0]]}
	for i := range n {
		if !in[base[i]] {
			return nil, 0, false
		}
		c.at[i] = w.corner(base[i], loop[i])
	}
	return c, len(face), true
}

// finish turns flat poles into caps and measures the rings.
func (r *Rings) finish() {
	for end := range 2 {
		k, strip := 0, 0
		if end == 1 {
			k, strip = len(r.pos)-1, len(r.strips)-1
		}
		if !r.pole[k] || len(r.pos) < 3 {
			continue
		}
		rim := r.pos[1]
		if end == 1 {
			rim = r.pos[k-1]
		}
		if c := r.flatPole(r.strips[strip], rim, r.pos[k][0], end); c != nil {
			r.caps[end] = c
			if end == 0 {
				r.pos, r.pole, r.strips = r.pos[1:], r.pole[1:], r.strips[1:]
			} else {
				r.pos, r.pole, r.strips = r.pos[:k], r.pole[:k], r.strips[:strip]
			}
		}
	}
	r.regular, r.nearly, r.flat = true, true, true
	r.off, r.wide = make([]float64, len(r.pos)), make([]float64, len(r.pos))
	for k, ring := range r.pos {
		if r.pole[k] {
			continue
		}
		_, a, b, off := harmonic(ring)
		wide := max(length(a), length(b))
		r.widest = max(r.widest, wide)
		r.off[k], r.wide[k] = off, wide
		r.regular = r.regular && off <= 0.02*wide
		r.nearly = r.nearly && off <= 0.08*wide
		// Newell's normal, which any flat loop has however it winds.
		var n Vec
		c := mean(ring)
		for i := range ring {
			n = add(n, cross(sub(ring[i], c), sub(ring[(i+1)%len(ring)], c)))
		}
		n = unit(n)
		for _, p := range ring {
			r.flat = r.flat && math.Abs(dot(sub(p, c), n)) <= 0.02*wide
		}
	}
	for k := range r.strips {
		sum := 0.0
		for i := range r.n {
			sum += dist(r.pos[k][i], r.pos[k+1][i])
		}
		r.tall += sum / float64(r.n)
	}
}

// flatPole returns the fan row, between a rim and its pole tip, as a cap when it is flat and its texture coordinates run straight across it, or nil.
func (r *Rings) flatPole(row []cell, rim []Vec, tip Vec, end int) *ringCap {
	c := &ringCap{at: make([]int32, r.n), part: row[0].part}
	wide := 0.0
	for _, p := range rim {
		wide = max(wide, dist(p, tip))
	}
	normal := unit(cross(sub(rim[0], tip), sub(rim[max(1, r.n/4)], tip)))
	for i, p := range rim {
		if math.Abs(dot(sub(p, tip), normal)) > 1e-3*wide || row[i].part != c.part {
			return nil
		}
		c.at[i] = row[i].lo0
		if end == 0 {
			c.at[i] = row[i].hi0
		}
	}
	if len(r.src.UVs) == 0 {
		return c
	}
	// Straight across: each corner's share of the tip's coordinates is the same from both faces beside it and the tip has one of its own.
	uv := func(v int32) [2]float64 { return r.src.UVs[v] }
	at := func(i int) (lo0, lo1, apex int32) {
		if end == 0 {
			return row[i].hi0, row[i].hi1, row[i].lo0
		}
		return row[i].lo0, row[i].lo1, row[i].hi0
	}
	_, _, apex := at(0)
	var reach float64
	for i := range r.n {
		a, _, _ := at(i)
		reach = max(reach, math.Hypot(uv(a)[0]-uv(apex)[0], uv(a)[1]-uv(apex)[1]))
	}
	for i := range r.n {
		_, b, tip := at(i)
		next, _, _ := at((i + 1) % r.n)
		if math.Hypot(uv(tip)[0]-uv(apex)[0], uv(tip)[1]-uv(apex)[1]) > 0.02*reach || math.Hypot(uv(b)[0]-uv(next)[0], uv(b)[1]-uv(next)[1]) > 0.02*reach {
			return nil
		}
	}
	return c
}

// Cut reports whether a seam of uvs, the texture coordinates of the source's vertices, that runs along a column ends between two rings, inside the texture's chart, as those an unwrapper cuts to flatten a round surface do.
func (r *Rings) Cut(uvs [][2]float64) bool {
	jumps := func(a, b int32) bool {
		return math.Hypot(uvs[a][0]-uvs[b][0], uvs[a][1]-uvs[b][1]) > 1e-4
	}
	for k, row := range r.strips {
		if r.pole[k] || r.pole[k+1] {
			continue
		}
		for i, b := range row {
			if a := row[(i+r.n-1)%r.n]; jumps(a.lo1, b.lo0) != jumps(a.hi1, b.hi0) {
				return true
			}
		}
	}
	return false
}

// harmonic fits the affine image of a circle to ring, center + a cos + b sin at even steps, and returns the farthest a vertex lies from it.
func harmonic(ring []Vec) (center, a, b Vec, off float64) {
	n := len(ring)
	center = mean(ring)
	for i, p := range ring {
		t := 2 * math.Pi * float64(i) / float64(n)
		d := sub(p, center)
		a, b = add(a, scale(d, math.Cos(t)*2/float64(n))), add(b, scale(d, math.Sin(t)*2/float64(n)))
	}
	for i, p := range ring {
		t := 2 * math.Pi * float64(i) / float64(n)
		off = max(off, dist(p, add(center, add(scale(a, math.Cos(t)), scale(b, math.Sin(t))))))
	}
	return center, a, b, off
}
