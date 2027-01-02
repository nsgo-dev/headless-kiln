package cadjoin

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// ring is where a rod goes into a body: the outline of the rod across its axis, which runs out of the body, and where it meets the body below each of its corners.
type ring struct {
	c, d, u, v cadcore.Vec3
	// line are the corners of the outline round c in the frame u, v.
	line []cadcore.Vec2
	// round is whether the rod is round there, and radius its mean radius.
	round  bool
	radius float64
}

// mostRodEdges is how many edges a part may have to be taken for a rod.
const mostRodEdges = 20000

// rodsInto finds where part a, as a rod, goes into part b.
func (j *joiner) rodsInto(a, b int) []ring {
	m := j.parts[a].Mesh
	if len(m.Verts) > mostRodEdges/2 {
		return nil
	}
	tree := j.tree(b)
	near, eps := j.boxes[b], j.eps(a, b)
	type cut struct {
		p   cadcore.Vec3
		dir cadcore.Vec3
	}
	// The edges of the rod that come out of the body, each with the direction it comes out.
	cuts := map[cadcore.EdgeKey][]cut{}
	beside := map[cadcore.EdgeKey][]int{}
	for f := range m.Faces {
		vs := m.Faces[f].Verts
		for k, x := range vs {
			e := cadcore.MakeEdgeKey(x, vs[(k+1)%len(vs)])
			beside[e] = append(beside[e], f)
			if len(beside[e]) > 1 {
				continue
			}
			p, q := m.Verts[e.A], m.Verts[e.B]
			box := cadcore.EmptyBBox()
			box.Expand(p)
			box.Expand(q)
			if !cadcore.BoxesOverlap(box, near, eps) {
				continue
			}
			d := q.Sub(p)
			l := d.Len()
			if l < eps/4 {
				continue
			}
			d = d.Scale(1 / l)
			for at := -eps; ; {
				h := tree.Raycast(p, d, at, l+eps)
				if !h.Hit {
					break
				}
				if s := h.Normal.Dot(d); math.Abs(s) > .25 {
					cuts[e] = append(cuts[e], cut{h.Point, d.Scale(math.Copysign(1, s))})
				}
				at = h.Dist + eps
			}
		}
	}
	if len(cuts) < 3 {
		return nil
	}
	// Cuts on the edges of one face that come out the same way belong together.
	type ref struct {
		e cadcore.EdgeKey
		i int
	}
	var order []ref
	for f := range m.Faces {
		vs := m.Faces[f].Verts
		for k, x := range vs {
			e := cadcore.MakeEdgeKey(x, vs[(k+1)%len(vs)])
			for i := range cuts[e] {
				if r := (ref{e, i}); !slices.Contains(order[max(0, len(order)-8):], r) {
					order = append(order, r)
				}
			}
		}
	}
	seen := map[ref]bool{}
	var out []ring
	for _, first := range order {
		if seen[first] {
			continue
		}
		seen[first] = true
		group := []ref{first}
		faces := map[int]bool{}
		for k := 0; k < len(group); k++ {
			g := cuts[group[k].e][group[k].i]
			for _, f := range beside[group[k].e] {
				faces[f] = true
				vs := m.Faces[f].Verts
				for q, x := range vs {
					e := cadcore.MakeEdgeKey(x, vs[(q+1)%len(vs)])
					best, far := -1, 0.0
					for i, o := range cuts[e] {
						if r := (ref{e, i}); !seen[r] && o.dir.Dot(g.dir) > .5 {
							if d := o.p.Sub(g.p).Len(); best < 0 || d < far {
								best, far = i, d
							}
						}
					}
					if best >= 0 {
						seen[ref{e, best}] = true
						group = append(group, ref{e, best})
					}
				}
			}
		}
		if len(group) < 3 {
			continue
		}
		pts := make([]cadcore.Vec3, len(group))
		var dir cadcore.Vec3
		for i, r := range group {
			pts[i] = cuts[r.e][r.i].p
			dir = dir.Add(cuts[r.e][r.i].dir)
		}
		if r, ok := j.outline(a, b, pts, dir.Norm(), faces); ok {
			out = append(out, r)
		}
	}
	return out
}

// outline takes the outline of rod a where it comes out of body b at the points pts, along dir, on the given faces.
func (j *joiner) outline(a, b int, pts []cadcore.Vec3, dir cadcore.Vec3, faces map[int]bool) (ring, bool) {
	m := j.parts[a].Mesh
	// The axis is the direction the faces run along: across all their normals.
	var q [3][3]float64
	order := make([]int, 0, len(faces))
	for f := range faces {
		order = append(order, f)
	}
	slices.Sort(order)
	for _, f := range order {
		n := m.FaceNormalArea(m.Faces[f].Verts).Norm()
		if math.Abs(n.Dot(dir)) > .6 {
			// An end, or a bevel at it.
			continue
		}
		for r := range 3 {
			for c := range 3 {
				q[r][c] += n.Axis(r) * n.Axis(c)
			}
		}
	}
	for range 3 {
		dir = leastAlong(q, dir)
	}
	var c cadcore.Vec3
	for _, p := range pts {
		c = c.Add(p)
	}
	c = c.Scale(1 / float64(len(pts)))
	spread := 0.0
	low, high := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		h := p.Sub(c).Dot(dir)
		low, high = min(low, h), max(high, h)
		spread = max(spread, p.Sub(c).Sub(dir.Scale(h)).Len())
	}
	if spread == 0 || high-low > 2.4*spread {
		return ring{}, false
	}
	r := ring{d: dir}
	r.u, r.v = across(dir)
	// Just above where it comes out, clear of a bevelled end.
	up := high + .45*spread
	tree := j.tree(a)
	const n = 24
	for pass := range 2 {
		var line [n]cadcore.Vec2
		o := c.Add(dir.Scale(up))
		for i := range n {
			s, k := math.Sincos(2 * math.Pi * float64(i) / n)
			h := tree.Raycast(o, r.u.Scale(k).Add(r.v.Scale(s)), 0, 2.5*spread)
			if !h.Hit || h.Normal.Dot(h.Point.Sub(o)) <= 0 {
				return ring{}, false
			}
			line[i] = cadcore.Vec2{X: k * h.Dist, Y: s * h.Dist}
		}
		var mid cadcore.Vec2
		area := 0.0
		for i := range n {
			p, q := line[i], line[(i+1)%n]
			w := p.Cross(q) / 2
			area += w
			mid = mid.Add(p.Add(q).Scale(w / 3))
		}
		mid = mid.Scale(1 / area)
		if pass == 0 {
			c = c.Add(r.u.Scale(mid.X)).Add(r.v.Scale(mid.Y))
			continue
		}
		least, most := math.Inf(1), 0.0
		for _, p := range line {
			least, most = min(least, p.Len()), max(most, p.Len())
			r.radius += p.Len() / n
		}
		if most > 2.2*least {
			return ring{}, false
		}
		r.round = most < 1.04*least
		r.line = line[:]
	}
	// A rod stands out of the body by more than it is wide and is narrower than the body.
	reach := math.Inf(-1)
	for _, p := range m.Verts {
		reach = max(reach, p.Sub(c).Dot(dir))
	}
	if reach < 3*r.radius || j.boxes[b].Size().Len() < 4*r.radius {
		return ring{}, false
	}
	r.c = c.Add(dir.Scale(up))
	if !r.round {
		r.corners(m, order)
	} else if r.radius < .01*j.scale(a, b) {
		thin := make([]cadcore.Vec2, 0, n/2)
		for i := 0; i < n; i += 2 {
			thin = append(thin, r.line[i])
		}
		r.line = thin
	}
	return r, true
}

// corners replaces the outline of a square rod by the points of the rod's own edges, where the faces are few.
func (r *ring) corners(m *cadcore.PolyMesh, faces []int) {
	type corner struct {
		p cadcore.Vec2
		a float64
	}
	var at []corner
	seen := map[cadcore.EdgeKey]bool{}
	for _, f := range faces {
		vs := m.Faces[f].Verts
		for k, x := range vs {
			e := cadcore.MakeEdgeKey(x, vs[(k+1)%len(vs)])
			p, q := m.Verts[e.A].Sub(r.c), m.Verts[e.B].Sub(r.c)
			h, g := p.Dot(r.d), q.Dot(r.d)
			if seen[e] || h > 0 == (g > 0) {
				continue
			}
			seen[e] = true
			s := p.Lerp(q, h/(h-g))
			w := cadcore.Vec2{X: s.Dot(r.u), Y: s.Dot(r.v)}
			at = append(at, corner{w, math.Atan2(w.Y, w.X)})
		}
	}
	slices.SortFunc(at, func(a, b corner) int {
		if a.a < b.a {
			return -1
		}
		return 1
	})
	line := make([]cadcore.Vec2, 0, len(at))
	for _, c := range at {
		if len(line) == 0 || c.p.Sub(line[len(line)-1]).Len() > .02*r.radius {
			line = append(line, c.p)
		}
	}
	if len(line) > 1 && line[0].Sub(line[len(line)-1]).Len() < .02*r.radius {
		line = line[:len(line)-1]
	}
	if len(line) < 3 || len(line) > 24 {
		return
	}
	// Long sides take a point between, so that the foot follows a body that is not flat.
	out := make([]cadcore.Vec2, 0, 2*len(line))
	for i, p := range line {
		q := line[(i+1)%len(line)]
		out = append(out, p)
		if q.Sub(p).Len() > 1.1*r.radius {
			out = append(out, between(p, q, .5))
		}
	}
	for i, p := range out {
		if p.Cross(out[(i+1)%len(out)]) <= 0 {
			return
		}
	}
	r.line = out
}

func between(a, b cadcore.Vec2, t float64) cadcore.Vec2 { return a.Add(b.Sub(a).Scale(t)) }

// leastAlong turns d towards the direction in which q is least, by one step of inverse iteration.
func leastAlong(q [3][3]float64, d cadcore.Vec3) cadcore.Vec3 {
	e := 1e-9 * (q[0][0] + q[1][1] + q[2][2])
	a := cadcore.Vec3{X: q[0][0] + e, Y: q[1][0], Z: q[2][0]}
	b := cadcore.Vec3{X: q[0][1], Y: q[1][1] + e, Z: q[2][1]}
	c := cadcore.Vec3{X: q[0][2], Y: q[1][2], Z: q[2][2] + e}
	det := a.Dot(b.Cross(c))
	if det == 0 {
		return d
	}
	x := cadcore.Vec3{X: d.Dot(b.Cross(c)) / det, Y: a.Dot(d.Cross(c)) / det, Z: a.Dot(b.Cross(d)) / det}.Norm()
	if x.Dot(d) < 0 {
		x = x.Neg()
	}
	if x.LenSq() == 0 {
		return d
	}
	return x
}

// grown is the outline w further out.
func (r *ring) grown(w float64) []cadcore.Vec2 {
	n := len(r.line)
	out := make([]cadcore.Vec2, n)
	side := func(i int) cadcore.Vec2 {
		d := r.line[(i+1)%n].Sub(r.line[i])
		l := d.Len()
		return cadcore.Vec2{X: d.Y / l, Y: -d.X / l}
	}
	for i := range n {
		a, b := side((i+n-1)%n), side(i)
		s := a.Add(b)
		out[i] = r.line[i].Add(s.Scale(w / max(1+a.Dot(b), .5)))
	}
	return out
}

func (r *ring) point(q cadcore.Vec2, h float64) cadcore.Vec3 {
	return r.c.Add(r.u.Scale(q.X)).Add(r.v.Scale(q.Y)).Add(r.d.Scale(h))
}

// goRound lays a collar or a weld bead round each of the rings of rod in body.
func (j *joiner) goRound(rings []ring, rod, body int, kind Kind, like int, want *Want) []Joint {
	out := cadcore.NewPolyMesh()
	n, scale := 0, j.scale(rod, body)
	for i := range rings {
		r := &rings[i]
		size := 0.0
		if want != nil {
			size = want.Size
		}
		if size == 0 {
			share := .3
			if kind == Weld {
				share = .26
			}
			if size = min(share*r.radius, mostHead*scale/2); size < leastHead*scale/2 {
				continue
			}
		}
		m := j.around(r, body, kind, size)
		if m == nil {
			continue
		}
		// A bead in a narrow corner can run into itself or into the one of the next rod.
		if c, _ := m.SelfIntersections(); c > 0 || slices.ContainsFunc(j.rings, func(o *cadcore.PolyMesh) bool {
			return cadcore.BoxesOverlap(o.Bounds(), m.Bounds(), 0) && crosses(o, m)
		}) {
			continue
		}
		j.rings = append(j.rings, m)
		out.Merge(m)
		n++
	}
	if n == 0 {
		return nil
	}
	return []Joint{{A: rod, B: body, Kind: kind, Heads: n, Mesh: out, Like: like}}
}

func crosses(a, b *cadcore.PolyMesh) bool {
	n, _ := a.CrossingsWith(b)
	return n > 0
}

// around is one collar or bead of the given size round r, standing on body, or nil where the body does not go on all round it.
func (j *joiner) around(r *ring, body int, kind Kind, size float64) *cadcore.PolyMesh {
	tree := j.tree(body)
	// foot is how far under c the body begins under q.
	foot := func(q cadcore.Vec2) (float64, bool) {
		h := tree.Raycast(r.point(q, 0), r.d.Neg(), -.4*r.radius, 4*r.radius)
		if !h.Hit || h.Normal.Dot(r.d) < .2 {
			return 0, false
		}
		return -h.Dist, true
	}
	n := len(r.line)
	skin, edge := r.grown(.02*r.radius), r.grown(size)
	near, far := make([]float64, n), make([]float64, n)
	top, low := math.Inf(-1), math.Inf(1)
	for i := range n {
		var ok, ok2 bool
		near[i], ok = foot(skin[i])
		far[i], ok2 = foot(edge[i])
		if !ok || !ok2 || math.Abs(near[i]-far[i]) > 2.5*size {
			return nil
		}
		top, low = max(top, near[i], far[i]), min(low, near[i], far[i])
	}
	if top-low > 2*r.radius {
		return nil
	}
	m := cadcore.NewPolyMesh()
	row := func(at func(i int) cadcore.Vec3) []int {
		v := make([]int, n)
		for i := range n {
			v[i] = m.AddVert(at(i))
		}
		return v
	}
	band := func(a, b []int, smooth bool) {
		for i := range n {
			k := (i + 1) % n
			m.AddFace([]int{a[i], a[k], b[k], b[i]}, "", smooth)
		}
	}
	sink := .15 * size
	in := r.grown(-.05 * r.radius)
	if kind == Weld {
		// The toes of the bead on the body and on the rod, and its crown between, which rises and falls as the ripples of a weld.
		mid := r.grown(.66 * size)
		toe := row(func(i int) cadcore.Vec3 { return r.point(edge[i], far[i]-sink) })
		crown := row(func(i int) cadcore.Vec3 {
			w := .66 * size
			if n >= 12 && i%2 == 1 {
				w *= .78
			}
			return r.point(between(r.line[i], mid[i], w/(.66*size)), (near[i]+far[i])/2+w)
		})
		head := row(func(i int) cadcore.Vec3 { return r.point(in[i], near[i]+size) })
		band(toe, crown, true)
		band(crown, head, true)
		band(head, toe, false)
		return m
	}
	high := 1.5 * size
	if top+high > .5*r.radius+4*size {
		return nil
	}
	rim := r.grown(.72 * size)
	a := row(func(i int) cadcore.Vec3 { return r.point(edge[i], far[i]-sink) })
	b := row(func(i int) cadcore.Vec3 { return r.point(edge[i], top+.75*high) })
	c := row(func(i int) cadcore.Vec3 { return r.point(rim[i], top+high) })
	d := row(func(i int) cadcore.Vec3 { return r.point(in[i], top+high) })
	band(a, b, r.round)
	band(b, c, false)
	band(c, d, false)
	band(d, a, false)
	return m
}
