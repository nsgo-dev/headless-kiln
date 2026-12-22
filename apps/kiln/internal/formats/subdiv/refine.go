package subdiv

import "math"

// rule is how a vertex moves under refinement, as OpenSubdiv's Sdc::Crease::Rule names it.
type rule int

const (
	smooth rule = iota
	dart
	crease
	corner
)

// vertexRule is the rule of a vertex of sharpness vs with sharpEdges sharp edges.
func vertexRule(vs float64, sharpEdges int) rule {
	if vs > 0 {
		return corner
	}
	switch sharpEdges {
	case 0:
		return smooth
	case 1:
		return dart
	case 2:
		return crease
	}
	return corner
}

// mask accumulates weighted vertices of a level into one value.
type mask struct {
	dim int
	in  []float64
	out []float64
}

func (m mask) add(v int32, w float64) {
	for d := range m.dim {
		m.out[d] += w * m.in[int(v)*m.dim+d]
	}
}

// faceCentre adds face f's centroid with weight w.
func (l *level) faceCentre(m mask, f int32, w float64) {
	vs := l.fv[l.fo[f]:l.fo[f+1]]
	for _, v := range vs {
		m.add(v, w/float64(len(vs)))
	}
}

// vertexPoint adds, with weight w, the position vertex v moves to under rule r, the sharp edges being those sharp reports.
func (l *level) vertexPoint(m mask, v int, r rule, sharp func(e int32) bool, w float64) {
	faces := l.vertFaces(v)
	switch r {
	case smooth, dart:
		n := float64(len(faces))
		m.add(int32(v), w*(n-2)/n)
		for _, e := range l.vertEdges(v) {
			m.add(l.other(e, v), w/(n*n))
		}
		for _, f := range faces {
			l.faceCentre(m, f, w/(n*n))
		}
	case crease:
		m.add(int32(v), w*0.75)
		for _, e := range l.vertEdges(v) {
			if sharp(e) {
				m.add(l.other(e, v), w*0.125)
			}
		}
	default:
		m.add(int32(v), w)
	}
}

// vertexRules returns vertex v's rule on l and on the level below; a vertex without faces moves along the curve of its edges when it has two and stays otherwise.
func (l *level) vertexRules(v int) (parent, child rule) {
	edges := l.vertEdges(v)
	if len(l.vertFaces(v)) == 0 {
		if len(edges) == 2 {
			return crease, crease
		}
		return corner, corner
	}
	ps, cs := 0, 0
	for _, e := range edges {
		if l.es[e] > 0 {
			ps++
		}
		if decay(l.es[e]) > 0 {
			cs++
		}
	}
	return vertexRule(l.vs[v], ps), vertexRule(decay(l.vs[v]), cs)
}

// fraction is how much of a vertex's parent rule to take when its sharpness runs out at this level, OpenSubdiv's fractional weight for uniform decay: the mean sharpness of the vertex and the edges whose sharpness ends here, at most 1.
func (l *level) fraction(v int) float64 {
	sum, n := 0.0, 0
	if s := l.vs[v]; s > 0 && decay(s) <= 0 {
		sum, n = sum+s, n+1
	}
	for _, e := range l.vertEdges(v) {
		if s := l.es[e]; s > 0 && s <= 1 {
			sum, n = sum+s, n+1
		}
	}
	if n == 0 {
		return 0
	}
	return math.Min(sum/float64(n), 1)
}

// vertex refines per-vertex data of l onto its child c with the Catmull-Clark rules: face points at the face centroids, edge points by the smooth rule blended toward the midpoint by the edge's sharpness, and vertex points by each vertex's rule.
func (l *level) vertex(c *level, in []float64, dim int) []float64 {
	out := make([]float64, c.nv*dim)
	at := func(i int) mask { return mask{dim: dim, in: in, out: out[i*dim : (i+1)*dim]} }
	ne := len(l.ev)
	for f := range l.numFaces() {
		l.faceCentre(at(l.nv+ne+f), int32(f), 1)
	}
	for e, p := range l.ev {
		m := at(l.nv + e)
		faces := l.edgeFaces(e)
		s := l.es[e]
		if s >= 1 || len(faces) != 2 {
			m.add(p[0], 0.5)
			m.add(p[1], 0.5)
			continue
		}
		m.add(p[0], 0.5*s+0.25*(1-s))
		m.add(p[1], 0.5*s+0.25*(1-s))
		for _, f := range faces {
			l.faceCentre(m, f, 0.25*(1-s))
		}
	}
	for v := range l.nv {
		m := at(v)
		pr, cr := l.vertexRules(v)
		parentSharp := func(e int32) bool { return l.es[e] > 0 }
		if len(l.vertFaces(v)) == 0 {
			parentSharp = func(int32) bool { return true }
		}
		if pr == cr || pr == smooth || pr == dart {
			l.vertexPoint(m, v, pr, parentSharp, 1)
			continue
		}
		w := l.fraction(v)
		l.vertexPoint(m, v, pr, parentSharp, w)
		l.vertexPoint(m, v, cr, func(e int32) bool { return decay(l.es[e]) > 0 }, 1-w)
	}
	return out
}

// varying refines per-vertex data of l onto c bilinearly: vertices keep their values, edge points take their edge's midpoint and face points their face's centroid.
func (l *level) varying(c *level, in []float64, dim int) []float64 {
	out := make([]float64, c.nv*dim)
	copy(out, in[:l.nv*dim])
	ne := len(l.ev)
	for e, p := range l.ev {
		for d := range dim {
			out[(l.nv+e)*dim+d] = 0.5 * (in[int(p[0])*dim+d] + in[int(p[1])*dim+d])
		}
	}
	for f := range l.numFaces() {
		l.faceCentre(mask{dim: dim, in: in, out: out[(l.nv+ne+f)*dim : (l.nv+ne+f+1)*dim]}, int32(f), 1)
	}
	return out
}

// limit returns per-vertex data of l, a level of quads, moved to the limit surface as OpenSubdiv's patches evaluate it at their corners on the isolation level: features of finite sharpness count as smooth there, a vertex on two infinitely sharp edges takes the crease limit unless it is a topological corner (one face), which stays where it is as OpenSubdiv's legacy sharp-corner patches keep it, and a vertex on one infinitely sharp edge is a dart when its other edges are smooth and a corner otherwise. A vertex without faces takes the limit of the curve its two edges make, or stays where it is; when facesToo is false only those move.
func (l *level) limit(in []float64, dim int, facesToo bool) []float64 {
	out := make([]float64, len(in))
	copy(out, in)
	for v := range l.nv {
		m := mask{dim: dim, in: in, out: out[v*dim : (v+1)*dim]}
		faces, edges := l.vertFaces(v), l.vertEdges(v)
		if len(faces) == 0 {
			if len(edges) == 2 {
				clear(m.out)
				m.add(int32(v), 2.0/3)
				m.add(l.other(edges[0], v), 1.0/6)
				m.add(l.other(edges[1], v), 1.0/6)
			}
			continue
		}
		if !facesToo || l.vs[v] >= Infinite {
			continue
		}
		var inf []int32
		sharp := 0
		for _, e := range edges {
			if l.es[e] >= Infinite {
				inf = append(inf, e)
			}
			if l.es[e] > 0 {
				sharp++
			}
		}
		if len(inf) > 0 && vertexRule(l.vs[v], sharp) != dart {
			if len(inf) != 2 || len(faces) == 1 {
				continue
			}
			clear(m.out)
			m.add(int32(v), 2.0/3)
			m.add(l.other(inf[0], v), 1.0/6)
			m.add(l.other(inf[1], v), 1.0/6)
			continue
		}
		clear(m.out)
		n := float64(len(faces))
		fw := 1 / (n * (n + 5))
		m.add(int32(v), 1-n*5*fw)
		for _, e := range edges {
			m.add(l.other(e, v), 4*fw)
		}
		for _, f := range faces {
			first := l.fo[f]
			for k := range int32(4) {
				if l.fv[first+k] == int32(v) {
					m.add(l.fv[first+(k+2)%4], fw)
				}
			}
		}
	}
	return out
}

// sharpCorners returns the topological corners of l (one face, two infinitely sharp edges, no infinite sharpness of their own) that OpenSubdiv keeps at the isolation level, each with its two edge neighbours.
func (l *level) sharpCorners() [][3]int32 {
	var out [][3]int32
	for v := range l.nv {
		if len(l.vertFaces(v)) != 1 || l.vs[v] >= Infinite {
			continue
		}
		var nb []int32
		for _, e := range l.vertEdges(v) {
			if l.es[e] >= Infinite {
				nb = append(nb, l.other(e, v))
			}
		}
		if len(nb) == 2 {
			out = append(out, [3]int32{int32(v), nb[0], nb[1]})
		}
	}
	return out
}

// creaseCorners moves the corners sharpCorners names to where steps more levels of the crease rule take them, since the isolation level lies that far below the one refined.
func creaseCorners(data []float64, dim int, corners [][3]int32, steps int) {
	for _, c := range corners {
		v := make([]float64, 3*dim)
		for i, x := range c {
			copy(v[i*dim:], data[int(x)*dim:int(x+1)*dim])
		}
		for range steps {
			for d := range dim {
				p, a, b := v[d], v[dim+d], v[2*dim+d]
				v[d], v[dim+d], v[2*dim+d] = 0.75*p+0.125*(a+b), 0.5*(p+a), 0.5*(p+b)
			}
		}
		copy(data[int(c[0])*dim:], v[:dim])
	}
}

// spread carries per-vertex flags of l onto c as Surface.Spread describes.
func (l *level) spread(c *level, in []float64, dim int) []float64 {
	out := make([]float64, c.nv*dim)
	copy(out, in[:l.nv*dim])
	take := func(to int, from int32) {
		for d := range dim {
			out[to*dim+d] = max(out[to*dim+d], in[int(from)*dim+d])
		}
	}
	ne := len(l.ev)
	for e, p := range l.ev {
		take(l.nv+e, p[0])
		take(l.nv+e, p[1])
		for _, f := range l.edgeFaces(e) {
			for _, v := range l.fv[l.fo[f]:l.fo[f+1]] {
				take(l.nv+e, v)
			}
		}
	}
	for f := range l.numFaces() {
		for _, v := range l.fv[l.fo[f]:l.fo[f+1]] {
			take(l.nv+ne+f, v)
		}
	}
	return out
}
