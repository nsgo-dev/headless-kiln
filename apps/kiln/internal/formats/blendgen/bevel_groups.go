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
//   - in a group of one face, or of faces in one plane, in that face, behind the vertex at a reflex corner;
//   - in a group of two faces, on the edge between them, at one distance for both, and so in a group of more faces that fold along one edge alone, unless the edge does not lie between the bevelled ones, seen along the vertex's normal, or runs within 5.7 degrees of a line with one of them; where it runs on from one of them along an axis of the mesh, it lies on that edge as far out as the other's offset;
//   - in a group of more faces otherwise, halfway between the nearest points of the two lines, projected onto the face of the group it falls in, or left there where it falls in none, as over the gap of an open mesh, or where the two edges are in line.
//
// The two bevelled edges of a group with an edge to slide along may want it at different distances. Blender then changes the widths, keeping each bevel as parallel as it can: the widths solveWidths finds.
//
// A vertex at the end of one bevelled edge has one group, whose first and last faces slide along their other edges. The edges between them, if it has four edges or more, each get a vertex as far from the old one as the bevel is wide, none going past the end of its edge, and faces close the hole at the profile's end (endCap).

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
	// folded says a groupFold's faces do not lie in one plane, and flat that they do, with no gap between them.
	folded, flat bool
	// runsOn says the edge a groupSlide slides along runs on from one of the group's bevelled edges in line (runOn).
	runsOn bool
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

// sheet is the length of the mean normal of the faces about a vertex below which they cancel as the two sides of a thin sheet's rim do, so that the vertex has no outside: where edges are not bevelled between two that are, Blender then put the points elsewhere at 75 of 730 random corners, the longest of them 0.0289, and at 2 of 26000 others.
const sheet = 0.03

// cornerNormal is the mean of the normals of the faces of corners cs at vertex v, each as heavy as its angle there, and its length before it is made a unit vector.
func (b *beveller) cornerNormal(v int32, cs []int32) (vec3, float64) {
	var sum vec3
	round := 0.0
	for _, c := range cs {
		cos := dot3(b.unit(v, b.vert(b.prev[c])), b.unit(v, b.vert(b.next[c])))
		angle := math.Acos(max(-1, min(1, cos)))
		sum = add3(sum, scale3(b.normals()[b.face[c]], angle))
		round += angle
	}
	return norm3(sum), len3(sum) / round
}

// slideNear is the sine of the angle from a line with one of its bevelled edges below which the edge a group folds along does not have the point slide along it: it did at 5.740 degrees and more and not at 5.708 and less. Below slideLine either happened, by the rounding of the vertices.
const slideNear, slideLine = 0.1, 1e-4

// between says whether, seen along the normal n of vertex v, the edge group g slides along turns by less than half a circle from the bevelled edge before it and to the one after. Of 3582 such groups of random corners Blender slid the point along the edge in 3202, 4 of which this denies, and kept it to the offsets in the other 380.
func (b *beveller) between(v int32, n vec3, g *bevelGroup) bool {
	on := b.unit(v, g.on)
	return dot3(cross3(on, b.unit(v, g.ea)), n) > 0 && dot3(cross3(b.unit(v, g.eb), on), n) > 0
}

// runOn says whether the edge from vertex v to vertex y runs on from the one to x along an axis of the mesh. Blender then has a point that slides along it take the offset of the group's other bevelled edge alone, in groups of two and three faces, as on 330 boxes cut into grids; in groups of four it did in some alone, and in any other direction its rounding decides. In more than one segment the profiles from that point have corners of their own by a rule not found, and miters there were not looked at.
func (b *beveller) runOn(v, x, y int32) bool {
	if o := b.opts; o.Segments > 1 || o.Sides != nil || o.NoLoopSlide || o.Custom != nil || o.MiterInner != BevelMiterSharp || o.MiterOuter != BevelMiterSharp {
		return false
	}
	p, q := sub3(b.pos[x], b.pos[v]), sub3(b.pos[y], b.pos[v])
	axis := -1
	for a := range 3 {
		if p[a] == 0 && q[a] == 0 {
			continue
		}
		if axis >= 0 {
			return false
		}
		axis = a
	}
	return axis >= 0 && p[axis]*q[axis] < 0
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
	normal, length := b.cornerNormal(v, cs)
	for _, f := range fan {
		if b.bevelled(v, f.in) {
			bv.groups = append(bv.groups, &bevelGroup{ea: f.in, on: -1, id: -1})
		}
		g := bv.groups[len(bv.groups)-1]
		g.faces = append(g.faces, f)
		g.eb = f.out
	}
	if len(bv.groups) > 1 && length < sheet && slices.ContainsFunc(bv.groups, func(g *bevelGroup) bool { return len(g.faces) > 1 }) {
		return fmt.Errorf("bevel: the faces at vertex %d lie back to back, two sides of a sheet, with edges that are not bevelled between them, which is not evaluated", v)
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
			g.folded, g.flat = folds > 1, folds == 0
			if folds == 1 {
				g.kind = groupSlide
			}
		}
		g.runsOn = g.kind == groupSlide && len(g.faces) <= 3 && (b.runOn(v, g.ea, g.on) || b.runOn(v, g.eb, g.on))
		// Where a face runs straight on through the vertex between a bevelled edge and one that is not, rounding decides how its corner turns, unless the group lies in one plane.
		if (g.kind == groupSlide || g.kind == groupFold) && !g.flat {
			for _, e := range [2][2]int32{{g.ea, g.faces[0].out}, {g.eb, g.faces[len(g.faces)-1].in}} {
				if len3(cross3(b.unit(v, e[0]), b.unit(v, e[1]))) < slideLine && !(g.runsOn && e[1] == g.on) {
					return fmt.Errorf("bevel: the edges at vertex %d run in line", v)
				}
			}
		}
		// The point keeps to the offsets where the edge between runs nearly in line with one of the two or does not lie between them seen along the vertex's normal, as at most reflex corners; where it does lie between them the point slides along it even beside a face that is reflex there, as each of three such corners showed.
		if g.kind == groupSlide && !g.runsOn {
			on := b.unit(v, g.on)
			near := min(len3(cross3(b.unit(v, g.ea), on)), len3(cross3(b.unit(v, g.eb), on)))
			if near < slideLine && !b.reflex(v, g.faces[0]) && !b.reflex(v, g.faces[len(g.faces)-1]) {
				return fmt.Errorf("bevel: the edges at vertex %d run in line", v)
			}
			if near < slideNear || !b.between(v, normal, g) {
				g.kind, g.on, g.folded = groupFold, -1, true
			}
		}
		if len(g.faces) > 2 && g.kind != groupEnd && b.opts.NoLoopSlide {
			return fmt.Errorf("bevel: without Loop Slide, the %d faces between two bevelled edges at vertex %d are not evaluated", len(g.faces), v)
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
			if g.kind != groupSlide || g.runsOn {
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

// nearlyInLine is the cosine of the angle between two edges, 170 degrees, past which Blender takes them for nearly in line: a point at 170.38 degrees followed that rule (meetOffset).
const nearlyInLine = -0.9848078

// placeGroups makes the new vertices of vertex v.
func (b *beveller) placeGroups(v int32) error {
	bv := b.about[v]
	o := b.pos[v]
	for _, g := range bv.groups {
		sa, sb := b.groupSides(v, g)
		wa, _ := b.offset(sa.c, v)
		wb, _ := b.offset(sb.c, v)
		var off vec3
		switch g.kind {
		case groupEnd:
			if err := b.placeEnd(v, g, wa, wb); err != nil {
				return err
			}
			continue
		case groupSlide:
			w, k := wa, len3(cross3(b.unit(v, g.ea), b.unit(v, g.on)))
			if g.runsOn && k < slideLine {
				w, k = wb, len3(cross3(b.unit(v, g.eb), b.unit(v, g.on)))
			}
			off = scale3(b.unit(v, g.on), w/k)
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
	// The corner of each profile about the vertex is the point of its edge nearest the line through the profile's ends. Where the three lie within profileFlat of a line and the offsets meet in the faces either side, it is where the profile's sides, parallel to the bevelled edges either side, would meet, or where those edges lie within profileFlat of a line too, none, and the profile is straight.
	for i, g := range bv.groups {
		h := bv.groups[(i+1)%nb]
		p, q := b.position(g.id), b.position(h.id)
		u := b.unit(v, g.eb)
		m := nearestOnLine(o, u, p, norm3(sub3(q, p)))
		if b.opts.Segments > 1 && g.kind == groupMeet && h.kind == groupMeet && math.Abs(dot3(u, norm3(sub3(q, p)))) > 1-1e-6 {
			return fmt.Errorf("bevel: at vertex %d the faces either side of a bevelled edge are folded back onto each other, which is not evaluated in %d segments", v, b.opts.Segments)
		}
		x, y := sub3(p, m), sub3(q, m)
		if len3(x) < 1e-9 || len3(y) < 1e-9 || math.Abs(dot3(norm3(x), norm3(y))) > math.Cos(profileFlat*math.Pi/180) {
			m = o
			if g.kind == groupMeet && h.kind == groupMeet {
				if a, d := b.unit(v, h.eb), b.unit(v, g.ea); math.Abs(dot3(a, d)) > math.Cos(profileFlat*math.Pi/180) {
					m = p
				} else {
					m = nearestOnLine(q, a, p, d)
				}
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

// meetOffset is where the offsets wa of ea and wb of eb meet in group g's one face, or in the plane its faces lie in, from vertex v.
func (b *beveller) meetOffset(v int32, g *bevelGroup, wa, wb float64) (vec3, error) {
	a, d := b.unit(v, g.ea), b.unit(v, g.eb)
	n := b.normals()[b.face[g.last()]]
	cos := dot3(a, d)
	sin := len3(cross3(a, d))
	if cos < nearlyInLine {
		// Near a straight line the offsets are taken in the face's plane, where the edges need not lie in it, and the point is that of eb's offset nearest ea's. Within 2 degrees of a line it is square to the line through the edges' far ends instead, as far off as the offsets would meet at.
		if math.Atan2(sin, cos) > 178*math.Pi/180 {
			if math.Abs(wa-wb) > 1e-6*(1+wa) {
				return vec3{}, fmt.Errorf("bevel: bevelled edges of different widths in line at vertex %d are not evaluated", v)
			}
			return b.squareOffset(v, g, n, (wa+wb)/2), nil
		}
		return nearestOnLine(scale3(norm3(cross3(n, d)), wb), d, scale3(norm3(cross3(n, a)), -wa), a), nil
	}
	if sin < 1e-9 {
		return vec3{}, fmt.Errorf("bevel: the edges at vertex %d run in line", v)
	}
	if dot3(cross3(a, d), n) > 0 {
		sin = -sin
	}
	return add3(scale3(a, wb/sin), scale3(d, wa/sin)), nil
}

// squareOffset is the point w wide of the bevelled edges of group g, within 2 degrees of a line, square to the line through their far ends and to n, as far off as offsets w wide would meet at.
func (b *beveller) squareOffset(v int32, g *bevelGroup, n vec3, w float64) vec3 {
	half := math.Sqrt((1 - dot3(b.unit(v, g.ea), b.unit(v, g.eb))) / 2)
	return scale3(norm3(cross3(n, sub3(b.pos[g.ea], b.pos[g.eb]))), -w/half)
}

// foldOffset is where the offsets wa of ea and wb of eb meet over the faces of group g, from vertex v.
func (b *beveller) foldOffset(v int32, g *bevelGroup, wa, wb float64) (vec3, error) {
	if g.flat {
		return b.meetOffset(v, g, wa, wb)
	}
	a, d := b.unit(v, g.ea), b.unit(v, g.eb)
	type plane struct {
		n, corner vec3
		in, out   vec3
		reflex    bool
	}
	var ps []plane
	var mean vec3
	for _, f := range g.faces {
		if f.c < 0 {
			continue
		}
		mean = add3(mean, b.normals()[b.face[f.c]])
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
	// Within 2 degrees of a line the point is square to the faces' mean normal, whichever face it lies over.
	if dot3(a, d) < -math.Cos(2*math.Pi/180) {
		if math.Abs(wa-wb) > 1e-6*(1+wa) {
			return vec3{}, fmt.Errorf("bevel: bevelled edges of different widths in line at vertex %d are not evaluated", v)
		}
		return b.squareOffset(v, g, norm3(mean), (wa+wb)/2), nil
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
	// Blender takes the last face that holds the point: seen from the edge the face leaves the vertex by, the point projected onto the face lies no further round than the edge it enters by, give or take 2 degrees, in space where the face is not flat. It passes over faces within 10 degrees of a plane two of the group's faces share. So in 3598 of 3598 groups of random corners. Where the point lies at the very end of a face its choice is one of rounding, which matters where the next would put it elsewhere.
	const past, rounding = 2, 1e-3
	round := func(x, y vec3, back bool) float64 {
		a := math.Atan2(len3(cross3(x, y)), dot3(x, y)) * 180 / math.Pi
		if back {
			return 360 - a
		}
		return a
	}
	var at []vec3
	held := false
	for i := last; i >= 0 && !held; i-- {
		p := ps[i]
		if slices.ContainsFunc(flats, func(n vec3) bool { return math.Abs(dot3(n, p.n)) >= math.Cos(10*math.Pi/180) }) {
			continue
		}
		q := sub3(m, scale3(p.n, dot3(m, p.n)))
		if len3(q) <= 1e-7 {
			at, held = append(at, q), true
			break
		}
		to, end := round(p.out, q, dot3(cross3(p.out, q), p.n) < 0), round(p.out, p.in, p.reflex)+past
		if to <= end+rounding || to >= 360-rounding {
			at = append(at, q)
			held = to >= rounding && to <= end-rounding
		}
	}
	if !held {
		at = append(at, m)
	}
	for _, q := range at[1:] {
		if len3(sub3(q, at[0])) > 1e-6 {
			return vec3{}, fmt.Errorf("bevel: at vertex %d the point between two bevelled edges lies at the very edge of a face, and which face Blender takes it to is not evaluated", v)
		}
	}
	return at[0], nil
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

// shortOf is how far short of an edge's far end a vertex stops that a bevel as wide as the edge is long moves along it, where the edge is not beside the bevelled one.
const shortOf = 5e-5

// placeEnd makes the vertices of vertex v at the end of one bevelled edge, wa wide in the first face of its group g and wb in the last: one on each edge that is not bevelled, or where there is but one such edge one beside the bevelled edge in each face and one on it. None goes past its edge's far end.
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
		d := wa
		if l := len3(sub3(b.pos[g.faces[0].out], o)); d > l {
			d = l - shortOf
		}
		x := b.add(add3(o, scale3(b.unit(v, g.faces[0].out), d)), v)
		g.pts = []int32{in(g.first(), wa), x, in(g.last(), -wb)}
		b.at[g.first()], b.at[g.last()] = g.pts[0], g.pts[2]
		b.chains[g.first()], b.chains[g.last()] = g.pts[:2], g.pts[1:]
		b.slide[[2]int32{v, g.faces[0].out}] = x
		return nil
	}
	// Beside the bevelled edge, one within 2 degrees of a line with it has its vertex square to the two, as where two bevelled edges are in line, and one within 2 degrees of running along it as far along as the bevel is wide: on the bevelled edge in the first face, on the edge itself in the last.
	straight := math.Cos(profileFlat * math.Pi / 180)
	for i, f := range g.faces[:last] {
		e := b.unit(v, f.out)
		l := len3(sub3(b.pos[f.out], o))
		d := b.middleWidth(v, g.ea)
		if d > l {
			d = l - shortOf
		}
		if i == 0 || i == last-1 {
			if d = wa; i > 0 {
				d = wb
			}
			sin := len3(cross3(u, e))
			if cos := dot3(u, e); math.Abs(cos) > straight {
				if cos > 0 && b.opts.Segments > 1 {
					return fmt.Errorf("bevel: a bevel that ends at vertex %d beside an edge that runs along it is not evaluated in %d segments", v, b.opts.Segments)
				}
				off := scale3(u, d)
				if cos < 0 {
					side, c := &bevelGroup{ea: g.ea, eb: f.out}, g.first()
					if i > 0 {
						side, c = &bevelGroup{ea: f.out, eb: g.eb}, g.last()
					}
					off = b.squareOffset(v, side, b.normals()[b.face[c]], d)
				} else if i > 0 {
					off = scale3(e, d)
				}
				id := b.add(add3(o, off), v)
				b.slide[[2]int32{v, f.out}] = id
				g.pts = append(g.pts, id)
				continue
			}
			if dot3(u, e) < nearlyInLine && math.Abs(wa-wb) > 0.01*max(wa, wb) {
				return fmt.Errorf("bevel: the bevel that ends at vertex %d is narrowed to different widths and nearly in line with an edge there that is not bevelled, which is not evaluated", v)
			}
			d = min(d/sin, l)
			if b.reflex(v, f) && i == 0 || i == last-1 && b.reflex(v, g.faces[last]) {
				d = 0
				// Whether Blender spaces the profile from the vertex itself evenly or as an arc hangs on its rounding where the edge it runs to is not square to the bevel.
				if to := b.unit(v, g.faces[last-1-i].out); last >= 2 && b.opts.Segments > 1 && math.Abs(dot3(u, to)) > 1e-5 {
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
