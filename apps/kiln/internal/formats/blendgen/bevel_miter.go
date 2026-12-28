package blendgen

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
)

// This file evaluates the Bevel modifier's miters, Blender 5.2's Outer Miter (Sharp, Patch or Arc), Inner Miter (Sharp or Arc) and Spread, as Blender's evaluated meshes show them: every rule was found by beveling prisms, sheared corners, frustums and open fans of three to six edges in Blender through its Python API, varying widths, angles, spreads, profiles and the order of the mesh's elements, and comparing the vertices and faces; no Blender code was read.
//
// About a vertex where two or more bevelled edges meet, the bevelled edges split the faces into groups, each running in winding order (each face entering the vertex by the edge the one before leaves it by) from a bevelled edge ea to a bevelled edge eb, over one face, or two with an edge that is not bevelled between them. Each group has a point, where the offsets of ea and eb meet in its face or where they cross the edge between its two faces, and the angle from ea to eb about the group is its miter's kind: reflex when ea x eb points along the normal of the group's last face, so that an inner miter's angle is under 180 degrees and an outer one's over (within miterFlat of a line is neither, and ea x eb exactly across the normal counts as not reflex). A miter replaces the group's point by a chain of points; the ring of every group's chain and the profiles across the bevelled edges between the groups then bounds the vertex's patch.

// Bevel miter settings, as BevelModifierData's miter_outer and miter_inner store them.
const (
	BevelMiterSharp = 0
	BevelMiterPatch = 1
	BevelMiterArc   = 2
)

// Kinds of a miter group's angle.
const (
	mitreStraight = iota
	mitreInner
	mitreOuter
)

// mitreGroup is a group of faces about a vertex between two bevelled edges.
type mitreGroup struct {
	// corners are the group's face corners at the vertex in winding order, one or two; ea and eb the other ends of its first and last bevelled edge.
	corners []int32
	ea, eb  int32
	kind    int
	// pts are the group's points from its ea side to its eb side; arc says pts[0] and pts[1] are joined by the profile whose corner is arcCorner, and straight that the runs pts[0]-pts[1] and pts[1]-pts[2] are straight lines.
	pts       []int32
	arc       bool
	arcCorner vec3
	straight  bool
	// chain holds every point along the group's runs, from its ea side; split is the index of the point of chain on the edge between the faces of a group of two.
	chain []int32
	split int
}

// mitreVertex is a vertex whose miters add points.
type mitreVertex struct {
	groups []*mitreGroup
}

// groupFace is the face of b.m the i-th point of group g lies in: a group of two faces' first face for its points before the edge between them, its last for the rest.
func (b *beveller) groupFace(g *mitreGroup, i int) int32 {
	if len(g.corners) == 2 && i > 0 && (i == len(g.pts)-1 || !g.straight) {
		return b.face[g.corners[1]]
	}
	return b.face[g.corners[0]]
}

// ringFace is the face the i-th point of the k-th group about a mitred vertex takes its values from in the patch that closes it: the face it lies in (groupFace), except the last point of a group that has more than one, an Arc's or Patch's end or a straight group's on its second edge, which takes the face across that edge, the next group's, as Blender's patches of one, two and four segments do on boxes, L-shaped and star prisms.
func (b *beveller) ringFace(mv *mitreVertex, k, i int) int32 {
	g := mv.groups[k]
	if len(g.pts) > 1 && i == len(g.pts)-1 {
		return b.face[mv.groups[(k+1)%len(mv.groups)].corners[0]]
	}
	return b.groupFace(g, i)
}

// chainOf returns the points face corner c is replaced by, in the face's winding order.
func (b *beveller) chainOf(c int32) []int32 {
	if ch, ok := b.chains[c]; ok {
		return ch
	}
	return []int32{b.at[c]}
}

// firstOf is the point of face corner c on the edge its face comes to the vertex by, and lastOf the one on the edge it leaves the vertex by.
func (b *beveller) firstOf(c int32) int32 { return b.chainOf(c)[0] }
func (b *beveller) lastOf(c int32) int32 {
	ch := b.chainOf(c)
	return ch[len(ch)-1]
}

// setPos moves new vertex id to p.
func (b *beveller) setPos(id int32, p vec3) { b.newPos[int(id)-len(b.keep)] = p }

// mitreAll applies the miters at every vertex where two or more bevelled edges meet, its corners vcorners[v].
func (b *beveller) mitreAll(vcorners [][]int32) error {
	o := b.opts
	if o.VertexSlides != nil || o.MiterInner == BevelMiterSharp && o.MiterOuter == BevelMiterSharp {
		return nil
	}
	fn := b.normals()
	for v, cs := range vcorners {
		if len(cs) == 0 {
			continue
		}
		if err := b.mitre(int32(v), cs, fn); err != nil {
			return err
		}
	}
	// An inner Arc on a group of two faces whose edge between them also slides at its other end, where no miter splits it, makes Blender move the offsets of the edges about it by a rule not reproduced (a box's top split by a diagonal from its reflex corner, with Sharp outer miters).
	for _, v := range slices.Sorted(maps.Keys(b.mitres)) {
		for _, g := range b.mitres[v].groups {
			if len(g.corners) != 2 || !g.arc || g.kind != mitreInner {
				continue
			}
			w := b.vert(b.next[g.corners[0]])
			if _, slides := b.slide[[2]int32{w, v}]; !slides {
				continue
			}
			split := false
			if mw := b.mitres[w]; mw != nil {
				for _, h := range mw.groups {
					if len(h.corners) == 2 && b.vert(b.next[h.corners[0]]) == v {
						split = len(h.pts) > 1
					}
				}
			}
			if !split {
				return fmt.Errorf("bevel: an inner Arc miter at vertex %d on the edge to vertex %d, which also slides at that end, is not evaluated", v, w)
			}
		}
	}
	return nil
}

// mitre works out the groups about vertex v, whose corners are cs, and their points, as the file comment describes:
//
//   - Inner Arc, at a vertex of two or more bevelled edges, replaces each inner group's point P by A = P + Spread*ua and B = P + Spread*ub, ua and ub the unit directions of ea and eb, joined by the profile whose corner is P; Spread is a plain distance along the edges, whatever the widths and angles.
//   - Outer Patch and Arc, only at a vertex of three or more bevelled edges and only on one of its outer groups, put Pa on ea's offset line in the group's first face level along ea with the last point of the group before, and Pb likewise on eb's with the first point of the group after; Patch keeps the group's point M between them, joined to each by a straight line, and Arc joins Pa and Pb by the profile whose corner is M. The outer group that takes the miter depends on the mesh's edge numbers: from the group that starts at the bevelled edge of the lowest index, or the one after it when the edge after that group has a higher index than the edge before it, walking in winding order, the last outer group met (fitted on 125 fans of shuffled vertex, edge and face numbers).
func (b *beveller) mitre(v int32, cs []int32, fn []vec3) error {
	bev := func(x int32) bool { _, ok := b.width[edgeKey(v, x)]; return ok }
	start := slices.IndexFunc(cs, func(c int32) bool { return bev(b.vert(b.prev[c])) })
	if start < 0 {
		return nil
	}
	// The faces in winding order, each entering the vertex by the edge the one before leaves it by.
	fan := []int32{cs[start]}
	for len(fan) < len(cs) {
		q := b.vert(b.next[fan[len(fan)-1]])
		next := slices.IndexFunc(cs, func(d int32) bool { return b.vert(b.prev[d]) == q })
		if next < 0 || slices.Contains(fan, cs[next]) {
			return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
		}
		fan = append(fan, cs[next])
	}
	var gs []*mitreGroup
	for _, c := range fan {
		if bev(b.vert(b.prev[c])) {
			gs = append(gs, &mitreGroup{ea: b.vert(b.prev[c])})
		}
		g := gs[len(gs)-1]
		g.corners = append(g.corners, c)
		g.eb = b.vert(b.next[c])
	}
	if len(gs) < 2 {
		return nil
	}
	o := b.pos[v]
	unit := func(x int32) vec3 { return norm3(sub3(b.pos[x], o)) }
	for _, g := range gs {
		if len(g.corners) > 2 {
			return fmt.Errorf("bevel: miters at vertex %d, where %d faces lie between two bevelled edges, are not evaluated", v, len(g.corners))
		}
		if len(g.corners) == 2 && b.at[g.corners[0]] != b.at[g.corners[1]] {
			return fmt.Errorf("bevel: the faces about vertex %d slide it to different places", v)
		}
		ua, ub := unit(g.ea), unit(g.eb)
		th := math.Acos(max(-1, min(1, dot3(ua, ub))))
		if dot3(cross3(ua, ub), fn[b.face[g.corners[len(g.corners)-1]]]) > 0 {
			th = 2*math.Pi - th
		}
		switch {
		case math.Abs(math.Sin(th)) < math.Sin(miterFlat*math.Pi/180):
		case th < math.Pi:
			g.kind = mitreInner
		default:
			g.kind = mitreOuter
		}
		g.pts = []int32{b.at[g.corners[0]]}
	}
	mitred := false
	if b.opts.MiterInner == BevelMiterArc {
		for _, g := range gs {
			if g.kind != mitreInner {
				continue
			}
			if b.opts.Spread <= 0 {
				return errors.New("bevel: an inner Arc miter of no spread is not evaluated")
			}
			id := g.pts[0]
			p := b.position(id)
			ua, ub := unit(g.ea), unit(g.eb)
			b.setPos(id, add3(p, scale3(ua, b.opts.Spread)))
			g.pts = []int32{id, b.add(add3(p, scale3(ub, b.opts.Spread)), v)}
			g.arc, g.arcCorner = true, p
			mitred = true
		}
	}
	// The walk the outer miter is chosen by starts at the group that starts at the bevelled edge of the lowest index, or at the one after it when the edge after that group has a higher index than the edge before it (the same edge for two groups, which start at the first).
	nb := len(gs)
	key := func(k int) int32 { return b.edgeIndex[edgeKey(v, gs[(k%nb+nb)%nb].ea)] }
	s := 0
	for k := range nb {
		if key(k) < key(s) {
			s = k
		}
	}
	x := (s + 1) % nb
	if key(s+1) <= key(s-1) {
		x = s
	}
	if b.opts.MiterOuter != BevelMiterSharp && nb >= 3 {
		chosen := -1
		for j := range nb {
			if gs[(x+j)%nb].kind == mitreOuter {
				chosen = (x + j) % nb
			}
		}
		if chosen >= 0 {
			g := gs[chosen]
			prev, next := gs[(chosen-1+nb)%nb], gs[(chosen+1)%nb]
			first, last := g.corners[0], g.corners[len(g.corners)-1]
			ua, ub := unit(g.ea), unit(g.eb)
			inA, inB := norm3(cross3(ua, b.cornerPlane(first))), norm3(cross3(b.cornerPlane(last), ub))
			wa, _ := b.offset(b.prev[first], v)
			wb, _ := b.offset(last, v)
			xa, xb := b.position(prev.pts[len(prev.pts)-1]), b.position(next.pts[0])
			pa := add3(o, add3(scale3(ua, dot3(sub3(xa, o), ua)), scale3(inA, wa)))
			pb := add3(o, add3(scale3(ub, dot3(sub3(xb, o), ub)), scale3(inB, wb)))
			id := g.pts[0]
			m := b.position(id)
			if b.opts.MiterOuter == BevelMiterPatch {
				g.pts = []int32{b.add(pa, v), id, b.add(pb, v)}
				g.straight = true
			} else {
				// Blender's middle point of an Arc of two segments whose two arms differ is off the profile by a rule not reproduced (it matches from four segments up).
				if b.opts.Segments == 2 && math.Abs(len3(sub3(pa, m))-len3(sub3(pb, m))) > 1e-6*(1+len3(sub3(pa, m))) {
					return fmt.Errorf("bevel: an outer Arc miter of two segments at vertex %d whose two arms differ in length is not evaluated", v)
				}
				b.setPos(id, pa)
				g.pts = []int32{id, b.add(pb, v)}
				g.arc, g.arcCorner = true, m
			}
			mitred = true
		}
	}
	if !mitred {
		return nil
	}
	if b.opts.Custom != nil {
		return fmt.Errorf("bevel: miters with the custom profile, at vertex %d, are not evaluated", v)
	}
	for _, g := range gs {
		for _, id := range g.pts {
			b.meet[id] = true
		}
	}
	if b.mitres == nil {
		b.mitres = map[int32]*mitreVertex{}
	}
	b.mitres[v] = &mitreVertex{groups: gs}
	if b.opts.Segments == 1 {
		for _, g := range gs {
			b.setChain(g, g.pts)
		}
	}
	return nil
}

// miterFlat is how many degrees from a straight line the edges of a group may be for it to count as one, or from lying on each other, to take no miter, and cornerFlat those within which the first and last points of an outer miter lie in the plane of the face rather than of its corner. Both switched there as the angle of a corner was swept.
const miterFlat, cornerFlat = 2, 10

// cornerPlane is the unit normal, on the side its face's is, of the plane of the two edges of face corner c, or the face's own where they are within cornerFlat of a line.
func (b *beveller) cornerPlane(c int32) vec3 {
	v := b.vert(c)
	face := b.normals()[b.face[c]]
	x, y := b.unit(v, b.vert(b.next[c])), b.unit(v, b.vert(b.prev[c]))
	n := norm3(cross3(x, y))
	switch {
	case dot3(x, y) < -math.Cos(cornerFlat*math.Pi/180):
		return face
	case dot3(n, face) < 0:
		return scale3(n, -1)
	}
	return n
}

// setChain gives group g's corners their part of its chain ch: a group of one face all of it, of two faces the first face the points up to the one on the edge between them, the end of the first straight line of a Patch or the middle of an Arc, and the last face the rest.
func (b *beveller) setChain(g *mitreGroup, ch []int32) {
	g.chain = ch
	if len(g.corners) == 1 {
		b.chains[g.corners[0]] = ch
		return
	}
	n := b.opts.Segments
	switch {
	case len(ch) == 1:
		g.split = 0
	case g.straight:
		g.split = n
	default:
		g.split = (n + 1) / 2
	}
	b.chains[g.corners[0]] = ch[:g.split+1]
	b.chains[g.corners[1]] = ch[g.split:]
}

// mitrePatch closes vertex v, whose miters add points, in one segment by a face through its ring of points, wound against the faces about it. Each corner takes its values from its point's ringFace, and the face its attributes from that of the last point of the group a plain corner's face takes them from (gonGroup), as at each of 1300 vertices of 230 shuffled prisms and boxes.
func (b *beveller) mitrePatch(v int32, mv *mitreVertex, emit func([]int32, int32, int, []vec3, []int32)) {
	var ring, from []int32
	for k, g := range mv.groups {
		for i, id := range g.pts {
			ring, from = append(ring, id), append(from, b.ringFace(mv, k, i))
		}
	}
	slices.Reverse(ring)
	slices.Reverse(from)
	bv := b.about[v]
	ea := bv.groups[b.gonGroup(v, bv)].ea
	k := slices.IndexFunc(mv.groups, func(g *mitreGroup) bool { return g.ea == ea })
	emit(ring, b.ringFace(mv, k, len(mv.groups[k].pts)-1), BevelVertexFace, nil, from)
}

// buildMitrePatch makes the patch of two or more segments that closes vertex v, whose miters add points, before any face is made: its corners are the ring of every group's points, wound against the faces about the vertex, and its runs each group's arcs and lines and the profiles across the bevelled edges between the groups, each with its corner where the middle of its ends projects onto its edge. Blender fills this ring as it fills any other corner of more than three edges (vmeshFallback), which matched its patches of two and four segments on prisms, frustums and open fans to 1e-5. The group chains and the bevels' profiles then take the patch's boundary.
func (b *beveller) buildMitrePatch(v int32, mv *mitreVertex) error {
	n, s := b.opts.Segments, b.opts.Shape
	switch {
	case pow2(n) != n:
		// Blender reads such a patch's boundary at the next power of two by arc length and fills it by a rule not reproduced.
		return fmt.Errorf("bevel: a miter patch of %d segments, not a power of two, is not evaluated", n)
	case math.IsInf(superExponent(s), 1):
		return errors.New("bevel: a miter patch of the square profile is not evaluated")
	}
	o := b.pos[v]
	// run is the ring's run from point a to point b, a straight line or the profile whose corner is corner, across the bevelled edge edge or, within a group, none.
	type run struct {
		a, b   int32
		line   bool
		corner vec3
		edge   [2]int32
	}
	var ids, faces []int32
	var runs []run
	for k, g := range mv.groups {
		for i, id := range g.pts {
			ids, faces = append(ids, id), append(faces, b.ringFace(mv, k, i))
			if i+1 < len(g.pts) {
				runs = append(runs, run{a: id, b: g.pts[i+1], line: g.straight, corner: g.arcCorner, edge: [2]int32{-1, -1}})
			}
		}
		x, y := g.pts[len(g.pts)-1], mv.groups[(k+1)%len(mv.groups)].pts[0]
		ub := norm3(sub3(b.pos[g.eb], o))
		mid := scale3(add3(b.position(x), b.position(y)), 0.5)
		runs = append(runs, run{a: x, b: y, corner: add3(o, scale3(ub, dot3(sub3(mid, o), ub))), edge: edgeKey(v, g.eb)})
	}
	k := len(ids)
	if _, ok := vmeshD[k]; !ok {
		return fmt.Errorf("bevel: a miter patch of %d points about vertex %d is not evaluated", k, v)
	}
	// The patch winds against the ring: its corner i is ring point -i, and its run i the ring's run -i-1 backwards.
	corner := func(i int) int { return (k - i) % k }
	pts := make([]vec3, k)
	for i := range k {
		pts[i] = b.position(ids[corner(i)])
	}
	g, err := vmeshFallback(o, pts, func(N int) [][]vec3 {
		out := make([][]vec3, k)
		for i := range k {
			r := runs[(2*k-i-1)%k]
			a, c := b.position(r.a), b.position(r.b)
			var pr []vec3
			if r.line {
				for t := 0; t <= N; t++ {
					pr = append(pr, add3(a, scale3(sub3(c, a), float64(t)/float64(N))))
				}
			} else {
				pr = profileRun(a, c, r.corner, N, s)
			}
			slices.Reverse(pr)
			out[i] = pr
		}
		return out
	}, n, s)
	if err != nil {
		return fmt.Errorf("bevel: vertex %d: %w", v, err)
	}
	p := &vpatch{n: n, ids: map[[3]int]int32{}, faces: vmeshFaces(k, n)}
	at := make([]int32, k)
	for i := range k {
		at[i] = ids[corner(i)]
		// Each sector takes the attributes of the face its corner lies in, as the patches of plain corners do.
		p.source = append(p.source, faces[corner(i)])
		p.order = append(p.order, b.cornerIn(v, faces[corner(i)]))
		p.cross = append(p.cross, runs[(2*k-i-1)%k].edge)
	}
	b.placePatch(v, p, g, at)
	// Each group's chain runs along its arcs or lines.
	for _, g := range mv.groups {
		ch := []int32{g.pts[0]}
		for i := 0; i+1 < len(g.pts); i++ {
			r, _ := b.profile(g.pts[i], g.pts[i+1], v, vec3{})
			ch = append(ch, r[1:]...)
		}
		b.setChain(g, ch)
	}
	return nil
}

// cornerIn is the corner of face f at vertex v.
func (b *beveller) cornerIn(v, f int32) int32 {
	lo, hi := b.m.Face(int(f))
	for c := lo; c < hi; c++ {
		if b.m.CornerVerts[c] == v {
			return int32(c)
		}
	}
	return -1
}
