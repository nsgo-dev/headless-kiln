package snowcover

import (
	"container/heap"
	"math"
	"slices"
)

// vert is a grid sample on an owner's upper surface, in the grid's (u, v) and its height w along the cover direction.
type vert struct {
	u, v, h, thick float64
	dist           float64
	tri            int32
}

// shell builds owner's closed shell from the sheets of labels, or nil when the owner receives none, and records its size in st.
func (c *cover) shell(owner int32, labels []int32, st *Stats) *Shell {
	ownerOf := func(k int) int32 {
		if labels[k] < 0 {
			return -1
		}
		return c.tris[c.smp[labels[k]].tri].Owner
	}
	index := map[int]int32{}
	var verts []vert
	vid := func(k int) int32 {
		if id, ok := index[k]; ok {
			return id
		}
		s := c.smp[k]
		id := int32(len(verts))
		verts = append(verts, vert{u: c.u0 + float64(k%c.nu)*c.edge, v: c.v0 + float64(k/c.nu)*c.edge, h: s.h, thick: s.thick, tri: s.tri})
		index[k] = id
		return id
	}
	height := func(k int) float64 { return c.smp[k].h }
	var tris [][3]int32
	emit := func(a, b, d int) {
		ha, hb, hd := height(a), height(b), height(d)
		if math.Max(ha, math.Max(hb, hd))-math.Min(ha, math.Min(hb, hd)) > c.maxStep*1.5 {
			return
		}
		tris = append(tris, [3]int32{vid(a), vid(b), vid(d)})
	}
	for j := 0; j+1 < c.nv; j++ {
		for i := 0; i+1 < c.nu; i++ {
			a := j*c.nu + i
			b, cc, d := a+1, a+1+c.nu, a+c.nu
			corners := [4]int{a, b, cc, d}
			// The cell belongs to the sheet most of its corners are on, the first such corner's on a tie.
			lab, best := int32(-1), 0
			for _, k := range corners {
				if labels[k] < 0 || ownerOf(k) != owner {
					continue
				}
				m := 0
				for _, q := range corners {
					if labels[q] == labels[k] {
						m++
					}
				}
				if m > best {
					lab, best = labels[k], m
				}
			}
			if best < 3 {
				continue
			}
			var in [4]bool
			n := 0
			for q, k := range corners {
				in[q] = labels[k] == lab
				if in[q] {
					n++
				}
			}
			switch {
			case n == 4 && (i+j)%2 == 0:
				emit(a, b, cc)
				emit(a, cc, d)
			case n == 4:
				emit(a, b, d)
				emit(b, cc, d)
			case n == 3 && !in[0]:
				emit(b, cc, d)
			case n == 3 && !in[1]:
				emit(a, cc, d)
			case n == 3 && !in[2]:
				emit(a, b, d)
			case n == 3 && !in[3]:
				emit(a, b, cc)
			}
		}
	}
	if len(tris) == 0 {
		return nil
	}
	verts, tris = splitPinches(verts, tris)
	next, prev := boundary(len(verts), tris)
	orig := slices.Clone(verts)
	for range smoothPasses {
		moved := make([][2]float64, len(verts))
		for v := range verts {
			moved[v] = [2]float64{verts[v].u, verts[v].v}
			if next[v] < 0 {
				continue
			}
			p, n := verts[prev[v]], verts[next[v]]
			moved[v] = [2]float64{0.5*verts[v].u + 0.25*(p.u+n.u), 0.5*verts[v].v + 0.25*(p.v+n.v)}
		}
		for v := range verts {
			verts[v].u, verts[v].v = moved[v][0], moved[v][1]
		}
	}
	c.reachOver(verts, next, prev)
	unfold(verts, orig, tris, c.edge)
	edgeDistances(verts, tris, next)
	return c.assemble(owner, verts, tris, next, st)
}

// reachOver moves each rim vertex at the edge of the surface under it out across the cover direction to where that surface ends, found by bisecting the columns towards the next sample, and Lip beyond, drooping by half Lip as it hangs over. A rim where the surface goes on, as at a bare patch or where the sky closes in, stays where it is.
func (c *cover) reachOver(verts []vert, next, prev []int32) {
	type move struct{ u, v, h float64 }
	moves := make([]move, len(verts))
	down := scale(c.d, -1)
	wTop := c.bvhTop
	probe := func(vt vert, du, dv, t float64) bool {
		ti, hit, ok := c.bvh.ClosestHit(c.world(vt.u+du*t, vt.v+dv*t, wTop), down, 0, c.far, -1)
		return ok && c.facing[ti] && c.tris[ti].Owner == c.tris[vt.tri].Owner && math.Abs(wTop-hit-vt.h) <= c.maxStep*t/c.edge+c.eps
	}
	for v, vt := range verts {
		moves[v] = move{vt.u, vt.v, vt.h}
		if next[v] < 0 {
			continue
		}
		p, n := verts[prev[v]], verts[next[v]]
		tu, tv := n.u-p.u, n.v-p.v
		l := math.Hypot(tu, tv)
		if l == 0 {
			continue
		}
		// The surface lies to the left of the rim, so outward is to its right.
		du, dv := tv/l, -tu/l
		if probe(vt, du, dv, c.edge) {
			continue
		}
		lo, hi := 0.0, c.edge
		for range 6 {
			mid := (lo + hi) / 2
			if probe(vt, du, dv, mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		reach := lo + c.o.Lip
		moves[v] = move{vt.u + du*reach, vt.v + dv*reach, vt.h - c.o.Lip/2}
	}
	for v := range verts {
		verts[v].u, verts[v].v, verts[v].h = moves[v].u, moves[v].v, moves[v].h
	}
}

// unfold puts back where they were sampled the moved vertices of every triangle that smoothing or reaching over turned over across the cover direction, until none is.
func unfold(verts, orig []vert, tris [][3]int32, edge float64) {
	minArea := 1e-6 * edge * edge
	for range 8 {
		changed := false
		for _, t := range tris {
			a, b, d := verts[t[0]], verts[t[1]], verts[t[2]]
			if (b.u-a.u)*(d.v-a.v)-(b.v-a.v)*(d.u-a.u) > minArea {
				continue
			}
			for _, v := range t {
				if verts[v].u != orig[v].u || verts[v].v != orig[v].v || verts[v].h != orig[v].h {
					verts[v] = orig[v]
					changed = true
				}
			}
		}
		if !changed {
			return
		}
	}
}

// splitPinches gives every vertex where two fans of triangles touch only at a point a copy for each further fan, so the surface is a manifold with boundary.
func splitPinches(verts []vert, tris [][3]int32) ([]vert, [][3]int32) {
	type corner struct{ tri, k int }
	inc := make([][]corner, len(verts))
	for t, tr := range tris {
		for k, v := range tr {
			inc[v] = append(inc[v], corner{t, k})
		}
	}
	for v := range inc {
		cs := inc[v]
		if len(cs) < 2 {
			continue
		}
		parent := make([]int, len(cs))
		for i := range parent {
			parent[i] = i
		}
		find := func(i int) int {
			for parent[i] != i {
				parent[i] = parent[parent[i]]
				i = parent[i]
			}
			return i
		}
		byOther := map[int32]int{}
		for i, cn := range cs {
			tr := tris[cn.tri]
			for _, o := range [2]int32{tr[(cn.k+1)%3], tr[(cn.k+2)%3]} {
				if j, ok := byOther[o]; ok {
					a, b := find(i), find(j)
					if a != b {
						parent[max(a, b)] = min(a, b)
					}
				} else {
					byOther[o] = i
				}
			}
		}
		copies := map[int]int32{}
		for i, cn := range cs {
			r := find(i)
			if r == find(0) {
				continue
			}
			id, ok := copies[r]
			if !ok {
				id = int32(len(verts))
				verts = append(verts, verts[v])
				copies[r] = id
			}
			tris[cn.tri][cn.k] = id
		}
	}
	return verts, tris
}

// boundary returns, for each vertex on the edge of the surface, the next and previous vertex along it, counter-clockwise around the surface seen from the cover direction; -1 for an inner vertex.
func boundary(n int, tris [][3]int32) (next, prev []int32) {
	count := map[[2]int32]int{}
	key := func(a, b int32) [2]int32 { return [2]int32{min(a, b), max(a, b)} }
	for _, t := range tris {
		for k := range 3 {
			count[key(t[k], t[(k+1)%3])]++
		}
	}
	next, prev = make([]int32, n), make([]int32, n)
	for i := range next {
		next[i], prev[i] = -1, -1
	}
	for _, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if count[key(a, b)] == 1 {
				next[a], prev[b] = b, a
			}
		}
	}
	return next, prev
}

// edgeDistances sets each vertex's distance across the surface to its nearest boundary vertex.
func edgeDistances(verts []vert, tris [][3]int32, next []int32) {
	adj := make([][]int32, len(verts))
	for _, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			adj[a] = append(adj[a], b)
			adj[b] = append(adj[b], a)
		}
	}
	h := &distHeap{}
	for v := range verts {
		verts[v].dist = math.Inf(1)
		if next[v] >= 0 {
			verts[v].dist = 0
			h.push(distItem{0, int32(v), int32(v)})
		}
	}
	for h.len() > 0 {
		it := h.pop()
		if it.dist > verts[it.idx].dist {
			continue
		}
		a := verts[it.idx]
		for _, b := range adj[it.idx] {
			nd := it.dist + math.Hypot(verts[b].u-a.u, verts[b].v-a.v)
			if nd < verts[b].dist {
				verts[b].dist = nd
				h.push(distItem{nd, b, it.src})
			}
		}
	}
}

// assemble lays the upper surface at its depth over the source, the bottom just under the source and a wall along the boundary between them, and smooths the normals of each surface apart.
func (c *cover) assemble(owner int32, verts []vert, tris [][3]int32, next []int32, st *Stats) *Shell {
	n := len(verts)
	r := c.o.Thickness + c.o.Lip
	sink := sinkRatio * c.o.Thickness
	sh := &Shell{Owner: owner, Top: n, TopTriangles: len(tris)}
	sh.Positions = make([][3]float64, 2*n)
	sh.UVs = make([][2]float64, 2*n)
	for v, vt := range verts {
		x := math.Min(vt.dist/r, 1)
		depth := vt.thick * math.Sqrt(math.Max(0, 1-(1-x)*(1-x)))
		st.MaxThickness = math.Max(st.MaxThickness, depth)
		sh.Positions[v] = c.world(vt.u, vt.v, vt.h+depth)
		sh.Positions[n+v] = c.world(vt.u, vt.v, vt.h-sink)
		sh.UVs[v] = [2]float64{vt.u, -vt.v}
		sh.UVs[n+v] = sh.UVs[v]
	}
	idx := make([]uint32, 0, 6*len(tris))
	for _, t := range tris {
		idx = append(idx, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}
	for _, t := range tris {
		idx = append(idx, uint32(n)+uint32(t[0]), uint32(n)+uint32(t[2]), uint32(n)+uint32(t[1]))
	}
	surface := len(idx)
	for a := range n {
		b := next[a]
		if b < 0 {
			continue
		}
		ua, ub := uint32(a), uint32(b)
		idx = append(idx, ub, ua, ua+uint32(n), ub, ua+uint32(n), ub+uint32(n))
	}
	sh.Indices = idx
	sh.Normals = make([][3]float64, 2*n)
	for t := 0; t < surface; t += 3 {
		a, b, d := idx[t], idx[t+1], idx[t+2]
		fn := cross(sub(sh.Positions[b], sh.Positions[a]), sub(sh.Positions[d], sh.Positions[a]))
		for _, v := range [3]uint32{a, b, d} {
			sh.Normals[v] = add(sh.Normals[v], fn)
		}
	}
	for v := range sh.Normals {
		if l := length(sh.Normals[v]); l > 0 {
			sh.Normals[v] = scale(sh.Normals[v], 1/l)
		} else if v < n {
			sh.Normals[v] = c.d
		} else {
			sh.Normals[v] = scale(c.d, -1)
		}
	}
	st.Vertices = len(sh.Positions)
	st.Triangles = len(idx) / 3
	return sh
}

type distItem struct {
	dist     float64
	idx, src int32
}

// distHeap is a min-heap of distItem ordered by distance, then index, then source, so ties pop the same way on every run.
type distHeap struct{ items []distItem }

func (h *distHeap) Len() int { return len(h.items) }
func (h *distHeap) Less(i, j int) bool {
	a, b := h.items[i], h.items[j]
	if a.dist != b.dist {
		return a.dist < b.dist
	}
	if a.idx != b.idx {
		return a.idx < b.idx
	}
	return a.src < b.src
}
func (h *distHeap) Swap(i, j int) { h.items[i], h.items[j] = h.items[j], h.items[i] }
func (h *distHeap) Push(x any)    { h.items = append(h.items, x.(distItem)) }
func (h *distHeap) Pop() any {
	it := h.items[len(h.items)-1]
	h.items = h.items[:len(h.items)-1]
	return it
}
func (h *distHeap) push(it distItem) { heap.Push(h, it) }
func (h *distHeap) pop() distItem    { return heap.Pop(h).(distItem) }
func (h *distHeap) len() int         { return len(h.items) }
