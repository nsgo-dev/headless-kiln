package blendgen

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// This file closes the holes a bevel of edges leaves about its vertices, as Blender 5.2 does, and picks the faces and places each new face's corners take their values from there: one face through the points of three or more groups in one segment, the sector grids of bevel_vmesh.go in more, and the faces at the end of a single bevelled edge. Every rule was found by bevelling random meshes in Blender, with and without UV seams, and comparing which face each corner's values came from and at which point.

// buildCornerPatch makes the patch of two or more segments that closes vertex v, where three or more bevelled edges meet, and registers its boundary runs as the profiles between its corners. A corner of three edges that turn the same way, each as wide as the others in the face that enters the vertex by it, takes the patch of a cube's corner where isCubeCorner says so, and every other corner vmeshFallback's, as does one with a point that slides along an edge: Blender wants the widths equal to the last bit, which those it works out for a slide seldom are (a triangulated cube along the axes has three such corners of its eight, a turned one none).
func (b *beveller) buildCornerPatch(v int32, bv *bevelVertex) error {
	n, s := b.opts.Segments, b.opts.Shape
	k := len(bv.groups)
	o := b.pos[v]
	// The patch winds against the faces about the vertex: its corner i is group k-1-i, and its run i, on to corner i+1, crosses the edge that group ends at.
	groups := make([]*bevelGroup, k)
	pts, dirs, mids := make([]vec3, k), make([]vec3, k), make([]vec3, k)
	cross := make([][2]int32, k)
	ids := make([]int32, k)
	least, most := math.Inf(1), math.Inf(-1)
	convex, concave, slides := false, false, false
	fn := b.normals()
	for i := range k {
		g := bv.groups[k-1-i]
		groups[i], ids[i], pts[i] = g, g.id, b.position(g.id)
		slides = slides || g.kind == groupSlide
		dirs[i], mids[i], cross[i] = b.unit(v, g.ea), b.mids[[2]int32{v, g.ea}], edgeKey(v, g.ea)
		sa, _ := b.groupSides(v, g)
		w, _ := b.offset(sa.c, v)
		least, most = min(least, w), max(most, w)
		if k == 3 && g.folded && len(g.faces) > 2 {
			return fmt.Errorf("bevel: a corner patch at vertex %d, three bevelled edges with folded faces between two of them, is not evaluated", v)
		}
		before := bv.groups[(2*k-2-i)%k]
		if dot3(cross3(fn[b.face[g.first()]], fn[b.face[before.last()]]), dirs[i]) > 0 {
			convex = true
		} else {
			concave = true
		}
	}
	var g vgrid
	if k == 3 && most-least < 1e-9*most && !slides && !(convex && concave) && isCubeCorner(dirs, true) {
		g = cubePatch(o, pts, n, s)
	} else {
		var err error
		g, err = vmeshFallback(o, pts, func(N int) [][]vec3 {
			runs := make([][]vec3, k)
			for i := range k {
				runs[i] = profileRun(pts[i], pts[(i+1)%k], mids[i], N, s)
			}
			return runs
		}, n, s)
		if err != nil {
			return fmt.Errorf("bevel: vertex %d: %w", v, err)
		}
	}
	p := &vpatch{n: n, ids: map[[3]int]int32{}, cross: cross, faces: vmeshFaces(k, n), groups: groups}
	for _, g := range groups {
		p.order = append(p.order, g.first())
	}
	b.placePatch(v, p, g, ids)
	return nil
}

// placePatch adds the vertices of patch p, whose points are g and whose corners are ids, and registers its boundary runs as profiles.
func (b *beveller) placePatch(v int32, p *vpatch, g vgrid, ids []int32) {
	k, n, h := len(ids), p.n, p.n/2
	key := func(i, j, q int) [3]int { return vmeshKey(k, h, n, i, j, q) }
	for i := range k {
		p.ids[key(i, 0, 0)] = ids[i]
	}
	for i := range k {
		for j := 0; j <= h; j++ {
			for q := 0; q <= h; q++ {
				kk := key(i, j, q)
				if _, ok := p.ids[kk]; !ok {
					p.ids[kk] = b.add(g[kk[0]][kk[1]][kk[2]], v)
				}
			}
		}
	}
	// Run i, from corner i to corner i+1, is sector i's first row and the next sector's first column backwards.
	for i := range k {
		run := p.run(i)
		if run[0] > run[n] {
			slices.Reverse(run)
		}
		b.profiles[[2]int32{run[0], run[n]}] = run
	}
	b.vmesh[v] = p
}

// run returns the vertices of the patch's boundary from its corner i to the next.
func (p *vpatch) run(i int) []int32 {
	k, n, h := len(p.order), p.n, p.n/2
	out := make([]int32, n+1)
	for t := range out {
		if t <= h {
			out[t] = p.ids[vmeshKey(k, h, n, i, t, 0)]
		} else {
			out[t] = p.ids[vmeshKey(k, h, n, (i+1)%k, 0, n-t)]
		}
	}
	return out
}

// cornerFrom is where a corner of a new face takes its values: a face of the mesh and a point in it.
type cornerFrom struct {
	face int32
	at   vec3
}

// gonGroup is the index of the group about vertex v whose first face gives the face that closes a corner in one segment, or the middle face of an odd patch, its attributes where no UV seam ends at v: the group that starts at the vertex's bevelled edge of the lowest index, when it has one face and the edge after that one about the vertex has a higher index than the edge before it, otherwise the group that ends at it.
func (b *beveller) gonGroup(v int32, bv *bevelVertex) int {
	k := len(bv.groups)
	index := func(to int32) int32 { return b.edgeIndex[edgeKey(v, to)] }
	first := 0
	for i, g := range bv.groups {
		if index(g.ea) < index(bv.groups[first].ea) {
			first = i
		}
	}
	before := (first + k - 1) % k
	faces := bv.groups[before].faces
	if g := bv.groups[first]; len(g.faces) == 1 && index(g.eb) > index(faces[len(faces)-1].in) {
		return first
	}
	return before
}

// lowestFace is the corner at v, of the faces of its groups, whose face comes first in the UV seams' order.
func (b *beveller) lowestFace(bv *bevelVertex) int32 {
	uv := b.uvSeams()
	best := int32(-1)
	for _, g := range bv.groups {
		for _, f := range g.faces {
			if f.c >= 0 && (best < 0 || uv.before(b.face[f.c], b.face[best])) {
				best = f.c
			}
		}
	}
	return best
}

// seamAt says whether a UV seam ends at vertex v.
func (b *beveller) seamAt(v int32, bv *bevelVertex) bool {
	uv := b.uvSeams()
	for _, g := range bv.groups {
		for _, f := range g.faces {
			if uv.seam[edgeKey(v, f.out)] {
				return true
			}
		}
	}
	return false
}

// intoFace is where the point of vertex id takes its values in the face of corner c at vertex v: at its own place when the face itself runs through it or it lies above or below the face, otherwise on the nearer of the face's two edges at v.
func (b *beveller) intoFace(v, c, id int32) cornerFrom {
	p, f := b.position(id), b.face[c]
	var own []int32
	if b.hasAt(c) {
		own = b.chainOf(c)
	} else {
		own = []int32{b.slide[[2]int32{v, b.vert(b.prev[c])}], b.slide[[2]int32{v, b.vert(b.next[c])}]}
	}
	if slices.Contains(own, id) || b.over(v, c, p) {
		return cornerFrom{f, p}
	}
	x, y := b.onEdge(p, edgeKey(v, b.vert(b.prev[c]))), b.onEdge(p, edgeKey(v, b.vert(b.next[c])))
	if len3(sub3(p, y)) < len3(sub3(p, x)) {
		x = y
	}
	return cornerFrom{f, x}
}

// over says whether the point p, projected onto the face of corner c at vertex v, lies between the face's two edges there.
func (b *beveller) over(v, c int32, p vec3) bool {
	n := b.normals()[b.face[c]]
	in, out := b.unit(v, b.vert(b.prev[c])), b.unit(v, b.vert(b.next[c]))
	q := sub3(p, b.pos[v])
	left := func(x, y vec3) bool { return dot3(cross3(x, y), n) >= -1e-9 }
	if dot3(cross3(out, in), n) < 0 {
		return left(out, q) || left(q, in)
	}
	return left(out, q) && left(q, in)
}

// emitFace adds a face of vertices vs with the attributes of face src, its corners' values from from.
func emitFace(emit faceEmitter, vs []int32, src int32, from []cornerFrom) {
	at, faces := make([]vec3, len(vs)), make([]int32, len(vs))
	for i, f := range from {
		at[i], faces[i] = f.at, f.face
	}
	emit(vs, src, BevelVertexFace, at, faces)
}

// faceEmitter adds a face of vertices to the bevelled mesh: its source face, its kind, and the point and the source face each corner takes its values at and from.
type faceEmitter = func(vs []int32, src int32, kind int, at []vec3, from []int32)

// closeVertex closes the hole about vertex v.
func (b *beveller) closeVertex(v int32, bv *bevelVertex, emit faceEmitter) error {
	switch {
	case bv.lone():
		return b.endCap(v, bv, emit)
	case b.vmesh[v] != nil:
		if b.vmesh[v].groups != nil {
			b.emitCornerPatch(v, bv, emit)
		} else {
			b.emitPatch(v, emit)
		}
	case b.mitres[v] != nil:
		b.mitrePatch(v, b.mitres[v], emit)
	case len(bv.groups) > 2 && b.opts.Segments > 1:
		return errors.New("bevel: a corner patch was not built")
	case len(bv.groups) > 2:
		// One face through the groups' points, against the winding of the faces about the vertex.
		k := len(bv.groups)
		seam := b.seamAt(v, bv)
		low := b.lowestFace(bv)
		vs, from := make([]int32, k), make([]cornerFrom, k)
		for i := range k {
			g := bv.groups[k-1-i]
			vs[i], from[i] = g.id, cornerFrom{b.face[g.first()], b.position(g.id)}
			if seam {
				from[i] = b.intoFace(v, low, g.id)
			}
			prof, err := b.edgeEnd(v, [2]int32{v, g.eb}, g.id, bv.groups[(k-i)%k].id)
			if err != nil {
				return err
			}
			b.patchEnds[v] = append(b.patchEnds[v], patchEnd{edgeKey(v, g.eb), prof})
		}
		src := b.face[bv.groups[b.gonGroup(v, bv)].first()]
		if seam {
			src = b.face[low]
		}
		emitFace(emit, vs, src, from)
		for i := range vs {
			b.harden[len(b.harden)-k+i] = [2]int32{b.face[bv.groups[k-1-i].first()], -1}
		}
	}
	return nil
}

// endCap closes the hole at the end of a single bevelled edge at vertex v. Where the vertex has three edges the third face, or an open mesh's gap, takes the bevel's profile and there is none. With two edges, or with four and more than one segment, triangles join each of the profile's segments to the vertex on the edge opposite; otherwise one face runs along the profile and through the vertices on the other edges. Where a UV seam ends at the vertex Blender takes the values of one of the vertex's faces, for one segment the first in the seams' order; for more its choice was not found, and this takes the same.
func (b *beveller) endCap(v int32, bv *bevelVertex, emit faceEmitter) error {
	g := bv.groups[0]
	if len(g.faces) == 3 {
		return nil
	}
	n := b.opts.Segments
	last := len(g.pts) - 1
	prof, err := b.edgeEnd(v, [2]int32{v, g.ea}, g.pts[0], g.pts[last])
	if err != nil {
		return err
	}
	seam := b.seamAt(v, bv)
	low := b.lowestFace(bv)
	source := func(id int32, f fanFace) cornerFrom {
		if seam {
			return b.intoFace(v, low, id)
		}
		if f.c < 0 {
			return cornerFrom{b.face[g.first()], b.position(id)}
		}
		return cornerFrom{b.face[f.c], b.position(id)}
	}
	src := b.face[g.first()]
	if seam {
		src = b.face[low]
	}
	face := func(vs []int32, from []cornerFrom) {
		emitFace(emit, vs, src, from)
		h := b.harden[len(b.harden)-len(vs):]
		for i, id := range vs {
			switch t := slices.Index(prof, id); {
			case t == 0:
				h[i] = [2]int32{b.face[g.first()], -1}
			case t == n:
				h[i] = [2]int32{b.face[g.last()], -1}
			case t > 0:
				h[i] = b.stripMean[id]
			default:
				h[i] = [2]int32{from[i].face, -1}
			}
		}
	}
	if len(g.pts) == 3 && (len(g.faces) == 2 || n > 1) {
		apex := g.pts[1]
		for t := range n {
			face([]int32{prof[t], prof[t+1], apex}, []cornerFrom{source(prof[t], g.faces[0]), source(prof[t+1], g.faces[0]), source(apex, g.faces[min(2, len(g.faces)-1)])})
		}
		b.unwelded[v] = true
		return nil
	}
	var from []cornerFrom
	for _, id := range prof {
		from = append(from, source(id, g.faces[0]))
	}
	vs := slices.Clone(prof)
	for m := last - 1; m > 0; m-- {
		vs, from = append(vs, g.pts[m]), append(from, source(g.pts[m], g.faces[m+1]))
	}
	face(vs, from)
	return nil
}

// emitCornerPatch adds the faces of vertex v's patch. Each sector's quads take the attributes of the first face of the group of its corner, and its corners the values of that face: at their own points, but with an even number of segments those on the sector's inner lines on the group's edges, the patch's middle on the one it starts at. With an odd number the strips between sectors take the attributes of the sector before and each corner its own sector's values, and the face in the middle those of gonGroup. Across a UV seam such a strip takes one face's values, the one first in the seams' order, as does the middle face of a vertex a seam ends at, and the points the other side of the middle move onto the seam's edge.
func (b *beveller) emitCornerPatch(v int32, bv *bevelVertex, emit faceEmitter) {
	p := b.vmesh[v]
	k, n, h := len(p.groups), p.n, p.n/2
	uv := b.uvSeams()
	face := func(i int) int32 { return b.face[p.groups[(i%k+k)%k].first()] }
	low := b.lowestFace(bv)
	// place is where point (i, j, q) takes its values in face f.
	place := func(i, j, q int, f int32) cornerFrom {
		g := p.groups[i]
		at := b.position(p.ids[vmeshKey(k, h, n, i, j, q)])
		start, end := edgeKey(v, g.ea), edgeKey(v, g.eb)
		var on *[2]int32
		switch {
		case n%2 == 0 && j == h:
			on = &start
		case n%2 == 0 && q == h:
			on = &end
		case n%2 == 0:
		case j == h && q == h:
			first := slices.IndexFunc(p.groups, func(g *bevelGroup) bool {
				return slices.ContainsFunc(g.faces, func(f fanFace) bool { return f.c == low })
			})
			if first == (i+1)%k && uv.seam[start] {
				on = &start
			} else if first == (i+k-1)%k && uv.seam[end] {
				on = &end
			}
		case j == h && uv.seam[start] && uv.before(face(i+1), face(i)):
			on = &start
		case q == h && uv.seam[end] && uv.before(face(i-1), face(i)):
			on = &end
		}
		if on != nil {
			at = b.onEdge(at, *on)
		}
		return cornerFrom{f, at}
	}
	corners, boundary := map[int32]int32{}, map[int32]bool{}
	for i := range k {
		corners[p.ids[[3]int{i, 0, 0}]] = face(i)
		for _, id := range p.run(i) {
			boundary[id] = true
		}
	}
	add := func(vs []int32, src int32, from []cornerFrom) {
		emitFace(emit, vs, src, from)
		hs := b.harden[len(b.harden)-len(vs):]
		for i, id := range vs {
			f, corner := corners[id]
			switch {
			case corner:
				hs[i] = [2]int32{f, -1}
			case boundary[id]:
				hs[i] = b.stripMean[id]
			default:
				hs[i] = [2]int32{-1, -1}
			}
		}
	}
	id := func(i, j, q int) int32 { return p.ids[vmeshKey(k, h, n, i, j, q)] }
	for i := range k {
		for j := range h {
			for q := range h {
				var vs []int32
				var from []cornerFrom
				for _, x := range [4][2]int{{j, q}, {j + 1, q}, {j + 1, q + 1}, {j, q + 1}} {
					vs, from = append(vs, id(i, x[0], x[1])), append(from, place(i, x[0], x[1], face(i)))
				}
				add(vs, face(i), from)
			}
		}
	}
	middle := b.gonGroup(v, bv)
	if n%2 == 1 {
		for i := range k {
			before := (i + k - 1) % k
			mine, its := face(i), face(before)
			src := its
			if uv.seam[edgeKey(v, p.groups[i].eb)] {
				if src = mine; uv.before(its, mine) {
					src = its
				}
				mine, its = src, src
			}
			for j := range h {
				add([]int32{id(i, j, h), id(i, j+1, h), id(before, h, j+1), id(before, h, j)}, src, []cornerFrom{place(i, j, h, mine), place(i, j+1, h, mine), place(before, h, j+1, its), place(before, h, j, its)})
			}
		}
		seam := b.seamAt(v, bv)
		src := b.face[bv.groups[middle].first()]
		if seam {
			src = b.face[low]
		}
		vs, from := make([]int32, k), make([]cornerFrom, k)
		for i := range k {
			f := face(i)
			if seam {
				f = src
			}
			vs[i], from[i] = id(i, h, h), place(i, h, h, f)
		}
		add(vs, src, from)
	} else {
		// The patch's middle takes its point values in the group after the one that gives a middle face its attributes.
		i := (2*k - 2 - middle) % k
		x := id(i, h, h)
		f := place(i, h, h, face(i))
		b.vertFrom[x] = vertSource{face: f.face, at: f.at}
	}
	for i := range k {
		b.patchEnds[v] = append(b.patchEnds[v], patchEnd{p.cross[i], p.run(i)})
		if n%2 == 0 {
			for q := range h {
				b.mid[edgeKey(id(i, h, q), id(i, h, q+1))] = true
			}
		}
	}
}

// uvSeams are the edges of the mesh where a UV map breaks, and the order Blender ranks its faces in to choose the side of a break a face over it takes its values from.
type uvSeams struct {
	seam map[[2]int32]bool
	rank [][4]float64
}

// before says whether face f comes before face g.
func (u *uvSeams) before(f, g int32) bool {
	return slices.CompareFunc(u.rank[f][:], u.rank[g][:], func(x, y float64) int { return cmp.Compare(x, y) }) < 0
}

// uvSeams works out the seams: the edges either side of which the corners at one of its ends differ in any UV map. The faces they do not part are numbered by their lowest face, then, where the mesh's highest and lowest faces (by the middle of their bounds) lie in two pieces, the lowest's changes places with the second face's, and last the highest's with the first face's; faces rank by their piece's place and then by the middle of their bounds, in z, x and y.
func (b *beveller) uvSeams() *uvSeams {
	if b.uv != nil {
		return b.uv
	}
	m := b.m
	u := &uvSeams{seam: map[[2]int32]bool{}, rank: make([][4]float64, m.Faces())}
	b.uv = u
	joined := newNumberSets(m.Faces())
	for k, cs := range b.corners {
		if len(cs) != 2 {
			continue
		}
		for _, uv := range m.UVs {
			if b.breaks(uv.Data, cs) {
				u.seam[k] = true
			}
		}
		if !u.seam[k] {
			joined.join(b.face[cs[0]], b.face[cs[1]])
		}
	}
	number := map[int32]int{}
	piece := make([]int, m.Faces())
	top, bottom := 0, 0
	for f := range piece {
		r := joined.find(int32(f))
		if _, ok := number[r]; !ok {
			number[r] = len(number)
		}
		piece[f] = number[r]
		lo, hi := m.Face(f)
		least, most := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range m.CornerVerts[lo:hi] {
			for a := range 3 {
				least[a], most[a] = min(least[a], b.pos[v][a]), max(most[a], b.pos[v][a])
			}
		}
		u.rank[f] = [4]float64{0, (least[2] + most[2]) / 2, (least[0] + most[0]) / 2, (least[1] + most[1]) / 2}
		if u.rank[f][1] > u.rank[top][1] {
			top = f
		}
		if u.rank[f][1] < u.rank[bottom][1] {
			bottom = f
		}
	}
	place := make([]int, len(number))
	at := make([]int, len(number))
	for i := range at {
		at[i] = i
	}
	if len(at) > 0 {
		if piece[top] != piece[bottom] {
			at[piece[1]], at[piece[bottom]] = at[piece[bottom]], at[piece[1]]
		}
		at[piece[0]], at[piece[top]] = at[piece[top]], at[piece[0]]
	}
	for i, c := range at {
		place[c] = i
	}
	for f, c := range piece {
		u.rank[f][0] = float64(place[c])
	}
	return u
}

// breaks says whether the UV map uv differs either side of the edge corners cs run along, at either of its ends.
func (b *beveller) breaks(uv [][2]float32, cs []int32) bool {
	c, d := cs[0], cs[1]
	x, y := b.next[d], d
	if b.vert(c) == b.vert(d) {
		x, y = d, b.next[d]
	}
	return uv[c] != uv[x] || uv[b.next[c]] != uv[y]
}

// numberSets joins numbers into sets.
type numberSets []int32

func newNumberSets(n int) numberSets {
	s := make(numberSets, n)
	for i := range s {
		s[i] = int32(i)
	}
	return s
}

func (s numberSets) find(f int32) int32 {
	for s[f] != f {
		s[f] = s[s[f]]
		f = s[f]
	}
	return f
}

func (s numberSets) join(f, g int32) { s[s.find(f)] = s.find(g) }
