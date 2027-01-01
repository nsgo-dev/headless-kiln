package meshfaces

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Diagonals returns the edges inside the polygons of a triangle list with these corner counts, each as its two vertices with the smaller first, and both where the triangles on its sides have vertices of their own.
func Diagonals(pos []math3d.Vec3, tris [][3]uint32, counts []uint32) map[[2]uint32]bool {
	out := map[[2]uint32]bool{}
	if !covers(counts, len(tris)) {
		return out
	}
	at := 0
	for _, n := range counts {
		list := tris[at : at+int(n)-2]
		at += len(list)
		if len(list) == 1 {
			continue
		}
		first := map[[2][3]uint32][2]uint32{}
		for _, t := range list {
			for k, a := range t {
				b := t[(k+1)%3]
				pa, pb := PosKey(pos[a]), PosKey(pos[b])
				if e, ok := first[[2][3]uint32{pb, pa}]; ok {
					out[edgeKey(a, b)], out[edgeKey(e[0], e[1])] = true, true
				}
				first[[2][3]uint32{pa, pb}] = [2]uint32{a, b}
			}
		}
	}
	return out
}

func edgeKey(a, b uint32) [2]uint32 { return [2]uint32{min(a, b), max(a, b)} }

// Cut is a triangle an edit leaves, for Rejoin.
type Cut struct {
	Tri [3]uint32
	// Face is the polygon it was cut from, -1 for one whose Piece is a face of its own already.
	Face int32
	// Piece is the same for the triangles that fill one region between the cuts, and differs between the triangles the polygon was split into.
	Piece int
}

// Rejoin returns the triangles an edit cut polygons into as faces: the pieces of one polygon that still meet along an edge the edit did not cut, a diagonal of the polygon, are one face again. diagonal tells the vertices the edit made on diagonals, which go where they lie on a straight edge, for they are corners of nothing. The triangles of a piece follow each other, and those of a polygon do. A piece with a hole or a vertex inside stays triangles. from gives the entry of cuts each returned triangle, or the polygon it is part of, came from.
func Rejoin(cuts []Cut, pos []math3d.Vec3, diagonal func(v uint32) bool) (tris [][3]uint32, counts []uint32, from []int) {
	r := rejoin{cuts: cuts, pos: pos, diagonal: diagonal}
	for i := 0; i < len(cuts); {
		j := i + 1
		for j < len(cuts) && cuts[j].Face == cuts[i].Face && (cuts[i].Face >= 0 || cuts[j].Piece == cuts[i].Piece) {
			j++
		}
		r.polygon(i, j)
		i = j
	}
	for _, n := range r.counts {
		if n > 3 {
			return r.tris, r.counts, r.from
		}
	}
	return r.tris, nil, r.from
}

type rejoin struct {
	cuts     []Cut
	pos      []math3d.Vec3
	diagonal func(v uint32) bool

	tris   [][3]uint32
	counts []uint32
	from   []int
}

// polygon rejoins the triangles i to j-1, which came from one polygon.
func (r *rejoin) polygon(i, j int) {
	var pieces [][]int
	at := map[int]int{}
	edges := map[[2][3]uint32]int{}
	for t := i; t < j; t++ {
		p, ok := at[r.cuts[t].Piece]
		if !ok {
			p = len(pieces)
			at[r.cuts[t].Piece] = p
			pieces = append(pieces, nil)
		}
		pieces[p] = append(pieces[p], t)
		for k := range 3 {
			edges[r.edge(t, k)] = p
		}
	}
	root := make([]int, len(pieces))
	for p := range root {
		root[p] = p
	}
	find := func(p int) int {
		for root[p] != p {
			p = root[p]
		}
		return p
	}
	for t := i; t < j && len(pieces) > 1; t++ {
		for k := range 3 {
			e := r.edge(t, k)
			if q, ok := edges[[2][3]uint32{e[1], e[0]}]; ok {
				a, b := find(at[r.cuts[t].Piece]), find(q)
				root[max(a, b)] = min(a, b)
			}
		}
	}
	groups := make([][]int, len(pieces))
	for p := range pieces {
		groups[find(p)] = append(groups[find(p)], pieces[p]...)
	}
	// A piece that stays triangles keeps its vertices on diagonals, so the pieces beside it must too.
	straight := true
	for _, g := range groups {
		straight = straight && (len(g) == 0 || r.outline(g) != nil)
	}
	for p, g := range groups {
		if len(g) == 0 || r.face(g, straight) {
			continue
		}
		for q := range pieces {
			if find(q) == p && !r.face(pieces[q], false) {
				r.triangles(pieces[q])
			}
		}
	}
}

func (r *rejoin) edge(t, k int) [2][3]uint32 {
	tri := r.cuts[t].Tri
	return [2][3]uint32{PosKey(r.pos[tri[k]]), PosKey(r.pos[tri[(k+1)%3]])}
}

func (r *rejoin) triangles(list []int) {
	for _, t := range list {
		r.tris, r.counts, r.from = append(r.tris, r.cuts[t].Tri), append(r.counts, 3), append(r.from, t)
	}
}

// outline returns the corners of the polygon the triangles of list make, or nil.
func (r *rejoin) outline(list []int) []uint32 {
	m := render3d.Mesh{Positions: r.pos, Indices: make([]uint32, 0, 3*len(list))}
	for _, t := range list {
		m.Indices = append(m.Indices, r.cuts[t].Tri[:]...)
	}
	f := Faces{mesh: &m}
	return f.outline(nil, 0, len(list))
}

// face adds the triangles of list as one face when they make a polygon, with straight without its corners on diagonals.
func (r *rejoin) face(list []int, straight bool) bool {
	loop := r.outline(list)
	if loop == nil {
		return false
	}
	corners := loop
	if straight {
		corners = r.straighten(loop)
	}
	if len(corners) == len(loop) || len(corners) < 3 {
		r.triangles(list)
		r.counts = append(r.counts[:len(r.counts)-len(list)], uint32(len(list)+2))
		return true
	}
	idx := AppendTriangles(nil, corners, Positions(r.pos))
	for t := 0; t+2 < len(idx); t += 3 {
		r.tris, r.from = append(r.tris, [3]uint32(idx[t:t+3])), append(r.from, list[0])
	}
	r.counts = append(r.counts, uint32(len(corners)))
	return true
}

// straighten returns loop without its vertices on diagonals that lie between their neighbours.
func (r *rejoin) straighten(loop []uint32) []uint32 {
	n := len(loop)
	on := make([]bool, n)
	start := -1
	for i, v := range loop {
		on[i] = r.diagonal != nil && r.diagonal(v)
		if !on[i] && start < 0 {
			start = i
		}
	}
	if start < 0 {
		return loop
	}
	at := Positions(r.pos)
	out := []uint32{loop[start]}
	for i := 1; i < n; i++ {
		v := loop[(start+i)%n]
		if on[(start+i)%n] {
			// The next corner that stays, past any other diagonals.
			k := i + 1
			for on[(start+k)%n] {
				k++
			}
			if between(at(out[len(out)-1]), at(v), at(loop[(start+k)%n])) {
				continue
			}
		}
		out = append(out, v)
	}
	return out
}

// between reports whether p is on the straight line from a to b, to the precision of float32 positions.
func between(a, p, b [3]float64) bool {
	ab, ap := sub(b, a), sub(p, a)
	l := math.Sqrt(dot(ab, ab))
	if l == 0 {
		return false
	}
	size := 0.0
	for i := range 3 {
		size = max(size, math.Abs(a[i]), math.Abs(b[i]))
	}
	c := cross(ab, ap)
	d := dot(ap, ab)
	return d > 0 && d < l*l && math.Sqrt(dot(c, c))/l <= 1e-5*l+1e-6*size
}
