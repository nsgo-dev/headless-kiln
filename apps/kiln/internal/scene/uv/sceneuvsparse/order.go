// Package sceneuvsparse solves the sparse symmetric positive definite systems of the UV unwraps, which have two unknowns at every vertex of a triangle mesh, with a direct multifrontal Cholesky factorization.
//
// The vertices are eliminated in nested dissection order (George 1973; Lipton, Rose and Tarjan 1979): a small set of vertices that splits the mesh in two is eliminated after both halves, which are ordered the same way. Each such set becomes one dense front of the multifrontal method (Duff and Reid 1983), so the work is done by dense kernels, and halves that do not touch are factored in parallel. The order, and with it every rounding, depends only on the mesh, never on how many processors there are.
package sceneuvsparse

import "slices"

const (
	// leafVerts is the size at which a set of vertices is eliminated as one dense front instead of being split further.
	leafVerts = 10
	// denseVerts bounds the sets that are eliminated whole when no small set of vertices splits them, as with every vertex joined to every other.
	denseVerts = 48
)

// front is one dense step of the factorization: the n vertices from first on, in elimination order, are eliminated together, which changes the later vertices in upd.
type front struct {
	first, n int32
	upd      []int32 // elimination positions, ascending
	rel      []int32 // where each of upd is among the parent front's vertices, its own first
	kids     []int32
	elems    []int32 // the triangles whose first eliminated vertex is in this front
	at       int     // where its rows of the factor start
	work     float64 // multiplications of this front and all below it, about
	root     bool
}

// graph lists the neighbours of each vertex, ascending: those of v are to[from[v]:from[v+1]].
type graph struct {
	from, to []int32
}

func (g *graph) around(v int32) []int32 { return g.to[g.from[v]:g.from[v+1]] }

// meshGraph joins the vertices that share a triangle; negative entries of tris are vertices left out of the system.
func meshGraph(nv int, tris [][3]int32) graph {
	count := make([]int32, nv+1)
	each := func(f func(a, b int32)) {
		for _, t := range tris {
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				if a >= 0 && b >= 0 && a != b {
					f(a, b)
					f(b, a)
				}
			}
		}
	}
	each(func(a, _ int32) { count[a+1]++ })
	for v := range nv {
		count[v+1] += count[v]
	}
	to := make([]int32, count[nv])
	fill := slices.Clone(count[:nv])
	each(func(a, b int32) {
		to[fill[a]] = b
		fill[a]++
	})
	// Both triangles of an edge list it, so each neighbour is kept once.
	g := graph{from: make([]int32, nv+1), to: to[:0]}
	for v := range nv {
		nb := to[count[v]:count[v+1]]
		slices.Sort(nb)
		g.to = append(g.to, slices.Compact(nb)...)
		g.from[v+1] = int32(len(g.to))
	}
	return g
}

// dissector orders the vertices of a graph by nested dissection.
type dissector struct {
	graph
	order  []int32
	fronts []front
	set    []int32 // the set each vertex is in now
	sets   int32
	da, db []int32
	queue  []int32
	count  []int32
	sep    []int32
}

func newDissector(g graph) *dissector {
	n := len(g.from) - 1
	return &dissector{graph: g, set: make([]int32, n), da: make([]int32, n), db: make([]int32, n), queue: make([]int32, 0, n)}
}

// emit eliminates verts together after the fronts in kids and returns the new front.
func (d *dissector) emit(verts, kids []int32) int32 {
	slices.Sort(verts)
	d.fronts = append(d.fronts, front{first: int32(len(d.order)), n: int32(len(verts)), kids: kids})
	d.order = append(d.order, verts...)
	for _, v := range verts {
		d.set[v] = -1
	}
	return int32(len(d.fronts) - 1)
}

// spread fills dist with the steps from v to every vertex of its set and returns them in the order reached. The result is valid until the next call.
func (d *dissector) spread(v int32, dist []int32, verts []int32) []int32 {
	for _, u := range verts {
		dist[u] = -1
	}
	return d.flood(v, dist)
}

// flood is spread into a set whose vertices dist has at -1 where nothing reached them yet.
func (d *dissector) flood(v int32, dist []int32) []int32 {
	id := d.set[v]
	q := append(d.queue[:0], v)
	dist[v] = 0
	for i := 0; i < len(q); i++ {
		u := q[i]
		for _, w := range d.around(u) {
			if d.set[w] == id && dist[w] < 0 {
				dist[w] = dist[u] + 1
				q = append(q, w)
			}
		}
	}
	d.queue = q
	return q
}

// split orders verts, whose vertices are joined to no unordered vertex outside, and returns the fronts nothing among them comes after. It reorders verts.
func (d *dissector) split(verts []int32) []int32 {
	if len(verts) == 0 {
		return nil
	}
	if len(verts) <= leafVerts {
		return []int32{d.emit(verts, nil)}
	}
	d.sets++
	id := d.sets
	for _, v := range verts {
		d.set[v] = id
	}
	reached := d.spread(verts[0], d.da, verts)
	if len(reached) < len(verts) {
		// Parts that do not touch are ordered one after another.
		var tops []int32
		part := slices.Clone(reached)
		for _, v := range slices.Clone(verts) {
			if d.set[v] != id {
				continue
			}
			if part == nil {
				part = slices.Clone(d.flood(v, d.da))
			}
			d.sets++
			for _, u := range part {
				d.set[u] = d.sets
			}
			tops = append(tops, d.split(part)...)
			part = nil
		}
		return tops
	}
	// The vertices are told apart by how much nearer they are to one far end of the set than to the other, so the line between the halves runs straight across it.
	a := reached[len(reached)-1]
	reached = d.spread(a, d.da, verts)
	b := reached[len(reached)-1]
	span := d.da[b]
	for i, v := range reached {
		verts[i] = v
	}
	d.spread(b, d.db, verts)
	key := func(v int32) int32 { return d.da[v] - d.db[v] + span }
	cut, ok := d.bestCut(verts, key, 2*span+1)
	if !ok {
		if len(verts) <= denseVerts {
			return []int32{d.emit(verts, nil)}
		}
		// No line splits the set, as around the tip of a cone: the half reached first is split from the rest.
		for i, v := range verts {
			d.da[v] = int32(i)
		}
		key = func(v int32) int32 { return d.da[v] }
		if cut, ok = d.bestCut(verts, key, int32(len(verts))); !ok {
			return []int32{d.emit(verts, nil)}
		}
	}
	var near, far, sep []int32
	d.sets++
	farID := d.sets
	for _, v := range verts {
		if key(v) > cut {
			far = append(far, v)
			d.set[v] = farID
		}
	}
	d.sets++
	sepID := d.sets
	for _, v := range verts {
		if key(v) > cut {
			continue
		}
		touches := slices.ContainsFunc(d.around(v), func(w int32) bool { return d.set[w] == farID })
		if touches {
			sep = append(sep, v)
			d.set[v] = sepID
		} else {
			near = append(near, v)
		}
	}
	// A vertex of the line that touches no vertex of the near half belongs to the far one.
	kept := sep[:0]
	for _, v := range sep {
		if slices.ContainsFunc(d.around(v), func(w int32) bool { return d.set[w] == id }) {
			kept = append(kept, v)
		} else {
			far = append(far, v)
			d.set[v] = farID
		}
	}
	sep = kept
	kids := d.split(near)
	kids = append(kids, d.split(far)...)
	return []int32{d.emit(sep, kids)}
}

// bestCut finds the key such that the vertices up to it which have a neighbour above it are fewest for how evenly they split verts. It reports false when every cut leaves one side empty.
func (d *dissector) bestCut(verts []int32, key func(int32) int32, keys int32) (int32, bool) {
	id := d.set[verts[0]]
	d.count = append(d.count[:0], make([]int32, keys+1)...)
	d.sep = append(d.sep[:0], make([]int32, keys+1)...)
	for _, v := range verts {
		k := key(v)
		top := k
		for _, w := range d.around(v) {
			if d.set[w] == id {
				top = max(top, key(w))
			}
		}
		d.count[k]++
		d.sep[k]++
		d.sep[top]--
	}
	best, bestCost := int32(-1), 0.0
	upTo, sep, n := int32(0), int32(0), int32(len(verts))
	for k := range keys {
		upTo += d.count[k]
		sep += d.sep[k]
		near, far := upTo-sep, n-upTo
		small := min(near, far)
		if small <= 0 {
			continue
		}
		share := float64(small) / float64(n)
		cost := float64(sep) / share
		if share < 0.2 {
			cost *= 4
		}
		if best < 0 || cost < bestCost {
			best, bestCost = k, cost
		}
	}
	return best, best >= 0
}
