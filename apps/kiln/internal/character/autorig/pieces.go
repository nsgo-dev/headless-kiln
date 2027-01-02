package autorig

import (
	"math"
	"slices"
)

// Piece is one connected solid of a mesh, such as a shin, a joint ball or a buckle of a figure built of parts.
type Piece struct {
	// Vertices are the mesh vertices on it, ascending.
	Vertices []int32
	Min, Max [3]float64
	// Center is the mean of its distinct vertices.
	Center [3]float64
	// Ball reports a sphere of Radius about Center: the piece at a joint that covers the ends of the two segments meeting there.
	Ball   bool
	Radius float64
	// Bones are the bones the piece follows in a jointed figure, ascending: one for a piece that moves rigidly, several for one that runs across joints with no other piece taking over there. Nil while no bones were matched.
	Bones []int
	// Name is the first name Options.Names gives it by a box, as the groups of a sculpt are.
	Name string

	rim   []int32    // its welded vertices on open edges, where it is no closed solid
	of    []int32    // its triangles, as indices into the mesh's
	tris  [][3]int32 // and by their welded vertices
	verts []int32    // its welded vertices, as indices into pieceMesh.pos
}

// Triangles returns the triangles of m, the mesh it was split from, on the piece.
func (p *Piece) Triangles(m Mesh) [][3]int32 {
	out := make([][3]int32, len(p.of))
	for i, t := range p.of {
		out[i] = m.Triangles[t]
	}
	return out
}

// pieceMesh is a mesh split into its pieces.
type pieceMesh struct {
	pos    [][3]float64 // the welded vertices
	weld   []int32      // each mesh vertex's welded vertex
	pieces []Piece
	// of is each mesh vertex's piece, -1 for a vertex on no triangle.
	of []int32
}

// ballSpread is how far a joint ball's vertices may stray from their mean distance to its centre, as a share of it; a cube strays by 0.27 of it and a capsule twice as long as it is wide by 0.3.
const ballSpread = 0.12

// splitPieces splits m into its connected solids. Two triangles belong together where they bound the same piece of solid at a shared edge: at an edge of more than two triangles, as where a forearm's end cap lies exactly on the upper arm's, each solid keeps its own two, those next to each other round the edge with the solid between them. Triangles laid twice in one place facing the same way are one surface, so a solid exported twice is one piece. Open pieces whose rims meet, as a body cut into skin and clothing does along the cut, are one piece.
func splitPieces(m Mesh) *pieceMesh {
	lo, hi := bounds(m)
	size := length(sub(hi, lo))
	pm := &pieceMesh{of: make([]int32, len(m.Positions))}
	var nw int
	pm.weld, nw = weldVertices(m, math.Max(size*1e-5, 1e-9))
	pm.pos = make([][3]float64, nw)
	for v, w := range pm.weld {
		pm.pos[w] = m.Positions[v]
	}
	type half struct {
		tri int32
		// fwd says the triangle runs along the edge from its lower to its higher vertex.
		fwd bool
		opp int32
	}
	edges := make(map[[2]int32][]half, len(m.Triangles)*3/2)
	keys := make([][2]int32, 0, len(m.Triangles)*3/2)
	first := make(map[[3]int32]int32, len(m.Triangles)) // the first triangle on each three places, by its winding from the lowest
	var twins [][2]int32
	var flat []int32 // triangles welding collapsed, such as those round a sphere's pole
	for t, tri := range m.Triangles {
		a := [3]int32{pm.weld[tri[0]], pm.weld[tri[1]], pm.weld[tri[2]]}
		if a[0] == a[1] || a[1] == a[2] || a[2] == a[0] {
			flat = append(flat, int32(t))
			continue
		}
		k := a
		for k[0] > min(k[1], k[2]) {
			k = [3]int32{k[1], k[2], k[0]}
		}
		if f, ok := first[k]; ok {
			twins = append(twins, [2]int32{f, int32(t)})
		} else {
			first[k] = int32(t)
		}
		for e := range 3 {
			p, q, o := a[e], a[(e+1)%3], a[(e+2)%3]
			k := [2]int32{min(p, q), max(p, q)}
			hs, ok := edges[k]
			if !ok {
				keys = append(keys, k)
			}
			edges[k] = append(hs, half{int32(t), p < q, o})
		}
	}
	u := newUnionFind(len(m.Triangles))
	for _, w := range twins {
		u.join(w[0], w[1])
	}
	rims := map[int32][]int32{} // each open edge's triangle to its two welded vertices, by triangle in edge order
	var rimTris []int32
	for _, k := range keys {
		hs := edges[k]
		switch {
		case len(hs) == 1:
			if rims[hs[0].tri] == nil {
				rimTris = append(rimTris, hs[0].tri)
			}
			rims[hs[0].tri] = append(rims[hs[0].tri], k[0], k[1])
			continue
		case len(hs) == 2:
			u.join(hs[0].tri, hs[1].tri)
			continue
		}
		// Sort the triangles by angle round the edge, and join each with the next on its solid side.
		const same = 1e-4
		a, b := pm.pos[k[0]], pm.pos[k[1]]
		axis := sub(b, a)
		if l := length(axis); l > 0 {
			axis = scale(axis, 1/l)
		}
		var e1 [3]float64
		type spoke struct {
			angle float64
			h     half
		}
		spokes := make([]spoke, 0, len(hs))
		for i, h := range hs {
			d := sub(pm.pos[h.opp], a)
			d = sub(d, scale(axis, dot(d, axis)))
			if i == 0 {
				e1 = d
			}
			angle := math.Atan2(dot(cross(axis, e1), d), dot(e1, d))
			if angle < same-math.Pi {
				angle += 2 * math.Pi
			}
			spokes = append(spokes, spoke{angle, h})
		}
		// Round the edge with the axis toward the viewer, angles grow anticlockwise. A triangle running along the axis has its outward normal cross(axis, d), toward growing angles, so its solid lies toward falling ones; of two triangles at one angle, the caps of two solids that touch, the one whose solid lies toward falling angles comes first.
		slices.SortStableFunc(spokes, func(x, y spoke) int {
			if d := x.angle - y.angle; math.Abs(d) > same {
				if d < 0 {
					return -1
				}
				return 1
			}
			switch {
			case x.h.fwd == y.h.fwd:
				return int(x.h.tri) - int(y.h.tri)
			case x.h.fwd:
				return -1
			}
			return 1
		})
		// Solid lies between a triangle whose solid is toward growing angles and the next free one whose solid is toward falling ones, as brackets pair up: one solid inside another, or laid twice in one place, opens and closes in between. The second round closes what the first left open.
		var open []int32
		done := make([]bool, len(spokes))
		for i := range 2 * len(spokes) {
			at := i % len(spokes)
			switch s := spokes[at]; {
			case !s.h.fwd:
				if i == at {
					open = append(open, s.h.tri)
				}
			case !done[at] && len(open) > 0:
				u.join(open[len(open)-1], s.h.tri)
				open, done[at] = open[:len(open)-1], true
			}
		}
	}
	pm.joinFlat(m, u, flat)
	pm.joinRims(u, rims, rimTris, size)
	index := map[int32]int32{}
	for v := range pm.of {
		pm.of[v] = -1
	}
	for t, tri := range m.Triangles {
		root := u.find(int32(t))
		id, ok := index[root]
		if !ok {
			id = int32(len(pm.pieces))
			index[root] = id
			pm.pieces = append(pm.pieces, Piece{})
		}
		pm.pieces[id].of = append(pm.pieces[id].of, int32(t))
		pm.pieces[id].tris = append(pm.pieces[id].tris, [3]int32{pm.weld[tri[0]], pm.weld[tri[1]], pm.weld[tri[2]]})
		for _, v := range tri {
			if pm.of[v] < 0 {
				pm.of[v] = id
			}
		}
	}
	for _, t := range rimTris {
		p := &pm.pieces[index[u.find(t)]]
		p.rim = append(p.rim, rims[t]...)
	}
	for v, id := range pm.of {
		if id >= 0 {
			pm.pieces[id].Vertices = append(pm.pieces[id].Vertices, int32(v))
		}
	}
	// A solid all of whose vertices others hold too, by the same numbers, moves as they do.
	for i := range pm.pieces {
		if p := &pm.pieces[i]; len(p.Vertices) == 0 {
			to := &pm.pieces[pm.of[m.Triangles[p.of[0]][0]]]
			to.of, to.tris, to.rim = append(to.of, p.of...), append(to.tris, p.tris...), append(to.rim, p.rim...)
		}
	}
	pm.pieces = slices.DeleteFunc(pm.pieces, func(p Piece) bool { return len(p.Vertices) == 0 })
	for i := range pm.pieces {
		for _, v := range pm.pieces[i].Vertices {
			pm.of[v] = int32(i)
		}
		pm.measure(&pm.pieces[i])
	}
	return pm
}

// claim counts the vertices no triangle uses to the piece that has one in the same place, as where each material of a file lists all of its vertices, and returns them.
func (pm *pieceMesh) claim() []int {
	used := make([]int32, len(pm.pos))
	for w := range used {
		used[w] = -1
	}
	for v, i := range pm.of {
		if w := pm.weld[v]; i >= 0 && used[w] < 0 {
			used[w] = i
		}
	}
	var out []int
	for v, i := range pm.of {
		if at := used[pm.weld[v]]; i < 0 && at >= 0 {
			pm.of[v] = at
			out = append(out, v)
		}
	}
	return out
}

// carryLoose gives each vertex no triangle uses the weights of the nearest that one does. It is not drawn, but clips stand the whole mesh on the floor, and one left behind by a bent leg would hold the figure up in the air.
func (pm *pieceMesh) carryLoose(infl []Influence) {
	same := make([]int, len(pm.pos))
	for v, id := range pm.of {
		if id >= 0 {
			same[pm.weld[v]] = v + 1
		}
	}
	for v, id := range pm.of {
		if id >= 0 {
			continue
		}
		if u := same[pm.weld[v]]; u > 0 {
			infl[v] = infl[u-1]
			continue
		}
		near, d := -1, math.Inf(1)
		for u, id := range pm.of {
			if id < 0 {
				continue
			}
			if e := length(sub(pm.pos[pm.weld[u]], pm.pos[pm.weld[v]])); e < d {
				near, d = u, e
			}
		}
		if near >= 0 {
			infl[v] = infl[near]
		}
	}
}

const (
	// vaneThin is the most a feather is thick, as a share of the side of a square of its area, and vanesLeast the fewest pieces as thin that make a plumage: a wing's skin or a fin is thin as well, and bends.
	vaneThin   = 0.07
	vanesLeast = 20
)

// stiffen gives each feather of a winged body wholly to the bone that holds most of it, so that a beating wing opens and closes its feathers instead of bending them.
func (pm *pieceMesh) stiffen(m Mesh, infl []Influence) {
	var vanes []*Piece
	for i := range pm.pieces {
		p := &pm.pieces[i]
		area, volume := 0.0, 0.0
		for _, t := range p.of {
			a, b, c := m.Positions[m.Triangles[t][0]], m.Positions[m.Triangles[t][1]], m.Positions[m.Triangles[t][2]]
			n := cross(sub(b, a), sub(c, a))
			area += length(n) / 2
			volume += dot(sub(a, p.Center), n) / 6
		}
		if area > 0 && 2*math.Abs(volume)/area < vaneThin*math.Sqrt(area/2) {
			vanes = append(vanes, p)
		}
	}
	if len(vanes) < vanesLeast {
		return
	}
	for _, p := range vanes {
		sum := map[uint16]float64{}
		for _, v := range p.Vertices {
			for k, w := range infl[v].Weights {
				sum[infl[v].Joints[k]] += float64(w)
			}
		}
		best, most := uint16(0), -1.0
		for j, w := range sum {
			if w > most || w == most && j < best {
				best, most = j, w
			}
		}
		for _, v := range p.Vertices {
			infl[v] = Influence{}
			infl[v].Joints[0], infl[v].Weights[0] = best, 1
		}
	}
}

// joinFlat joins each collapsed triangle with one that shares a vertex with it, or else the place of one.
func (pm *pieceMesh) joinFlat(m Mesh, u unionFind, flat []int32) {
	if len(flat) == 0 {
		return
	}
	byVertex, byPlace := make([]int32, len(m.Positions)), make([]int32, len(pm.pos))
	for v := range byVertex {
		byVertex[v] = -1
	}
	for w := range byPlace {
		byPlace[w] = -1
	}
	at := 0
	for t, tri := range m.Triangles {
		if at < len(flat) && flat[at] == int32(t) {
			at++
			continue
		}
		for _, v := range tri {
			if byVertex[v] < 0 {
				byVertex[v] = int32(t)
			}
			if w := pm.weld[v]; byPlace[w] < 0 {
				byPlace[w] = int32(t)
			}
		}
	}
	for _, t := range flat {
		to := int32(-1)
		for _, v := range m.Triangles[t] {
			if to < 0 {
				to = byVertex[v]
			}
		}
		for _, v := range m.Triangles[t] {
			if to < 0 {
				to = byPlace[pm.weld[v]]
			}
		}
		if to >= 0 {
			u.join(t, to)
		}
	}
}

// joinRims joins the open pieces whose rims meet: a rim vertex on another piece's rim, or within 0.2% of the mesh's size of one, says the two are one surface cut in two when most of the smaller rim does.
func (pm *pieceMesh) joinRims(u unionFind, rims map[int32][]int32, rimTris []int32, size float64) {
	if len(rimTris) == 0 {
		return
	}
	byPiece := map[int32][]int32{}
	var order []int32
	for _, t := range rimTris {
		r := u.find(t)
		if byPiece[r] == nil {
			order = append(order, r)
		}
		byPiece[r] = append(byPiece[r], rims[t]...)
	}
	for _, r := range order {
		slices.Sort(byPiece[r])
		byPiece[r] = slices.Compact(byPiece[r])
	}
	tol := size * 0.002
	hashes := make([]*pointHash, len(order))
	for i, r := range order {
		hashes[i] = newPointHash(tol)
		for _, w := range byPiece[r] {
			hashes[i].add(pm.pos[w])
		}
	}
	// Few rims are worth comparing pairwise; a mesh of very many open shards is debris the rest leaves as it is.
	if len(order) > 256 {
		return
	}
	for i, a := range order {
		for j := i + 1; j < len(order); j++ {
			b := order[j]
			small, big := a, j
			if len(byPiece[b]) < len(byPiece[a]) {
				small, big = b, i
			}
			near := 0
			for _, w := range byPiece[small] {
				if hashes[big].within(pm.pos[w]) {
					near++
				}
			}
			if near*2 > len(byPiece[small]) {
				u.join(a, b)
			}
		}
	}
}

// measure fills p's bounds, centre and whether it is a ball.
func (pm *pieceMesh) measure(p *Piece) {
	seen := map[int32]bool{}
	for _, t := range p.tris {
		for _, w := range t {
			if !seen[w] {
				seen[w] = true
				p.verts = append(p.verts, w)
			}
		}
	}
	slices.Sort(p.verts)
	p.Min = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	p.Max = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, w := range p.verts {
		q := pm.pos[w]
		for a := range 3 {
			p.Min[a], p.Max[a] = math.Min(p.Min[a], q[a]), math.Max(p.Max[a], q[a])
			p.Center[a] += q[a]
		}
	}
	p.Center = scale(p.Center, 1/float64(len(p.verts)))
	// A ball is as wide every way, and its vertices, at least an octahedron's, all lie about as far from its middle.
	mid := lerp(p.Min, p.Max, 0.5)
	ext := sub(p.Max, p.Min)
	if small, big := min(ext[0], ext[1], ext[2]), max(ext[0], ext[1], ext[2]); len(p.verts) < 6 || small < 0.8*big {
		return
	}
	var sum float64
	near, far := math.Inf(1), 0.0
	for _, w := range p.verts {
		d := length(sub(pm.pos[w], mid))
		sum += d
		near, far = math.Min(near, d), math.Max(far, d)
	}
	mean := sum / float64(len(p.verts))
	if mean-near < ballSpread*mean && far-mean < ballSpread*mean {
		p.Ball, p.Radius, p.Center = true, mean, mid
	}
}

// inside reports whether q lies in piece p: along at least four of the six axis directions a ray from q leaves p once more often than it enters it, which also holds inside a tube open at both ends.
func (pm *pieceMesh) inside(p *Piece, q [3]float64) bool {
	for a := range 3 {
		// An open end lets a point just past the rim count, so the bounds decide first.
		if q[a] < p.Min[a] || q[a] > p.Max[a] {
			return false
		}
	}
	// An irrational-looking nudge keeps the rays off the vertices and edges a symmetric model puts on its centre lines.
	e := length(sub(p.Max, p.Min))
	q = [3]float64{q[0] + e*1.2345e-5, q[1] + e*2.7183e-5, q[2] - e*1.6181e-5}
	var net crossings
	for _, t := range p.tris {
		for x := range 3 {
			at, s := pm.crossing(t, q, x)
			net.add(x, at > q[x], s)
		}
	}
	return net.inside()
}

// crossing is where along axis x the line through q along it crosses triangle t of pm's places, and 1 or -1 by which way t faces it there, 0 when it does not.
func (pm *pieceMesh) crossing(t [3]int32, q [3]float64, x int) (float64, int) {
	a, b, c := &pm.pos[t[0]], &pm.pos[t[1]], &pm.pos[t[2]]
	y, z := (x+1)%3, (x+2)%3
	if min(a[y], b[y], c[y]) > q[y] || max(a[y], b[y], c[y]) < q[y] || min(a[z], b[z], c[z]) > q[z] || max(a[z], b[z], c[z]) < q[z] {
		return 0, 0
	}
	u := float64((b[y]-a[y])*(q[z]-a[z])) - float64((b[z]-a[z])*(q[y]-a[y]))
	v := float64((c[y]-b[y])*(q[z]-b[z])) - float64((c[z]-b[z])*(q[y]-b[y]))
	w := float64((a[y]-c[y])*(q[z]-c[z])) - float64((a[z]-c[z])*(q[y]-c[y]))
	var s int
	switch {
	case u > 0 && v > 0 && w > 0:
		s = 1
	case u < 0 && v < 0 && w < 0:
		s = -1
	default:
		return 0, 0
	}
	return (float64(v*a[x]) + float64(w*b[x]) + float64(u*c[x])) / (u + v + w), s
}

// crossings counts how much more often rays along each axis, ahead and back, leave a surface than enter it.
type crossings [3][2]int

func (n *crossings) add(x int, ahead bool, s int) {
	if ahead {
		n[x][0] += s
	} else {
		n[x][1] -= s
	}
}

func (n *crossings) inside() bool {
	in, out := 0, 0
	for x := range 3 {
		for s := range 2 {
			switch {
			case n[x][s] > 0:
				in++
			case n[x][s] < 0:
				out++
			}
		}
	}
	return max(in, out) >= 4
}

// hits returns the distance from q along the unit direction d to where it first leaves piece p, +Inf when it does not. A side of p that q itself lies on, as a joint does on the end of a tube that stops at it, is not where the ray leaves.
func (pm *pieceMesh) hits(p *Piece, q, d [3]float64) float64 {
	best, on := math.Inf(1), 1e-4*length(sub(p.Max, p.Min))
	for _, t := range p.tris {
		a := pm.pos[t[0]]
		e1, e2 := sub(pm.pos[t[1]], a), sub(pm.pos[t[2]], a)
		n := cross(d, e2)
		det := dot(e1, n)
		if math.Abs(det) < 1e-18 {
			continue
		}
		s := sub(q, a)
		u := dot(s, n) / det
		if u < 0 || u > 1 {
			continue
		}
		r := cross(s, e1)
		v := dot(d, r) / det
		if v < 0 || u+v > 1 {
			continue
		}
		if at := dot(e2, r) / det; at > on && at < best {
			best = at
		}
	}
	return best
}
