package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// This file places the new vertices about the vertices of bevelled edges, as Blender 5.2 places them. Every rule was found by bevelling random boxes, prisms, cones, spheres, inset boxes and open grids, their vertices moved about, in Blender through its Python API and comparing the vertices and faces; no Blender code was read.
//
// The bevelled edges about a vertex split the faces round it, taken in winding order (each entering the vertex by the edge the one before leaves it by), into groups, each from a bevelled edge ea to a bevelled edge eb. Every face of a group takes the group's one new vertex, which lies where the offset lines of ea and eb meet:
//
//   - in a group of one face, in that face, behind the vertex at a reflex corner;
//   - in a group of two faces, on the edge between them, at one distance for both, and so in a group of more faces that fold along one edge alone, unless its first or last face has a reflex corner there;
//   - in a group of more faces otherwise, halfway between the nearest points of the two lines, projected onto the face of the group it falls in, or left there where it falls in none, as over the gap of an open mesh.
//
// The two bevelled edges of a group with an edge to slide along may want it at different distances. Blender then changes the widths, keeping each bevel as parallel as it can: the widths solveWidths finds.
//
// A vertex at the end of one bevelled edge has one group, whose first and last faces slide along their other edges. The edges between them, if it has four edges or more, each get a vertex as far from the old one as the bevel is wide, and faces close the hole at the profile's end (endCap).

// Kinds of the point of a group of faces about a vertex.
const (
	groupMeet  = iota // the offsets meet inside the group's one face
	groupSlide        // the point slides along the edge to on
	groupFold         // the offsets meet over several faces
	groupEnd          // the group of the vertex at the end of one bevelled edge
)

// fanFace is a face about a vertex: its corner there, -1 for the gap of an open mesh, and the other ends of the edges it enters the vertex by and leaves it by.
type fanFace struct{ c, in, out int32 }

// bevelGroup is a group of faces about a vertex from its bevelled edge to ea to the one to eb.
type bevelGroup struct {
	faces  []fanFace
	ea, eb int32
	kind   int
	on     int32
	// folded says a groupFold's faces do not lie in one plane.
	folded bool
	// id is the group's vertex, and pts the vertices on the unbevelled edges of a groupEnd, in winding order.
	id  int32
	pts []int32
}

// first and last are the corners of the group's first and last faces at the vertex.
func (g *bevelGroup) first() int32 { return g.faces[0].c }
func (g *bevelGroup) last() int32  { return g.faces[len(g.faces)-1].c }

// bevelVertex is a vertex of bevelled edges: its groups in winding order, each starting at the edge the one before ends at.
type bevelVertex struct{ groups []*bevelGroup }

// lone says one bevelled edge ends at the vertex.
func (bv *bevelVertex) lone() bool { return bv.groups[0].kind == groupEnd }

// flatFold is the cosine of the angle between two faces' normals from which on Blender takes them for one plane.
const flatFold = 1 - 1e-4

func (b *beveller) unit(v, to int32) vec3 { return norm3(sub3(b.pos[to], b.pos[v])) }

func (b *beveller) bevelled(v, to int32) bool { _, ok := b.width[edgeKey(v, to)]; return ok }

// reflex says whether face f turns by more than half a circle about vertex v.
func (b *beveller) reflex(v int32, f fanFace) bool {
	return f.c >= 0 && dot3(cross3(b.unit(v, f.out), b.unit(v, f.in)), b.normals()[b.face[f.c]]) < -1e-6
}

// normals returns the faces' unit normals.
func (b *beveller) normals() []vec3 {
	if b.fn == nil {
		b.fn = faceNormals(b.m)
	}
	return b.fn
}

// groupVertex splits the faces about vertex v, whose corners are cs, into groups.
func (b *beveller) groupVertex(v int32, cs []int32) error {
	fn := b.normals()
	enter := make(map[int32]int32, len(cs))
	leave := make(map[int32]bool, len(cs))
	for _, c := range cs {
		in := b.vert(b.prev[c])
		if _, ok := enter[in]; ok {
			return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
		}
		enter[in], leave[b.vert(b.next[c])] = c, true
	}
	// The fan starts at a face that enters by a bevelled edge, an open one passing its gap on the way.
	var fan []fanFace
	start := slices.IndexFunc(cs, func(c int32) bool { return b.bevelled(v, b.vert(b.prev[c])) })
	c := cs[start]
	seen := 0
	for {
		f := fanFace{c, b.vert(b.prev[c]), b.vert(b.next[c])}
		fan = append(fan, f)
		seen++
		if f.out == fan[0].in {
			break
		}
		next, ok := enter[f.out]
		if !ok {
			// The gap runs to the one edge no face leaves the vertex by.
			gap := int32(-1)
			for _, d := range cs {
				if in := b.vert(b.prev[d]); !leave[in] {
					if gap >= 0 {
						return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
					}
					gap, next = in, d
				}
			}
			if gap < 0 {
				return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
			}
			fan = append(fan, fanFace{-1, f.out, gap})
		}
		c = next
		if seen >= len(cs) {
			return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
		}
	}
	if seen != len(cs) {
		return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
	}
	bv := &bevelVertex{}
	for _, f := range fan {
		if b.bevelled(v, f.in) {
			bv.groups = append(bv.groups, &bevelGroup{ea: f.in, on: -1, id: -1})
		}
		g := bv.groups[len(bv.groups)-1]
		g.faces = append(g.faces, f)
		g.eb = f.out
	}
	for _, g := range bv.groups {
		switch {
		case len(bv.groups) == 1:
			g.kind = groupEnd
		case len(g.faces) == 1:
			g.kind = groupMeet
		case len(g.faces) == 2:
			g.kind, g.on = groupSlide, g.faces[0].out
		default:
			g.kind = groupFold
			// Across the gap of an open mesh the widths may differ.
			if slices.ContainsFunc(g.faces, func(f fanFace) bool { return f.c < 0 }) {
				break
			}
			folds := 0
			last := fn[b.face[g.first()]]
			for _, f := range g.faces[1:] {
				n := fn[b.face[f.c]]
				if dot3(last, n) < flatFold {
					folds++
					g.on = f.in
				}
				last = n
			}
			g.folded = folds > 1
			if folds == 1 {
				g.kind = groupSlide
			}
		}
		// Across a reflex corner the edge between does not cross the offsets, and the point keeps to them.
		if g.kind == groupSlide && (b.reflex(v, g.faces[0]) || b.reflex(v, g.faces[len(g.faces)-1])) {
			g.kind, g.on, g.folded = groupFold, -1, true
		}
		if len(g.faces) > 2 && g.kind != groupEnd {
			sa, sb := b.groupSides(v, g)
			wa, _ := b.offset(sa.c, v)
			wb, _ := b.offset(sb.c, v)
			if (g.folded || g.kind == groupSlide) && math.Abs(wa-wb) > 1e-6*(1+wa) {
				return fmt.Errorf("bevel: bevelled edges of different widths at vertex %d with %d faces between them that do not lie in one plane are not evaluated", v, len(g.faces))
			}
			if b.opts.NoLoopSlide {
				return fmt.Errorf("bevel: without Loop Slide, the %d faces between two bevelled edges at vertex %d are not evaluated", len(g.faces), v)
			}
		}
		if g.kind == groupSlide {
			for _, e := range [2]int32{g.ea, g.eb} {
				if len3(cross3(b.unit(v, e), b.unit(v, g.on))) < 1e-6 {
					return fmt.Errorf("bevel: the edges at vertex %d run in line", v)
				}
			}
		}
	}
	b.about[v] = bv
	return nil
}

// sideWidth is a side of a bevelled edge at one of its ends: the corner its face runs along the edge from, and the end's vertex.
type sideWidth struct{ c, v int32 }

// groupSides returns the sides of a group's two bevelled edges in the group: ea's in its first face and eb's in its last.
func (b *beveller) groupSides(v int32, g *bevelGroup) (sideWidth, sideWidth) {
	return sideWidth{b.prev[g.first()], v}, sideWidth{g.last(), v}
}

// solveWidths narrows and widens the bevels where the two edges of a group that slides along an edge want it at different distances. The new widths are those least far from the old while each side of each bevel stays as wide at one end as at the other: they minimise the sum of the squares of what each width changes by and of five times what each side's two widths differ by. Widths given by side, as the Percent and Absolute types and the Mesh Bevel node give them, and a bevel without Loop Slide must agree.
func (b *beveller) solveWidths(vs []int32) error {
	// Every side's width is coef times an unknown, two sides sharing the unknown of a group that slides.
	type side struct {
		unknown int
		coef    float64
	}
	sides := map[sideWidth]side{}
	var order []sideWidth
	add := func(s sideWidth, u int, k float64) {
		sides[s] = side{u, k}
		order = append(order, s)
	}
	unknowns := 0
	agree := true
	for _, v := range vs {
		for _, g := range b.about[v].groups {
			sa, sb := b.groupSides(v, g)
			if g.kind != groupSlide {
				add(sa, unknowns, 1)
				add(sb, unknowns+1, 1)
				unknowns += 2
				continue
			}
			u := b.unit(v, g.on)
			ka, kb := len3(cross3(b.unit(v, g.ea), u)), len3(cross3(b.unit(v, g.eb), u))
			add(sa, unknowns, ka)
			add(sb, unknowns, kb)
			unknowns++
			wa, _ := b.offset(sa.c, v)
			wb, _ := b.offset(sb.c, v)
			if da, db := wa/ka, wb/kb; math.Abs(da-db) > 1e-6*(1+da) {
				if b.opts.Sides != nil || b.opts.NoLoopSlide {
					return fmt.Errorf("bevel: vertex %d joins bevelled edges whose widths slide it to different places along one edge, which is not evaluated for widths by side or without Loop Slide", v)
				}
				agree = false
			}
		}
	}
	if agree {
		return nil
	}
	const stiff = 25
	type term struct {
		at int
		k  float64
	}
	rows := make([][]term, unknowns)
	diag, rhs := make([]float64, unknowns), make([]float64, unknowns)
	for _, s := range order {
		a := sides[s]
		w, _ := b.offset(s.c, s.v)
		diag[a.unknown] += a.coef * a.coef
		rhs[a.unknown] += a.coef * w
		// The same side at the edge's other end.
		other := b.vert(s.c)
		if other == s.v {
			other = b.vert(b.next[s.c])
		}
		o, ok := sides[sideWidth{s.c, other}]
		if !ok {
			return fmt.Errorf("bevel: the faces about vertex %d do not close around it", other)
		}
		diag[a.unknown] += stiff * a.coef * a.coef
		rows[a.unknown] = append(rows[a.unknown], term{o.unknown, -stiff * a.coef * o.coef})
	}
	mul := func(x []float64) []float64 {
		out := make([]float64, unknowns)
		for i, r := range rows {
			out[i] = diag[i] * x[i]
			for _, t := range r {
				out[i] += t.k * x[t.at]
			}
		}
		return out
	}
	x := conjugateGradient(mul, diag, rhs)
	for _, s := range order {
		a := sides[s]
		b.setOffset(s.c, s.v, a.coef*x[a.unknown])
	}
	if b.opts.MiterInner != BevelMiterSharp || b.opts.MiterOuter != BevelMiterSharp {
		return errors.New("bevel: miters where edges of different widths slide a vertex to different places are not evaluated")
	}
	return nil
}

// conjugateGradient solves mul(x) = rhs for a symmetric positive definite mul with the diagonal diag.
func conjugateGradient(mul func([]float64) []float64, diag, rhs []float64) []float64 {
	n := len(rhs)
	x, r, p := make([]float64, n), slices.Clone(rhs), make([]float64, n)
	dot := func(a, b []float64) float64 {
		s := 0.0
		for i := range a {
			s += a[i] * b[i]
		}
		return s
	}
	z := make([]float64, n)
	last := 0.0
	stop := 1e-28 * dot(rhs, rhs)
	for i := range 4*n + 1000 {
		if dot(r, r) <= stop {
			break
		}
		for j := range z {
			z[j] = r[j] / diag[j]
		}
		rz := dot(r, z)
		beta := 0.0
		if i > 0 {
			beta = rz / last
		}
		last = rz
		for j := range p {
			p[j] = z[j] + beta*p[j]
		}
		q := mul(p)
		alpha := rz / dot(p, q)
		for j := range x {
			x[j] += alpha * p[j]
			r[j] -= alpha * q[j]
		}
	}
	return x
}

// nearlyInLine is the cosine of the angle between two edges, 170 degrees, past which bevels of different widths meet where kiln does not reproduce.
const nearlyInLine = -0.9848078

// placeGroups makes the new vertices of vertex v.
func (b *beveller) placeGroups(v int32) error {
	bv := b.about[v]
	o := b.pos[v]
	for _, g := range bv.groups {
		sa, sb := b.groupSides(v, g)
		wa, _ := b.offset(sa.c, v)
		wb, _ := b.offset(sb.c, v)
		// Widths that were equal may have been narrowed apart.
		if (g.kind == groupMeet || g.kind == groupFold) && dot3(b.unit(v, g.ea), b.unit(v, g.eb)) < nearlyInLine && math.Abs(wa-wb) > 1e-4*max(wa, wb) {
			return fmt.Errorf("bevel: at vertex %d two bevelled edges nearly in line are narrowed to different widths, which is not evaluated", v)
		}
		var off vec3
		switch g.kind {
		case groupEnd:
			if err := b.placeEnd(v, g, wa, wb); err != nil {
				return err
			}
			continue
		case groupSlide:
			ka := len3(cross3(b.unit(v, g.ea), b.unit(v, g.on)))
			off = scale3(b.unit(v, g.on), wa/ka)
		case groupMeet:
			var err error
			if off, err = b.meetOffset(v, g, wa, wb); err != nil {
				return err
			}
		case groupFold:
			var err error
			if off, err = b.foldOffset(v, g, wa, wb); err != nil {
				return err
			}
		}
		g.id = b.add(add3(o, off), v)
		for _, f := range g.faces {
			if f.c >= 0 {
				b.at[f.c] = g.id
			}
		}
		if g.kind == groupMeet {
			b.meet[g.id] = true
		}
		if g.kind == groupSlide {
			b.slide[[2]int32{v, g.on}] = g.id
		}
	}
	nb := len(bv.groups)
	if nb < 3 {
		return nil
	}
	// The corner of each profile about the vertex is the point of its edge nearest the line through the profile's ends, but where the three lie in line.
	for i, g := range bv.groups {
		h := bv.groups[(i+1)%nb]
		p, q := b.position(g.id), b.position(h.id)
		u := b.unit(v, g.eb)
		m := nearestOnLine(o, u, p, norm3(sub3(q, p)))
		x, y := sub3(p, m), sub3(q, m)
		if len3(x) < 1e-9 || len3(y) < 1e-9 || dot3(norm3(x), norm3(y)) < -math.Cos(profileFlat*math.Pi/180) {
			m = o
			if g.kind == groupMeet && h.kind == groupMeet {
				m = nearestOnLine(q, b.unit(v, h.eb), p, b.unit(v, g.ea))
			}
		}
		b.mids[[2]int32{v, g.eb}] = m
	}
	return nil
}

// nearestOnLine is the point of the line through p along the unit vector d nearest the line through q along the unit vector e, p where they are parallel.
func nearestOnLine(p, d, q, e vec3) vec3 {
	c := dot3(d, e)
	if 1-c*c < 1e-9 {
		return p
	}
	w := sub3(q, p)
	return add3(p, scale3(d, (dot3(w, d)-c*dot3(w, e))/(1-c*c)))
}

// betweenLines is the point halfway between the nearest points of the line through p along d and the line through q along e, both unit vectors, and halfway between p and q where they are parallel.
func betweenLines(p, d, q, e vec3) vec3 {
	return scale3(add3(nearestOnLine(p, d, q, e), nearestOnLine(q, e, p, d)), 0.5)
}

// meetOffset is where the offsets wa of ea and wb of eb meet in group g's one face, from vertex v.
func (b *beveller) meetOffset(v int32, g *bevelGroup, wa, wb float64) (vec3, error) {
	a, d := b.unit(v, g.ea), b.unit(v, g.eb)
	n := b.normals()[b.face[g.first()]]
	cos := dot3(a, d)
	sin := len3(cross3(a, d))
	if cos < -0.986 {
		// Near a straight line the offsets are taken in the face's plane, and in line they are one.
		if math.Atan2(sin, cos) > 178*math.Pi/180 {
			if math.Abs(wa-wb) > 1e-6*(1+wa) {
				return vec3{}, fmt.Errorf("bevel: bevelled edges of different widths in line at vertex %d are not evaluated", v)
			}
			return scale3(cross3(n, norm3(sub3(a, d))), -(wa+wb)/2), nil
		}
		return betweenLines(scale3(norm3(cross3(n, a)), -wa), a, scale3(norm3(cross3(n, d)), wb), d), nil
	}
	if sin < 1e-9 {
		return vec3{}, fmt.Errorf("bevel: the edges at vertex %d run in line", v)
	}
	if dot3(cross3(a, d), n) > 0 {
		sin = -sin
	}
	return add3(scale3(a, wb/sin), scale3(d, wa/sin)), nil
}

// foldOffset is where the offsets wa of ea and wb of eb meet over the faces of group g, from vertex v.
func (b *beveller) foldOffset(v int32, g *bevelGroup, wa, wb float64) (vec3, error) {
	a, d := b.unit(v, g.ea), b.unit(v, g.eb)
	type plane struct {
		n, corner vec3
		in, out   vec3
		reflex    bool
	}
	var ps []plane
	for _, f := range g.faces {
		if f.c < 0 {
			continue
		}
		p := plane{n: b.normals()[b.face[f.c]], in: b.unit(v, f.in), out: b.unit(v, f.out), reflex: b.reflex(v, f)}
		// The offsets lie in the plane of the corner's two edges.
		p.corner = p.n
		if c := cross3(p.out, p.in); len3(c) >= 1e-4 {
			if p.corner = norm3(c); dot3(c, p.n) < 0 {
				p.corner = scale3(p.corner, -1)
			}
		}
		ps = append(ps, p)
	}
	off := func(p plane, along vec3, w float64) vec3 {
		return scale3(norm3(cross3(p.corner, along)), w)
	}
	last := len(ps) - 1
	m := betweenLines(off(ps[0], a, -wa), a, off(ps[last], d, wb), d)
	var flats []vec3
	for i := range last {
		if dot3(ps[i].n, ps[i+1].n) >= flatFold {
			flats = append(flats, ps[i].n)
		}
	}
	// holds says whether the point falls in face p, within slack degrees past the edge it enters the vertex by, where, and how many degrees from the nearer of the corner's edges.
	holds := func(p plane, slack float64) (vec3, float64, bool) {
		q := sub3(m, scale3(p.n, dot3(m, p.n)))
		turn := func(x, y vec3) float64 { return math.Atan2(dot3(cross3(x, y), p.n), dot3(x, y)) * 180 / math.Pi }
		x, y := turn(p.out, q), turn(q, p.in)
		outside, margin := x < 0 || y < -slack, min(math.Abs(x), math.Abs(y))
		if p.reflex {
			margin = 180
			outside = turn(p.in, q) > slack && turn(q, p.out) > 0
		}
		if len3(q) > 1e-7 && outside {
			return q, margin, false
		}
		return q, margin, !slices.ContainsFunc(flats, func(n vec3) bool { return dot3(n, p.n) >= math.Cos(10*math.Pi/180) })
	}
	for _, slack := range [2]float64{0, 2} {
		for i := last; i >= 0; i-- {
			q, near, ok := holds(ps[i], slack)
			if !ok {
				continue
			}
			// Two faces may hold the point, one of them at its very edge.
			for _, p := range ps {
				if x, d, also := holds(p, 2); also && min(near, d) < 2 && len3(sub3(x, q)) > 0.02*max(wa, wb) {
					return vec3{}, fmt.Errorf("bevel: at vertex %d two faces have an equal claim to the point between two bevelled edges, which is not evaluated", v)
				}
			}
			return q, nil
		}
	}
	return m, nil
}

// middleWidth is how far from vertex v the end of the bevelled edge to vertex to lies along the edges that do not border its faces: the width asked for there, the mean of its two sides', and √2 times that with a profile shape below 0.25, one that curves inwards, or a custom profile.
func (b *beveller) middleWidth(v, to int32) float64 {
	e := b.width[edgeKey(v, to)]
	w := (e.asked[2] + e.asked[3]) / 2
	if v == e.start {
		w = (e.asked[0] + e.asked[1]) / 2
	}
	if b.opts.Custom != nil || b.opts.Shape < 0.25 {
		w *= math.Sqrt2
	}
	return w
}

// placeEnd makes the vertices of vertex v at the end of one bevelled edge, wa wide in the first face of its group g and wb in the last: one on each edge that is not bevelled, or where there is but one such edge one beside the bevelled edge in each face and one on it.
func (b *beveller) placeEnd(v int32, g *bevelGroup, wa, wb float64) error {
	o := b.pos[v]
	u := b.unit(v, g.ea)
	last := len(g.faces) - 1
	if last == 0 {
		return fmt.Errorf("bevel: vertex %d has one bevelled edge alone", v)
	}
	if last == 1 {
		fn := b.normals()
		in := func(c int32, w float64) int32 {
			return b.add(add3(o, scale3(norm3(cross3(u, fn[b.face[c]])), w)), v)
		}
		x := b.add(add3(o, scale3(b.unit(v, g.faces[0].out), wa)), v)
		g.pts = []int32{in(g.first(), wa), x, in(g.last(), -wb)}
		b.at[g.first()], b.at[g.last()] = g.pts[0], g.pts[2]
		b.chains[g.first()], b.chains[g.last()] = g.pts[:2], g.pts[1:]
		b.slide[[2]int32{v, g.faces[0].out}] = x
		return nil
	}
	for i, f := range g.faces[:last] {
		e := b.unit(v, f.out)
		d := b.middleWidth(v, g.ea)
		if i == 0 || i == last-1 {
			if d = wa; i > 0 {
				d = wb
			}
			sin := len3(cross3(u, e))
			if sin < 1e-6 {
				return fmt.Errorf("bevel: the edges at vertex %d run in line", v)
			}
			if dot3(u, e) < nearlyInLine && math.Abs(wa-wb) > 0.01*max(wa, wb) {
				return fmt.Errorf("bevel: the bevel that ends at vertex %d is narrowed to different widths and nearly in line with an edge there that is not bevelled, which is not evaluated", v)
			}
			d /= sin
			if b.reflex(v, f) && i == 0 || i == last-1 && b.reflex(v, g.faces[last]) {
				d = 0
				// Whether Blender spaces the profile from the vertex itself evenly or as an arc hangs on its rounding where the edge it runs to is not square to the bevel.
				if to := b.unit(v, g.faces[last-1-i].out); last == 2 && b.opts.Segments > 1 && math.Abs(dot3(u, to)) > 1e-5 {
					return fmt.Errorf("bevel: a bevel that ends at vertex %d beside a face that turns back there is not evaluated in %d segments", v, b.opts.Segments)
				}
			}
		}
		id := b.add(add3(o, scale3(e, d)), v)
		b.slide[[2]int32{v, f.out}] = id
		g.pts = append(g.pts, id)
	}
	b.at[g.first()], b.at[g.last()] = g.pts[0], g.pts[last-1]
	if last > 2 {
		for i, f := range g.faces[1:last] {
			if f.c >= 0 {
				b.chains[f.c] = []int32{g.pts[i], g.pts[i+1]}
			}
		}
	}
	return nil
}
