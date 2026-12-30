package subdiv

import (
	"errors"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// MaxFaces is the most quads Refine makes, which keeps a level nobody meant to ask for from filling the memory.
const MaxFaces = 1 << 25

// Uniform is a mesh refined for its positions alone, in an order of its own: level by level the vertices of a level keep their indices and are followed by one for each of its edges, then one for each of its faces. It gives the positions Surface gives, at a fraction of the time and memory, since each level's topology follows from the one above without a search. Boundary corners differ: the limit here is the limit of the crease rule, without the corner OpenSubdiv's patches leave at the isolation level.
type Uniform struct {
	Layout
	opts Options
	// vn is the number of faces around each vertex of level 1; every later vertex that is not on a boundary has four.
	vn []int32
	// depth is the level the limit is taken at, below the last one asked for when creases run out only there.
	depth  int
	sharpE []sharpEdge
	sharpV []sharpVert
}

// Layout is how vertices and faces divide as a mesh is refined.
type Layout struct {
	NumVerts int
	// Corners holds the vertices of the last level's quads, four a face; the quads of a base face follow each other, and so do those of each base corner.
	Corners []int32
	// levels are the levels above the deepest one, n of them above the last.
	levels []*quads
	n      int
}

// quads is the topology of one level: its corners' vertices and the edge from each to the face's next, the edges' ends and, for an edge between two faces, the corners it leaves from in them (-1 otherwise).
type quads struct {
	nv, ne, nf int
	// fo is each face's first corner on the base level, nil where every face is a quad.
	fo, fv, fe []int32
	ev, ec     [][2]int32
}

type sharpEdge struct {
	e int32
	s float64
}

type sharpVert struct {
	v int32
	s float64
}

// facesAt is how many quads a mesh of so many corners has at a level.
func facesAt(corners, level int) float64 {
	return float64(corners) * math.Pow(4, float64(level-1))
}

// limitDepth is the level to take the limit at: the last one, or a deeper one up to the quality where creases as sharp as deepest run out, as long as that level is not too large to make.
func limitDepth(corners int, o Options, deepest float64) int {
	depth := max(o.Levels, min(o.Quality, int(math.Ceil(deepest))))
	for depth > o.Levels && facesAt(corners, depth) > MaxFaces {
		depth--
	}
	return depth
}

// Refine prepares m to be refined o.Levels times by the Catmull-Clark rules, for positions and for data that follows them linearly.
func Refine(m Mesh, o Options) (*Uniform, error) {
	if o.Levels < 1 || o.Levels > 10 {
		return nil, errors.New("subdivision levels must be from 1 to 10")
	}
	if facesAt(len(m.CornerVerts), o.Levels) > MaxFaces {
		return nil, errors.New("subdividing this often would make more than 67 million triangles; use fewer levels")
	}
	b, err := baseLevel(m, o)
	if err != nil {
		return nil, err
	}
	u := &Uniform{opts: o, depth: o.Levels}
	base := &quads{nv: b.nv, ne: len(b.ev), nf: b.numFaces(), fo: b.fo, fv: b.fv, fe: b.fe, ev: b.ev, ec: make([][2]int32, len(b.ev))}
	count := make([]int32, base.ne)
	for c, e := range b.fe {
		if count[e] < 2 {
			base.ec[e][count[e]] = int32(c)
		}
		count[e]++
	}
	for e, n := range count {
		if n != 2 {
			base.ec[e] = [2]int32{-1, -1}
		}
	}
	u.vn = make([]int32, base.nv+base.ne+base.nf)
	for v := range base.nv {
		u.vn[v] = b.vfo[v+1] - b.vfo[v]
	}
	for e := range base.ne {
		u.vn[base.nv+e] = 4
	}
	for f := range base.nf {
		u.vn[base.nv+base.ne+f] = b.fo[f+1] - b.fo[f]
	}
	deepest := 0.0
	for e, s := range b.es {
		if s > 0 {
			u.sharpE = append(u.sharpE, sharpEdge{int32(e), s})
			if s < Infinite {
				deepest = max(deepest, s)
			}
		}
	}
	for v, s := range b.vs {
		if s > 0 {
			u.sharpV = append(u.sharpV, sharpVert{int32(v), s})
			if s < Infinite {
				deepest = max(deepest, s)
			}
		}
	}
	if o.Limit {
		u.depth = limitDepth(len(m.CornerVerts), o, deepest)
	}
	u.refine(base, o.Levels, u.depth)
	return u, nil
}

// refine builds the levels below base down to depth-1, taking the vertices and corners of level n.
func (l *Layout) refine(base *quads, n, depth int) {
	l.levels, l.n = []*quads{base}, n
	for k := 1; ; k++ {
		c := l.levels[k-1].child(k == depth)
		if k == n {
			l.NumVerts, l.Corners = c.nv, c.fv
		}
		if k == depth {
			return
		}
		l.levels = append(l.levels, c)
	}
}

// Split divides the mesh as its positions are divided but by the corner vertices given, of which there are n: the vertices of a mesh split along its seams, say. The last level's corners match the positions' one for one.
func (u *Uniform) Split(corners []int32, n int) *Layout {
	b := u.levels[0]
	q := &quads{nv: n, nf: b.nf, fo: b.fo, fv: corners, fe: make([]int32, len(corners))}
	index := newEdgeTable(len(corners) / 2)
	for f := range q.nf {
		first, last := q.fo[f], q.fo[f+1]
		for c := first; c < last; c++ {
			d := c + 1
			if d == last {
				d = first
			}
			e, ok := index.add(corners[c], corners[d], int32(len(q.ev)))
			if !ok {
				q.ev = append(q.ev, [2]int32{corners[c], corners[d]})
			}
			q.fe[c] = e
		}
	}
	q.ne = len(q.ev)
	l := &Layout{}
	l.refine(q, u.opts.Levels, u.opts.Levels)
	return l
}

// EdgePath is the vertices of the last level along edge e of the base mesh, from its first end to its second; the edges are numbered as Mesh.Edges, then as the faces name the rest.
func (l *Layout) EdgePath(e int32) []int32 {
	p := l.levels[0].ev[e]
	path := []int32{p[0], p[1]}
	for k := range l.n {
		next := make([]int32, 0, 2*len(path)-1)
		for i, v := range path[:len(path)-1] {
			next = append(next, v, int32(l.levels[k].nv)+e<<k+int32(i))
		}
		path = append(next, path[len(path)-1])
	}
	return path
}

// Interpolate carries vals, one for each vertex of the base mesh, onto the last level: a vertex keeps its value, and a vertex an edge or a face adds takes mean of the values at the ends or corners of.
func Interpolate[T any](l *Layout, vals []T, mean func(vals []T, of []int32) T) []T {
	out := make([]T, l.NumVerts)
	copy(out, vals)
	for _, q := range l.levels[:l.n] {
		parallel(q.ne, func(lo, hi int) {
			for e := lo; e < hi; e++ {
				out[q.nv+e] = mean(out, q.ev[e][:])
			}
		})
		parallel(q.nf, func(lo, hi int) {
			for f := lo; f < hi; f++ {
				first, last := q.face(int32(f))
				out[q.nv+q.ne+f] = mean(out, q.fv[first:last])
			}
		})
	}
	return out
}

// face is the range of face f's corners.
func (q *quads) face(f int32) (first, last int32) {
	if q.fo == nil {
		return 4 * f, 4*f + 4
	}
	return q.fo[f], q.fo[f+1]
}

// child is the level below q, only its vertex count and corners when last is set. Edge e splits into 2e and 2e+1 from its first end, and corner c's edge point joins the face point by edge 2*edges+c; face c is corner c's quad, from the corner through its edge point and the face point to the edge point of the corner before.
func (q *quads) child(last bool) *quads {
	nv, ne, nc := int32(q.nv), int32(q.ne), len(q.fv)
	c := &quads{nv: q.nv + q.ne + q.nf, nf: nc, ne: 2*q.ne + nc, fv: make([]int32, 4*nc)}
	if !last {
		c.fe = make([]int32, 4*nc)
		c.ev = make([][2]int32, c.ne)
		if q.ec != nil {
			c.ec = make([][2]int32, c.ne)
		}
	}
	parallel(q.nf, func(lo, hi int) {
		for f := int32(lo); f < int32(hi); f++ {
			first, end := q.face(f)
			fp, prev := nv+ne+f, end-1
			for ci := first; ci < end; prev, ci = ci, ci+1 {
				v, e1, e0 := q.fv[ci], q.fe[ci], q.fe[prev]
				fv := c.fv[4*ci : 4*ci+4 : 4*ci+4]
				fv[0], fv[1], fv[2], fv[3] = v, nv+e1, fp, nv+e0
				if last {
					continue
				}
				fe := c.fe[4*ci : 4*ci+4 : 4*ci+4]
				fe[0], fe[1], fe[2], fe[3] = q.half(e1, v), 2*ne+ci, 2*ne+prev, q.half(e0, v)
				c.ev[2*ne+ci] = [2]int32{nv + e1, fp}
				if c.ec != nil {
					c.ec[2*ne+prev] = [2]int32{4*prev + 1, 4*ci + 2}
				}
			}
		}
	})
	if last {
		return c
	}
	parallel(q.ne, func(lo, hi int) {
		for e := lo; e < hi; e++ {
			p, m := q.ev[e], nv+int32(e)
			c.ev[2*e], c.ev[2*e+1] = [2]int32{p[0], m}, [2]int32{m, p[1]}
		}
	})
	if q.ec == nil {
		return c
	}
	// Corner h's edge leaves the corner's own quad first and the next corner's last.
	next := q.nextCorner()
	parallel(q.ne, func(lo, hi int) {
		for e := lo; e < hi; e++ {
			near, far := &c.ec[2*e], &c.ec[2*e+1]
			if q.ec[e][0] < 0 {
				*near, *far = [2]int32{-1, -1}, [2]int32{-1, -1}
				continue
			}
			for i, h := range q.ec[e] {
				near[i], far[i] = 4*h, 4*next(h)+3
				if q.fv[h] != q.ev[e][0] {
					near[i], far[i] = far[i], near[i]
				}
			}
		}
	})
	return c
}

// half is the half of edge e that starts at its end v.
func (q *quads) half(e, v int32) int32 {
	if q.ev[e][0] == v {
		return 2 * e
	}
	return 2*e + 1
}

// cornerFaces lists the face of every corner, nil where the faces are quads.
func (q *quads) cornerFaces() []int32 {
	if q.fo == nil {
		return nil
	}
	cf := make([]int32, len(q.fv))
	for f := range q.nf {
		for c := q.fo[f]; c < q.fo[f+1]; c++ {
			cf[c] = int32(f)
		}
	}
	return cf
}

// nextCorner returns the function from a corner to the next one of its face.
func (q *quads) nextCorner() func(int32) int32 {
	cf := q.cornerFaces()
	if cf == nil {
		return func(c int32) int32 { return c&^3 | (c+1)&3 }
	}
	return func(c int32) int32 {
		if f := cf[c]; c+1 == q.fo[f+1] {
			return q.fo[f]
		}
		return c + 1
	}
}

// Positions refines the positions p of the base vertices, onto the limit surface when asked.
func (u *Uniform) Positions(p [][3]float64) [][3]float64 {
	es, vs := u.sharpE, u.sharpV
	for k := 0; ; k++ {
		q := u.levels[k]
		p = u.step(q, p, es, vs)
		var next []sharpEdge
		for _, x := range es {
			if d := decay(x.s); d > 0 {
				next = append(next, sharpEdge{2 * x.e, d}, sharpEdge{2*x.e + 1, d})
			}
		}
		es = next
		vs = slices.DeleteFunc(slices.Clone(vs), func(x sharpVert) bool { return decay(x.s) <= 0 })
		for i := range vs {
			vs[i].s = decay(vs[i].s)
		}
		if k+1 == u.depth {
			if u.opts.Limit {
				p = u.limit(q, p, es, vs)
			}
			return p[:u.NumVerts:u.NumVerts]
		}
	}
}

// valence is the number of faces around vertex v of any level, when it is not on a boundary.
func (u *Uniform) valence(v int) float64 {
	if v < len(u.vn) {
		return float64(u.vn[v])
	}
	return 4
}

// step refines the positions p of q's vertices onto the level below: face points at the face centroids, edge points and vertices by the smooth rules, and then those the sharp edges es and vertices vs touch by theirs.
func (u *Uniform) step(q *quads, p [][3]float64, es []sharpEdge, vs []sharpVert) [][3]float64 {
	out := make([][3]float64, q.nv+q.ne+q.nf)
	ep, fp := out[q.nv:q.nv+q.ne], out[q.nv+q.ne:]
	parallel(q.nf, func(lo, hi int) {
		for f := lo; f < hi; f++ {
			first, last := q.face(int32(f))
			var s [3]float64
			for _, v := range q.fv[first:last] {
				a := &p[v]
				s[0], s[1], s[2] = s[0]+a[0], s[1]+a[1], s[2]+a[2]
			}
			w := 1 / float64(last-first)
			fp[f] = [3]float64{s[0] * w, s[1] * w, s[2] * w}
		}
	})
	cf := q.cornerFaces()
	parallel(q.ne, func(lo, hi int) {
		for e := lo; e < hi; e++ {
			a, b := &p[q.ev[e][0]], &p[q.ev[e][1]]
			h := q.ec[e]
			if h[0] < 0 {
				ep[e] = [3]float64{0.5 * (a[0] + b[0]), 0.5 * (a[1] + b[1]), 0.5 * (a[2] + b[2])}
				continue
			}
			f, g := h[0]>>2, h[1]>>2
			if cf != nil {
				f, g = cf[h[0]], cf[h[1]]
			}
			c, d := &fp[f], &fp[g]
			for i := range 3 {
				ep[e][i] = 0.25 * (a[i] + b[i] + c[i] + d[i])
			}
		}
	})
	// The ring of every vertex, summed over edges and corners in order, so the result does not depend on the cores.
	ring := make([][3]float64, q.nv)
	for _, x := range q.ev {
		a, b := &p[x[0]], &p[x[1]]
		r, s := &ring[x[0]], &ring[x[1]]
		r[0], r[1], r[2] = r[0]+b[0], r[1]+b[1], r[2]+b[2]
		s[0], s[1], s[2] = s[0]+a[0], s[1]+a[1], s[2]+a[2]
	}
	q.addFaces(ring, fp)
	parallel(q.nv, func(lo, hi int) {
		for v := lo; v < hi; v++ {
			n := u.valence(v)
			if n == 0 {
				out[v] = p[v]
				continue
			}
			a, b := (n-2)/n, 1/(n*n)
			for i := range 3 {
				out[v][i] = a*p[v][i] + b*ring[v][i]
			}
		}
	})
	for _, x := range es {
		a, b := &p[q.ev[x.e][0]], &p[q.ev[x.e][1]]
		s := min(x.s, 1)
		for i := range 3 {
			ep[x.e][i] = s*0.5*(a[i]+b[i]) + (1-s)*ep[x.e][i]
		}
	}
	for _, c := range sharpRings(q.ev, es, vs, p) {
		pr, cr := vertexRule(c.vs, c.sharp), vertexRule(decay(c.vs), c.sharpBelow)
		at := func(r rule, sum [3]float64) [3]float64 {
			switch r {
			case smooth, dart:
				return out[c.v]
			case crease:
				return add(scale(p[c.v], 0.75), scale(sum, 0.125))
			}
			return p[c.v]
		}
		to := at(pr, c.sum)
		if pr != cr && pr != smooth && pr != dart {
			w := 0.0
			if c.ending > 0 {
				w = min(c.endingSum/float64(c.ending), 1)
			}
			to = add(scale(to, w), scale(at(cr, c.sumBelow), 1-w))
		}
		out[c.v] = to
	}
	return out
}

// addFaces adds each face's value in fp to the vertices of its corners.
func (q *quads) addFaces(to, fp [][3]float64) {
	for f := range q.nf {
		first, last := q.face(int32(f))
		x := fp[f]
		for _, v := range q.fv[first:last] {
			r := &to[v]
			r[0], r[1], r[2] = r[0]+x[0], r[1]+x[1], r[2]+x[2]
		}
	}
}

// sharpRing is what the rules need of a vertex that is sharp or has sharp edges: its sharpness, how many of its edges are sharp here, below and infinitely, with the sum of their far ends, and the sharpnesses that run out on this level.
type sharpRing struct {
	v                           int32
	vs                          float64
	sharp, sharpBelow, infinite int
	sum, sumBelow, sumInfinite  [3]float64
	ending                      int
	endingSum                   float64
}

// sharpRings gathers the rings of the vertices es and vs name, ev being the edges' ends and p the positions, in the order they are named.
func sharpRings(ev [][2]int32, es []sharpEdge, vs []sharpVert, p [][3]float64) []sharpRing {
	if len(es)+len(vs) == 0 {
		return nil
	}
	slot := make(map[int32]int32, len(es)+len(vs))
	var out []sharpRing
	at := func(v int32) *sharpRing {
		i, ok := slot[v]
		if !ok {
			i = int32(len(out))
			slot[v] = i
			out = append(out, sharpRing{v: v})
		}
		return &out[i]
	}
	for _, x := range vs {
		c := at(x.v)
		c.vs = x.s
		if x.s <= 1 {
			c.ending, c.endingSum = c.ending+1, c.endingSum+x.s
		}
	}
	for _, x := range es {
		a, b := ev[x.e][0], ev[x.e][1]
		for range 2 {
			c := at(a)
			c.sharp, c.sum = c.sharp+1, add(c.sum, p[b])
			if x.s > 1 {
				c.sharpBelow, c.sumBelow = c.sharpBelow+1, add(c.sumBelow, p[b])
			} else {
				c.ending, c.endingSum = c.ending+1, c.endingSum+x.s
			}
			if x.s >= Infinite {
				c.infinite, c.sumInfinite = c.infinite+1, add(c.sumInfinite, p[b])
			}
			a, b = b, a
		}
	}
	return out
}

// limit moves p, the positions of the level below q, to the limit surface. The ring of every vertex of that level follows from q: a face point's is the face's edge points and vertices, an edge point's the edge's ends, its two face points and the edge points either side, and a vertex's the points of its edges and faces. Sharpness left at this level is taken for smooth unless it is infinite, as OpenSubdiv takes it.
func (u *Uniform) limit(q *quads, p [][3]float64, es []sharpEdge, vs []sharpVert) [][3]float64 {
	out := make([][3]float64, len(p))
	ep, fp := p[q.nv:q.nv+q.ne], p[q.nv+q.ne:]
	parallel(q.nf, func(lo, hi int) {
		for f := lo; f < hi; f++ {
			first, last := q.face(int32(f))
			var e, c [3]float64
			for k := first; k < last; k++ {
				a, b := &ep[q.fe[k]], &p[q.fv[k]]
				for i := range 3 {
					e[i] += a[i]
					c[i] += b[i]
				}
			}
			n := float64(last - first)
			w := 1 / (n * (n + 5))
			o, x := &out[q.nv+q.ne+f], &fp[f]
			for i := range 3 {
				o[i] = (1-5*n*w)*x[i] + w*(4*e[i]+c[i])
			}
		}
	})
	next := q.nextCorner()
	cf := q.cornerFaces()
	parallel(q.ne, func(lo, hi int) {
		for e := lo; e < hi; e++ {
			h := q.ec[e]
			o, x := &out[q.nv+e], &ep[e]
			if h[0] < 0 {
				*o = *x
				continue
			}
			a, b := &p[q.ev[e][0]], &p[q.ev[e][1]]
			f, g := h[0]>>2, h[1]>>2
			if cf != nil {
				f, g = cf[h[0]], cf[h[1]]
			}
			c, d := &fp[f], &fp[g]
			var s [3]float64
			for _, k := range h {
				if cf == nil {
					i, j := &ep[q.fe[k&^3|(k+1)&3]], &ep[q.fe[k&^3|(k+3)&3]]
					s[0], s[1], s[2] = s[0]+i[0]+j[0], s[1]+i[1]+j[1], s[2]+i[2]+j[2]
					continue
				}
				// The edge points of the corners after and before k, the latter found by going round.
				after, before := next(k), k
				for j := after; j != k; j = next(j) {
					before = j
				}
				s = add(s, add(ep[q.fe[after]], ep[q.fe[before]]))
			}
			for i := range 3 {
				o[i] = (16*x[i] + 4*(a[i]+b[i]+c[i]+d[i]) + s[i]) / 36
			}
		}
	})
	ring := make([][3]float64, q.nv)
	for e, x := range q.ev {
		m := &ep[e]
		r, s := &ring[x[0]], &ring[x[1]]
		r[0], r[1], r[2] = r[0]+4*m[0], r[1]+4*m[1], r[2]+4*m[2]
		s[0], s[1], s[2] = s[0]+4*m[0], s[1]+4*m[1], s[2]+4*m[2]
	}
	q.addFaces(ring, fp)
	parallel(q.nv, func(lo, hi int) {
		for v := lo; v < hi; v++ {
			n := u.valence(v)
			if n == 0 {
				out[v] = p[v]
				continue
			}
			w := 1 / (n * (n + 5))
			for i := range 3 {
				out[v][i] = (1-5*n*w)*p[v][i] + w*ring[v][i]
			}
		}
	})
	// The sharp edges left are halves of q's.
	ends := make([][2]int32, len(es))
	halves := make([]sharpEdge, len(es))
	for i, x := range es {
		m := int32(q.nv) + x.e/2
		ends[i] = [2]int32{q.ev[x.e/2][x.e%2], m}
		halves[i] = sharpEdge{int32(i), x.s}
	}
	for _, c := range sharpRings(ends, halves, vs, p) {
		switch {
		case c.vs >= Infinite:
			out[c.v] = p[c.v]
		case c.infinite == 0 || vertexRule(c.vs, c.sharp) == dart:
		case c.infinite == 2:
			out[c.v] = add(scale(p[c.v], 2.0/3), scale(c.sumInfinite, 1.0/6))
		default:
			out[c.v] = p[c.v]
		}
	}
	return out
}

// parallel runs f over [0, n) in ranges on every core; each call must write only its own outputs, so the result does not depend on the scheduling.
func parallel(n int, f func(lo, hi int)) {
	const chunk = 1 << 14
	workers := min(runtime.GOMAXPROCS(0), (n+chunk-1)/chunk)
	if workers <= 1 {
		if n > 0 {
			f(0, n)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				lo := int(next.Add(chunk)) - chunk
				if lo >= n {
					return
				}
				f(lo, min(lo+chunk, n))
			}
		})
	}
	wg.Wait()
}
