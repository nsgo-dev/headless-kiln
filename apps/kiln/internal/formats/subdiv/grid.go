package subdiv

import (
	"math"
	"slices"
)

// GridPoint is a subdivided vertex seen as a point of one corner's grid, as Blender's multiresolution displacement is laid out: each corner of a base face has a square grid of side 2^(Levels-1)+1 running from the face's centre (X, Y = 0) to the corner (X, Y = 2^(Levels-1)), X toward the middle of the corner's edge to the next corner and Y toward the middle of the edge from the previous corner. A vertex on a grid's border lies on every grid that shares it. DU and DV are the limit surface's tangents there along the grid's X and Y, unnormalized.
type GridPoint struct {
	Vertex       int32
	Face, Corner int32
	X, Y         int32
	DU, DV       [3]float64
}

// Grids returns the limit positions of the subdivided vertices, as Positions does, and every vertex as a point of each corner grid it lies on, base face by base face, corner by corner, row (Y) by row. The tangents are OpenSubdiv's at its patches' corners on the isolation level: the limit tangent masks of a smooth vertex, along a crease or boundary its tangent and, across it, the tangents of OpenSubdiv's Gregory boundary patches, and from a corner straight along its edges.
func (s *Surface) Grids(p [][3]float64) ([][3]float64, []GridPoint) {
	in := make([]float64, 3*len(p))
	for i, x := range p {
		copy(in[3*i:], x[:])
	}
	for i, l := range s.levels[:len(s.levels)-1] {
		in = l.vertex(s.levels[i+1], in, 3)
	}
	last := s.levels[len(s.levels)-1]
	lim := s.limit(last, slices.Clone(in), 3, true)
	// Tangents are taken where OpenSubdiv's patches are, on the isolation level when it lies below the last level: a vertex that is not smooth is refined down to it with its one-ring (see vring.tangent).
	steps := max(0, s.opts.Quality-(len(s.levels)-1))
	pos := make([][3]float64, s.NumVerts)
	lastOf := make([]int32, s.NumVerts)
	for v, o := range s.vertOut {
		if o >= 0 {
			copy(pos[o][:], lim[3*v:3*v+3])
			lastOf[o] = int32(v)
		}
	}
	top := s.levels[s.opts.Levels]
	// tangent is the limit tangent at subdivided vertex a along the edge toward b, which lies along one of a's edges on the last level.
	tangent := func(a, b int32) [3]float64 {
		v, w := int(lastOf[a]), lastOf[b]
		e := int32(-1)
		for _, x := range top.vertEdges(v) {
			if top.other(x, v) == w {
				e = x
			}
		}
		if e < 0 {
			return [3]float64{}
		}
		for _, l := range s.levels[s.opts.Levels : len(s.levels)-1] {
			if l.ev[e][0] == int32(v) {
				e = 2 * e
			} else {
				e = 2*e + 1
			}
		}
		r, edges, ok := last.vring(in, v)
		if !ok {
			// Around a vertex whose faces do not join up, straight along the edge.
			w := last.other(e, v)
			return sub3([3]float64{in[3*w], in[3*w+1], in[3*w+2]}, r.v)
		}
		return r.tangent(slices.Index(edges, e), steps)
	}
	base := s.levels[0]
	h := int32(1) << (s.opts.Levels - 1)
	var out []GridPoint
	for f := range base.numFaces() {
		n := base.fo[f+1] - base.fo[f]
		for k := range n {
			at := func(x, y int32) int32 { return s.gridVert(f, k, x, y) }
			for y := range h + 1 {
				for x := range h + 1 {
					g := GridPoint{Vertex: at(x, y), Face: int32(f), Corner: k, X: x, Y: y}
					if x < h {
						g.DU = tangent(g.Vertex, at(x+1, y))
					} else {
						g.DU = neg(tangent(g.Vertex, at(x-1, y)))
					}
					if y < h {
						g.DV = tangent(g.Vertex, at(x, y+1))
					} else {
						g.DV = neg(tangent(g.Vertex, at(x, y-1)))
					}
					out = append(out, g)
				}
			}
		}
	}
	return pos, out
}

func neg(a [3]float64) [3]float64 { return [3]float64{-a[0], -a[1], -a[2]} }

// vring is the one-ring of a vertex on a level of quads: the vertex, the far ends of its edges in order around it, the far corners of the faces between them (face i between edges i and i+1, and when the ring closes the last face between the last edge and the first) and which edges are infinitely sharp, with the vertex's own rule.
type vring struct {
	v      [3]float64
	e, f   [][3]float64
	inf    []bool
	closed bool
	// corner is set for an infinitely sharp vertex; sharp counts the edges of any sharpness, which with inf tells a dart from a corner as limit does.
	corner bool
	sharp  int
}

// vring returns the one-ring of vertex v of positions data, starting from an edge with one face when v has one, and the edges in its order; ok is false where the faces around v do not join up, when the ring holds only the vertex.
func (l *level) vring(data []float64, v int) (r vring, edges []int32, ok bool) {
	pt := func(x int32) [3]float64 { return [3]float64{data[3*x], data[3*x+1], data[3*x+2]} }
	r.v, r.corner = pt(int32(v)), l.vs[v] >= Infinite
	vEdges := l.vertEdges(v)
	start := vEdges[0]
	boundary := func(e int32) bool { return len(l.edgeFaces(int(e))) == 1 }
	for _, e := range vEdges {
		if boundary(e) && start == vEdges[0] {
			start = e
		}
		if l.es[e] > 0 {
			r.sharp++
		}
	}
	var faces []int32
	if fs := l.edgeFaces(int(start)); len(fs) > 0 {
		edges, faces, ok = l.ring(v, start, fs[0], boundary)
	}
	if !ok || len(edges) != len(vEdges) {
		return vring{v: r.v}, nil, false
	}
	r.closed = len(faces) == len(edges)
	for _, e := range edges {
		r.e = append(r.e, pt(l.other(e, v)))
		r.inf = append(r.inf, l.es[e] >= Infinite)
	}
	for _, f := range faces {
		r.f = append(r.f, pt(l.opposite(f, v)))
	}
	return r, edges, true
}

// refine moves the ring one level down: face points at the faces' centroids, an edge's point at its midpoint when it is infinitely sharp and by the smooth rule otherwise, and the vertex by its rule.
func (r *vring) refine() {
	ne, nf := len(r.e), len(r.f)
	fp := make([][3]float64, nf)
	for i := range nf {
		fp[i] = scale(add(add(r.v, r.e[i]), add(r.f[i], r.e[(i+1)%ne])), 0.25)
	}
	ep := make([][3]float64, ne)
	for i := range ne {
		left, right := i-1, i
		if left < 0 && r.closed {
			left = nf - 1
		}
		if r.inf[i] || left < 0 || right >= nf {
			ep[i] = scale(add(r.v, r.e[i]), 0.5)
			continue
		}
		ep[i] = scale(add(add(r.v, r.e[i]), add(fp[left], fp[right])), 0.25)
	}
	var infs []int
	for i, x := range r.inf {
		if x {
			infs = append(infs, i)
		}
	}
	switch rl := vertexRule(0, r.sharp); {
	case r.corner || rl == corner || len(infs) > 2:
	case len(infs) == 2:
		r.v = add(scale(r.v, 0.75), scale(add(r.e[infs[0]], r.e[infs[1]]), 0.125))
	default:
		n := float64(nf)
		v := scale(r.v, (n-2)/n)
		for i := range ne {
			v = add(v, scale(add(r.e[i], fp[i]), 1/(n*n)))
		}
		r.v = v
	}
	r.e, r.f = ep, fp
}

// tangent is the limit tangent at the ring's vertex along its edge j, OpenSubdiv's at its patches' corners once the ring is refined steps more levels when the vertex is not smooth: from a corner straight along the edge, along a crease toward the edge's end and away from the crease's other edge, across a crease the tangent of OpenSubdiv's Gregory boundary patch for that edge, and at a smooth vertex OpenSubdiv's limit tangent mask turned to the edge (which refinement only scales).
func (r vring) tangent(j, steps int) [3]float64 {
	var infs []int
	for i, x := range r.inf {
		if x {
			infs = append(infs, i)
		}
	}
	smooth := !r.corner && r.closed && (len(infs) == 0 || vertexRule(0, r.sharp) == dart)
	if smooth && len(r.f) > 2 {
		return r.smoothTangent(j)
	}
	for range steps {
		r.refine()
	}
	switch {
	case smooth, r.corner, len(r.f) < 2, len(infs) != 2:
		return sub3(r.e[j], r.v)
	case r.inf[j]:
		o := infs[0]
		if o == j {
			o = infs[1]
		}
		return sub3(r.e[j], r.e[o])
	}
	// The span of faces between the crease's two edges that j lies in.
	a, b := infs[0], infs[1]
	if j < a || j > b {
		a, b = b, a
	}
	var e, f [][3]float64
	for i := a; ; i = (i + 1) % len(r.e) {
		e = append(e, r.e[i])
		if i == b {
			break
		}
		f = append(f, r.f[i])
	}
	return creaseTangent(r.v, e, f, (j-a+len(r.e))%len(r.e))
}

// smoothTangent is OpenSubdiv's limit tangent mask of a smooth vertex turned to edge j.
func (r vring) smoothTangent(j int) [3]float64 {
	n := len(r.e)
	fs := 1.0
	if n != 4 {
		theta := 2 * math.Pi / float64(n)
		c, ch := math.Cos(theta), math.Cos(theta/2)
		lambda := 5.0/16 + (c+ch*math.Sqrt(2*(9+c)))/16
		fs = 1 / (4*lambda - 1)
	}
	cosAt := func(i int) float64 {
		i = ((i-j)%n + n) % n
		if n == 4 {
			return [4]float64{1, 0, -1, 0}[i]
		}
		return math.Cos(2 * math.Pi * float64(i) / float64(n))
	}
	var t [3]float64
	for i := range n {
		t = add(t, scale(r.e[i], 4*cosAt(i)))
		t = add(t, scale(r.f[i], fs*(cosAt(i)+cosAt(i+1))))
	}
	return t
}

// creaseTangent is the tangent of OpenSubdiv's Gregory boundary patch at vertex v along interior edge j of a span of edge ends e and face corners f (f[i] between e[i] and e[i+1]) between two crease edges, e[0] and e[len(e)-1]: the cross-boundary tangent turned by j/k of a half turn toward the boundary tangent, k faces making the span.
func creaseTangent(v [3]float64, e, f [][3]float64, j int) [3]float64 {
	k := len(f)
	theta := math.Pi / float64(k)
	c, s := math.Cos(theta), math.Sin(theta)
	div := 1 / (3*float64(k) + c)
	phi := theta * float64(j)
	sp, cp := math.Sin(phi)/3, math.Cos(phi)/6
	alpha := -(1 + 2*c) * math.Sqrt(1+c) * div / math.Sqrt(1-c)
	t := scale(v, sp*(-4*s*div))
	t = add(t, scale(e[0], sp*alpha+cp))
	t = add(t, scale(e[k], sp*alpha-cp))
	t = add(t, scale(f[0], sp*s*div))
	for i := 1; i < k; i++ {
		si, si1 := math.Sin(theta*float64(i)), math.Sin(theta*float64(i+1))
		t = add(t, scale(e[i], sp*4*si*div))
		t = add(t, scale(f[i], sp*(si+si1)*div))
	}
	return t
}

func add(a, b [3]float64) [3]float64  { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

// ring walks around vertex v from edge start through face f, listing the edges it crosses (start first) and the faces between them, until it comes back to start or reaches an edge stop accepts, which ends the list; ok is false where the faces around v do not join up.
func (l *level) ring(v int, start, f int32, stop func(int32) bool) (edges, faces []int32, ok bool) {
	e := start
	for range len(l.vertFaces(v)) + 1 {
		edges = append(edges, e)
		faces = append(faces, f)
		first := l.fo[f]
		var in, out int32 = -1, -1
		for k := range int32(4) {
			if l.fv[first+k] == int32(v) {
				in, out = l.fe[first+(k+3)%4], l.fe[first+k]
			}
		}
		next := in
		if next == e {
			next = out
		} else if out != e {
			return nil, nil, false
		}
		if next == start {
			return edges, faces, true
		}
		if stop(next) {
			return append(edges, next), faces, true
		}
		fs := l.edgeFaces(int(next))
		if len(fs) != 2 {
			return nil, nil, false
		}
		if fs[0] == f {
			f = fs[1]
		} else {
			f = fs[0]
		}
		e = next
	}
	return nil, nil, false
}

// opposite is the vertex of quad f across from its corner at v.
func (l *level) opposite(f int32, v int) int32 {
	first := l.fo[f]
	for k := range int32(4) {
		if l.fv[first+k] == int32(v) {
			return l.fv[first+(k+2)%4]
		}
	}
	return int32(v)
}
