package sceneuvslim

import (
	"container/heap"
	"math"
	"slices"
)

// Surface is a triangle mesh to cut into charts, its triangles joined across the sides they share.
type Surface struct {
	pos  [][3]float64
	tris [][3]int32
	// opp is, for side k of triangle t at 3t+k, from its corner k to the next, the side of the triangle it is joined to, or -1. A cut takes the link from both sides. Charts being worked on in parallel share the slices, each only touching the entries of its own triangles, which link to no others.
	opp []int32
	// near is opp as it was before any cut, and the sides at creases as well, whose links come cut. Along it charts may be joined again.
	near   []int32
	crease []bool
	normal [][3]float64
	area   []float64
	at     []int32 // each triangle's place in the chart it is in now
}

// Join is what becomes of a side two triangles share.
type Join uint8

const (
	Joined Join = iota
	Crease      // cut, unless what lies on one side of it is too small for a chart of its own
	Cut
)

// NewSurface joins the triangles of tris, which index pos, across every side that exactly two of them run along in opposite directions, as join says for the side from vertex a to b between the triangles t and o.
func NewSurface(pos [][3]float64, tris [][3]int32, join func(a, b int32, t, o int32) Join) *Surface {
	s := &Surface{pos: pos, tris: tris, opp: make([]int32, 3*len(tris)), near: make([]int32, 3*len(tris)), crease: make([]bool, 3*len(tris)), normal: make([][3]float64, len(tris)), area: make([]float64, len(tris)), at: make([]int32, len(tris))}
	for t, tri := range tris {
		n := cross3(sub3(pos[tri[1]], pos[tri[0]]), sub3(pos[tri[2]], pos[tri[0]]))
		l := math.Sqrt(dot3(n, n))
		s.area[t] = l / 2
		if l > 0 {
			s.normal[t] = scale3(n, 1/l)
		}
	}
	// Sides are filed under their lower vertex.
	from := make([]int32, len(pos)+1)
	each := func(f func(h, a, b int32)) {
		for t, tri := range tris {
			for k := range 3 {
				f(int32(3*t+k), tri[k], tri[(k+1)%3])
			}
		}
	}
	each(func(_, a, b int32) { from[min(a, b)+1]++ })
	for v := range pos {
		from[v+1] += from[v]
	}
	type side struct{ high, h int32 }
	list := make([]side, len(s.opp))
	fill := slices.Clone(from[:len(pos)])
	each(func(h, a, b int32) {
		s.opp[h], s.near[h] = -1, -1
		list[fill[min(a, b)]] = side{max(a, b), h}
		fill[min(a, b)]++
	})
	for v := range pos {
		run := list[from[v]:from[v+1]]
		slices.SortFunc(run, func(a, b side) int {
			if a.high != b.high {
				return int(a.high - b.high)
			}
			return int(a.h - b.h)
		})
		for i := 0; i < len(run); {
			j := i + 1
			for j < len(run) && run[j].high == run[i].high {
				j++
			}
			if j == i+2 && run[i].high != int32(v) {
				g, h := run[i].h, run[i+1].h
				if s.start(g) != s.start(h) {
					switch join(int32(v), run[i].high, g/3, h/3) {
					case Joined:
						s.opp[g], s.opp[h] = h, g
						s.near[g], s.near[h] = h, g
					case Crease:
						s.near[g], s.near[h] = h, g
						s.crease[g], s.crease[h] = true, true
					}
				}
			}
			i = j
		}
	}
	return s
}

func (s *Surface) start(h int32) int32 { return s.tris[h/3][h%3] }
func (s *Surface) end(h int32) int32   { return s.start(after(h)) }

// after is the side that follows h in its triangle.
func after(h int32) int32 {
	if h%3 == 2 {
		return h - 2
	}
	return h + 1
}

func (s *Surface) sever(h int32) {
	if o := s.opp[h]; o >= 0 {
		s.opp[h], s.opp[o] = -1, -1
	}
}

// Pieces groups faces, or all of the surface when faces is nil, into sets joined across sides, each ascending, in the order of their first triangles. Links must not leave faces.
func (s *Surface) Pieces(faces []int32) [][]int32 {
	if faces == nil {
		faces = make([]int32, len(s.tris))
		for i := range faces {
			faces[i] = int32(i)
		}
	}
	for _, t := range faces {
		s.at[t] = -1
	}
	var out [][]int32
	for _, f := range faces {
		if s.at[f] >= 0 {
			continue
		}
		s.at[f] = 0
		set := []int32{f}
		for i := 0; i < len(set); i++ {
			for k := range int32(3) {
				if o := s.opp[3*set[i]+k]; o >= 0 && s.at[o/3] < 0 {
					s.at[o/3] = 0
					set = append(set, o/3)
				}
			}
		}
		slices.Sort(set)
		out = append(out, set)
	}
	return out
}

// patch is a set of triangles with vertices of its own: corners are one vertex where the triangles between them are joined.
type patch struct {
	faces []int32
	tris  [][3]int32
	pos   [][3]float64
	loops [][]int32
}

func (s *Surface) patch(faces []int32) *patch {
	p := &patch{faces: faces, tris: make([][3]int32, len(faces))}
	root := make([]int32, 3*len(faces))
	for i, t := range faces {
		s.at[t] = int32(i)
		for k := range 3 {
			root[3*i+k] = int32(3*i + k)
		}
	}
	find := func(c int32) int32 {
		for root[c] != c {
			root[c] = root[root[c]]
			c = root[c]
		}
		return c
	}
	join := func(a, b int32) {
		a, b = find(a), find(b)
		root[max(a, b)] = min(a, b)
	}
	for i, t := range faces {
		for k := range int32(3) {
			o := s.opp[3*t+k]
			if o < 3*t+k {
				continue
			}
			j := 3 * s.at[o/3]
			join(3*int32(i)+k, j+after(o)%3)
			join(3*int32(i)+(k+1)%3, j+o%3)
		}
	}
	// A corner's root is the lowest of its vertex, so it is met first.
	number := make([]int32, len(root))
	for c := range root {
		r := find(int32(c))
		if r == int32(c) {
			number[c] = int32(len(p.pos))
			p.pos = append(p.pos, s.pos[s.tris[faces[c/3]][c%3]])
		}
		p.tris[c/3][c%3] = number[r]
	}
	// A vertex has its triangles in one fan, so at most one side leaves it along the boundary.
	next := make([]int32, len(p.pos))
	for i := range next {
		next[i] = -1
	}
	for i, t := range faces {
		for k := range 3 {
			if s.opp[3*t+int32(k)] < 0 {
				next[p.tris[i][k]] = p.tris[i][(k+1)%3]
			}
		}
	}
	p.loops = follow(next)
	return p
}

// handles is how far the patch is from a disk beside its loops: twice the number of its handles.
func (p *patch) handles() int {
	rim := 0
	for _, l := range p.loops {
		rim += len(l)
	}
	edges := (3*len(p.tris) + rim) / 2
	return 2 - len(p.loops) - (len(p.pos) - edges + len(p.tris))
}

func (p *patch) disk() bool { return len(p.loops) == 1 && p.handles() == 0 }

// links are a patch's edges by vertex: those of v are at from[v] to from[v+1], each with the vertex it leads to, v itself in of, and the side of the surface it is.
type links struct {
	from         []int32
	to, of, side []int32
	cost         []float64
}

// links lists the edges of p at the cost of seaming them, leaving out those on its boundary.
func (s *Surface) links(p *patch) *links {
	l := &links{from: make([]int32, len(p.pos)+1)}
	each := func(f func(a, b, h int32)) {
		for i, t := range p.faces {
			for k := range int32(3) {
				h := 3*t + k
				if s.opp[h] > h {
					f(p.tris[i][k], p.tris[i][(k+1)%3], h)
				}
			}
		}
	}
	each(func(a, b, _ int32) { l.from[a+1]++; l.from[b+1]++ })
	for v := range p.pos {
		l.from[v+1] += l.from[v]
	}
	n := l.from[len(p.pos)]
	l.to, l.of, l.side, l.cost = make([]int32, n), make([]int32, n), make([]int32, n), make([]float64, n)
	fill := slices.Clone(l.from[:len(p.pos)])
	each(func(a, b, h int32) {
		c := s.cost(h)
		for _, e := range [2][2]int32{{a, b}, {b, a}} {
			i := fill[e[0]]
			l.to[i], l.of[i], l.side[i], l.cost[i] = e[1], e[0], h, c
			fill[e[0]]++
		}
	})
	return l
}

// cost is what a seam along side h costs: its length, less in a crease, where a seam shows less, and more in front, towards +Z, where most models are looked at.
func (s *Surface) cost(h int32) float64 {
	a, b := s.pos[s.start(h)], s.pos[s.end(h)]
	d := sub3(b, a)
	length := math.Sqrt(dot3(d, d))
	o := s.near[h]
	if o < 0 || length == 0 {
		return length
	}
	n, m := s.normal[h/3], s.normal[o/3]
	// The sine of the angle the surface turns by across the side, above zero where it is hollow.
	turn := dot3(cross3(m, n), d) / length
	return length * (1 - 0.6*min(max(turn, 0)*2, 1)) * (1 + max(n[2]+m[2], 0)/2)
}

type reach struct {
	v    int32
	dist float64
}

type reachHeap []reach

func (h reachHeap) Len() int { return len(h) }
func (h reachHeap) Less(i, j int) bool {
	return h[i].dist < h[j].dist || h[i].dist == h[j].dist && h[i].v < h[j].v
}
func (h reachHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *reachHeap) Push(x any)   { *h = append(*h, x.(reach)) }
func (h *reachHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// paths finds the cheapest way along l from the nearest of sources to every vertex: the distances, and the link each was reached over, -1 for sources and what is out of reach.
func (l *links) paths(sources []int32) (dist []float64, by []int32) {
	n := len(l.from) - 1
	dist, by = make([]float64, n), make([]int32, n)
	for i := range dist {
		dist[i], by[i] = math.Inf(1), -1
	}
	var h reachHeap
	for _, v := range sources {
		dist[v] = 0
		h = append(h, reach{v, 0})
	}
	heap.Init(&h)
	for len(h) > 0 {
		r := heap.Pop(&h).(reach)
		if r.dist > dist[r.v] {
			continue
		}
		for i := l.from[r.v]; i < l.from[r.v+1]; i++ {
			if d := r.dist + l.cost[i]; d < dist[l.to[i]] {
				dist[l.to[i]], by[l.to[i]] = d, i
				heap.Push(&h, reach{l.to[i], d})
			}
		}
	}
	return dist, by
}

// farthest is the vertex with the greatest distance, the first of equals.
func farthest(dist []float64) int32 {
	best := int32(0)
	for v, d := range dist {
		if d > dist[best] && !math.IsInf(d, 1) || math.IsInf(dist[best], 1) {
			best = int32(v)
		}
	}
	return best
}

// open cuts the surface along the cheapest ways found until the patch of faces is a disk, and returns that patch.
func (s *Surface) open(faces []int32) *patch {
	for {
		p := s.patch(faces)
		switch {
		case p.disk():
			return p
		case p.handles() > 0:
			if !s.cutHandles(p) {
				return p
			}
		case len(p.loops) == 0:
			// A closed surface is opened between two far ends of it.
			l := s.links(p)
			d, _ := l.paths([]int32{0})
			d, _ = l.paths([]int32{farthest(d)})
			d, by := l.paths([]int32{farthest(d)})
			if !s.cutWay(l, by, farthest(d)) {
				return p
			}
		default:
			// The boundaries are joined by the shortest way from the longest of them to another.
			l := s.links(p)
			d, by := l.paths(p.loops[0])
			best := int32(-1)
			for _, loop := range p.loops[1:] {
				for _, v := range loop {
					if !math.IsInf(d[v], 1) && (best < 0 || d[v] < d[best]) {
						best = v
					}
				}
			}
			if best < 0 || !s.cutWay(l, by, best) {
				return p
			}
		}
	}
}

// cutWay cuts the surface along the way paths found to v, and reports false when there is none.
func (s *Surface) cutWay(l *links, by []int32, v int32) bool {
	if by[v] < 0 {
		return false
	}
	for by[v] >= 0 {
		i := by[v]
		s.sever(l.side[i])
		v = l.of[i]
	}
	return true
}

// cutHandles cuts a patch with handles into one without: along every side that a tree of the triangles, grown from the first over the nearest ones, does not cross, without the ends that lead nowhere. It reports false when there is nothing to cut.
func (s *Surface) cutHandles(p *patch) bool {
	n := len(p.faces)
	centre := func(i int32) [3]float64 {
		t := p.tris[i]
		return scale3(add3(add3(p.pos[t[0]], p.pos[t[1]]), p.pos[t[2]]), 1.0/3)
	}
	crossed := make([]bool, 3*n)
	dist := make([]float64, n)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	dist[0] = 0
	done := make([]bool, n)
	over := make([]int32, n)
	h := reachHeap{{0, 0}}
	for len(h) > 0 {
		r := heap.Pop(&h).(reach)
		if done[r.v] {
			continue
		}
		done[r.v] = true
		if r.v != 0 {
			o := s.opp[over[r.v]]
			crossed[3*s.at[over[r.v]/3]+over[r.v]%3] = true
			crossed[3*s.at[o/3]+o%3] = true
		}
		for k := range int32(3) {
			side := 3*p.faces[r.v] + k
			o := s.opp[side]
			if o < 0 {
				continue
			}
			j := s.at[o/3]
			d := sub3(centre(r.v), centre(j))
			if nd := r.dist + math.Sqrt(dot3(d, d)); !done[j] && nd < dist[j] {
				dist[j], over[j] = nd, side
				heap.Push(&h, reach{j, nd})
			}
		}
	}
	// What the tree does not cross joins every vertex; an end that is not on the boundary is taken back.
	l := &links{from: make([]int32, len(p.pos)+1)}
	type edge struct{ a, b, side int32 }
	var edges []edge
	for i, t := range p.faces {
		for k := range int32(3) {
			side := 3*t + k
			if o := s.opp[side]; o > side && !crossed[3*i+int(k)] {
				edges = append(edges, edge{p.tris[i][k], p.tris[i][(k+1)%3], side})
			}
		}
	}
	count := make([]int32, len(p.pos))
	for _, e := range edges {
		l.from[e.a+1]++
		l.from[e.b+1]++
		count[e.a]++
		count[e.b]++
	}
	for v := range p.pos {
		l.from[v+1] += l.from[v]
	}
	l.side = make([]int32, 2*len(edges))
	fill := slices.Clone(l.from[:len(p.pos)])
	for i, e := range edges {
		l.side[fill[e.a]], l.side[fill[e.b]] = int32(i), int32(i)
		fill[e.a]++
		fill[e.b]++
	}
	for _, loop := range p.loops {
		for _, v := range loop {
			count[v] += 2
		}
	}
	gone := make([]bool, len(edges))
	var ends []int32
	for v, c := range count {
		if c == 1 {
			ends = append(ends, int32(v))
		}
	}
	for i := 0; i < len(ends); i++ {
		v := ends[i]
		for _, e := range l.side[l.from[v]:l.from[v+1]] {
			if gone[e] {
				continue
			}
			gone[e] = true
			o := edges[e].a + edges[e].b - v
			if count[o]--; count[o] == 1 {
				ends = append(ends, o)
			}
		}
	}
	cut := false
	for i, e := range edges {
		if !gone[i] {
			s.sever(e.side)
			cut = true
		}
	}
	return cut
}

func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add3(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale3(a [3]float64, f float64) [3]float64 {
	return [3]float64{a[0] * f, a[1] * f, a[2] * f}
}
func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
