package subdiv

// level is one level of uniform refinement: its faces, edges and their sharpness, with the adjacency the refinement rules look at and where each face and edge lies on the base mesh.
type level struct {
	nv int
	// fo holds each face's first corner and, last, the corner count; fv is each corner's vertex and fe the edge from it to the face's next corner.
	fo, fv, fe []int32
	ev         [][2]int32
	es, vs     []float64
	// efo/ef, vfo/vf and veo/ve list each edge's faces, each vertex's faces and each vertex's edges.
	efo, ef, vfo, vf, veo, ve []int32
	// edgeBase is the base edge each edge lies along, -1 for one inside a base face, and edgeK its ends' positions along it, counted from the base edge's first vertex at this level's scale (2^level per base edge).
	edgeBase []int32
	edgeK    [][2]int32
	// faceBase is the base face each face lies in and faceCorner the corner of a base face that is not a quad whose sub-face holds it (-1 in a quad); faceUV are its corners' coordinates in that quad or sub-face, the base quad spanning 2^level and a sub-face 2^(level-1). The base level holds the coordinates of its quads only.
	faceBase, faceCorner []int32
	faceUV               [][4][2]int32
}

func (l *level) numFaces() int { return len(l.fo) - 1 }

// adjacency fills in the edges' faces and the vertices' faces and edges.
func (l *level) adjacency() {
	l.efo, l.ef = invert(len(l.ev), len(l.fe), func(yield func(int, int32)) {
		for c, e := range l.fe {
			yield(int(e), l.faceOf(c))
		}
	})
	l.vfo, l.vf = invert(l.nv, len(l.fv), func(yield func(int, int32)) {
		for c, v := range l.fv {
			yield(int(v), l.faceOf(c))
		}
	})
	l.veo, l.ve = invert(l.nv, 2*len(l.ev), func(yield func(int, int32)) {
		for e, p := range l.ev {
			yield(int(p[0]), int32(e))
			if p[1] != p[0] {
				yield(int(p[1]), int32(e))
			}
		}
	})
}

// faceOf is the face corner c belongs to, which the corners' order makes a binary search.
func (l *level) faceOf(c int) int32 {
	lo, hi := 0, l.numFaces()
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if int(l.fo[mid]) <= c {
			lo = mid
		} else {
			hi = mid
		}
	}
	return int32(lo)
}

// invert lists, for each of n keys, the values pairs gives it, in pairs' order, as offsets and values.
func invert(n, size int, pairs func(func(int, int32))) (off, val []int32) {
	off = make([]int32, n+1)
	pairs(func(k int, _ int32) { off[k+1]++ })
	for i := range n {
		off[i+1] += off[i]
	}
	val = make([]int32, size)
	fill := make([]int32, n)
	count := 0
	pairs(func(k int, v int32) {
		val[off[k]+fill[k]] = v
		fill[k]++
		count++
	})
	return off, val[:count]
}

func (l *level) edgeFaces(e int) []int32 { return l.ef[l.efo[e]:l.efo[e+1]] }
func (l *level) vertFaces(v int) []int32 { return l.vf[l.vfo[v]:l.vfo[v+1]] }
func (l *level) vertEdges(v int) []int32 { return l.ve[l.veo[v]:l.veo[v+1]] }

// other is the vertex at the far end of edge e from v.
func (l *level) other(e int32, v int) int32 {
	if p := l.ev[e]; int(p[0]) == v {
		return p[1]
	}
	return l.ev[e][0]
}

// decay is the sharpness s has one level down, OpenSubdiv's uniform rule: infinite sharpness stays, any other loses 1 down to 0.
func decay(s float64) float64 {
	switch {
	case s >= Infinite:
		return Infinite
	case s > 1:
		return s - 1
	}
	return 0
}

// child refines l once: each vertex keeps its index, each edge adds the vertex at nv+edge and each face the vertex at nv+edges+face; edge e splits into 2e and 2e+1 from its first vertex, and the edge from face corner c's edge point to the face point is 2*edges+c. Face corner c's sub-face is face c, running from the corner's vertex through its edge point, the face point and the previous corner's edge point.
func (l *level) child() *level {
	ne, nf, nc := len(l.ev), l.numFaces(), len(l.fv)
	nv := int32(l.nv)
	c := &level{nv: l.nv + ne + nf}
	c.ev = make([][2]int32, 2*ne+nc)
	c.es = make([]float64, 2*ne+nc)
	c.edgeBase = make([]int32, 2*ne+nc)
	c.edgeK = make([][2]int32, 2*ne+nc)
	for e, p := range l.ev {
		ep := nv + int32(e)
		c.ev[2*e], c.ev[2*e+1] = [2]int32{p[0], ep}, [2]int32{ep, p[1]}
		s := decay(l.es[e])
		c.es[2*e], c.es[2*e+1] = s, s
		b, k := l.edgeBase[e], l.edgeK[e]
		c.edgeBase[2*e], c.edgeBase[2*e+1] = b, b
		c.edgeK[2*e], c.edgeK[2*e+1] = [2]int32{2 * k[0], k[0] + k[1]}, [2]int32{k[0] + k[1], 2 * k[1]}
	}
	half := func(e int32, v int32) int32 {
		if l.ev[e][0] == v {
			return 2 * e
		}
		return 2*e + 1
	}
	c.fo = make([]int32, nc+1)
	c.fv = make([]int32, 4*nc)
	c.fe = make([]int32, 4*nc)
	c.faceBase = make([]int32, nc)
	c.faceCorner = make([]int32, nc)
	c.faceUV = make([][4][2]int32, nc)
	for f := range nf {
		first, n := l.fo[f], l.fo[f+1]-l.fo[f]
		fp := nv + int32(ne) + int32(f)
		for k := range n {
			ci := first + k
			prev := first + (k+n-1)%n
			v, e1, e0 := l.fv[ci], l.fe[ci], l.fe[prev]
			c.ev[2*ne+int(ci)] = [2]int32{nv + e1, fp}
			c.edgeBase[2*ne+int(ci)] = -1
			c.fo[ci+1] = 4 * (ci + 1)
			copy(c.fv[4*ci:], []int32{v, nv + e1, fp, nv + e0})
			copy(c.fe[4*ci:], []int32{half(e1, v), int32(2*ne) + ci, int32(2*ne) + prev, half(e0, v)})
			switch {
			case l.faceUV != nil:
				c.faceBase[ci], c.faceCorner[ci] = l.faceBase[f], l.faceCorner[f]
				c.faceUV[ci] = subUV(l.faceUV[f], int(k))
			case n == 4:
				c.faceBase[ci], c.faceCorner[ci] = int32(f), -1
				c.faceUV[ci] = subUV([4][2]int32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, int(k))
			default:
				c.faceBase[ci], c.faceCorner[ci] = int32(f), k
				c.faceUV[ci] = [4][2]int32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
			}
		}
	}
	c.vs = make([]float64, c.nv)
	for v := range l.nv {
		c.vs[v] = decay(l.vs[v])
	}
	c.adjacency()
	return c
}

// subUV is the coordinates, at twice the scale, of sub-face k of a quad with corner coordinates q.
func subUV(q [4][2]int32, k int) [4][2]int32 {
	a, b, d := q[k], q[(k+1)%4], q[(k+3)%4]
	ctr := [2]int32{(q[0][0] + q[1][0] + q[2][0] + q[3][0]) / 2, (q[0][1] + q[1][1] + q[2][1] + q[3][1]) / 2}
	return [4][2]int32{{2 * a[0], 2 * a[1]}, {a[0] + b[0], a[1] + b[1]}, ctr, {a[0] + d[0], a[1] + d[1]}}
}
