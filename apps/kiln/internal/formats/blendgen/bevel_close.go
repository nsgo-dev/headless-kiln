package blendgen

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// This file closes the holes a bevel of edges leaves about its vertices, as Blender 5.2 does, and picks the faces and places each new face's corners take their values from there: one face through the points of three or more groups in one segment, the sector grids of bevel_vmesh.go in more, and the faces at the end of a single bevelled edge. Every rule was found by bevelling random meshes in Blender, with and without UV seams, and comparing which face each corner's values came from and at which point.

// sameWidth is how far apart the widths of bevels may be for Blender to take them as equal, located between 0.95e-6 and 1e-6 at widths of 0.01 and 0.05.
const sameWidth = 1e-6

// buildCornerPatch makes the patch of two or more segments that closes vertex v, where three or more bevelled edges meet, and registers its boundary runs as the profiles between its corners. A corner of three edges, each as wide as the others in the face that enters the vertex by it, takes the patch of a cube's corner where isCubeCorner says so, unless lowest says turned and the group before the vertex's bevelled edge of the lowest index has more than one face: so for every one of about 900 random corners near a cube's, a triangulated cube's among them. Every other corner takes vmeshFallback's patch, moved onto the bevel that runs on through the vertex where pipe finds one.
func (b *beveller) buildCornerPatch(v int32, bv *bevelVertex) error {
	n, s := b.opts.Segments, b.opts.Shape
	k := len(bv.groups)
	o := b.pos[v]
	// The patch winds against the faces about the vertex: its corner i is group k-1-i, and its run i, on to corner i+1, crosses the edge that group ends at.
	groups := make([]*bevelGroup, k)
	pts, mids := make([]vec3, k), make([]vec3, k)
	cross := make([][2]int32, k)
	ids := make([]int32, k)
	least, most := math.Inf(1), math.Inf(-1)
	for i := range k {
		g := bv.groups[k-1-i]
		groups[i], ids[i], pts[i] = g, g.id, b.position(g.id)
		mids[i], cross[i] = b.mids[[2]int32{v, g.ea}], edgeKey(v, g.ea)
		sa, _ := b.groupSides(v, g)
		w, _ := b.offset(sa.c, v)
		least, most = min(least, w), max(most, w)
	}
	start := k - 1 - b.gonGroup(v, bv)
	pipe, err := b.pipe(v, bv, groups, start)
	if err != nil {
		return err
	}
	if pipe >= 0 && b.flatTee(v, groups, mids) {
		return fmt.Errorf("bevel: at vertex %d a bevelled edge meets two that run on in line in nearly the same plane, and where Blender puts the points between them hangs on its rounding, which is not evaluated", v)
	}
	var g vgrid
	cube := k == 3 && most-least < sameWidth && isCubeCorner(b.turns(v, bv))
	if first, turned := b.lowest(v, bv); turned && bv.before(first).kind != groupMeet {
		cube = false
	}
	if cube {
		g = cubePatch(o, pts, n, s)
	} else {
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
		if pipe >= 0 {
			snapToPipe(g, b.unit(v, groups[pipe].ea), pts[pipe], pts[(pipe+1)%k], mids[pipe], s)
		}
	}
	p := &vpatch{n: n, ids: map[[3]int]int32{}, cross: cross, faces: vmeshFaces(k, n), groups: groups}
	for _, g := range groups {
		p.order = append(p.order, g.first())
	}
	b.placePatch(v, p, g, ids)
	return nil
}

// pipeFlat is how far, as the sine of the angle, the faces about a vertex may lie from holding the direction of two bevelled edges in line for Blender to run a bevel on through them: of 1000 random corners with two edges within profileFlat of a line it did at all of the 112 up to 0.91e-4 and at none from 1.02e-4, but for one.
const pipeFlat = 0.965e-4

// pipe is the index of the group, of a corner's groups in the patch's order, whose bevelled edge ea Blender runs a bevel on through the vertex along, or -1: the vertex has three or four bevelled edges, two of them within profileFlat of a line, and every face about it holds their direction. With three it is the one that follows the edge in line with it, with four the first of the two in the order Blender takes them, from start on, when the others part them.
func (b *beveller) pipe(v int32, bv *bevelVertex, groups []*bevelGroup, start int) (int, error) {
	k := len(groups)
	if k > 4 {
		return -1, nil
	}
	for i := range k {
		i = (start + i) % k
		x, y := b.unit(v, groups[i].ea), b.unit(v, groups[(i+2)%k].ea)
		if dot3(x, y) > -math.Cos(profileFlat*math.Pi/180) {
			continue
		}
		off := 0.0
		for _, g := range bv.groups {
			for _, f := range g.faces {
				if f.c >= 0 {
					n := b.normals()[b.face[f.c]]
					off = max(off, math.Abs(dot3(n, x)), math.Abs(dot3(n, y)))
				}
			}
		}
		if math.Abs(off-pipeFlat) < 0.055e-4 {
			return 0, fmt.Errorf("bevel: at vertex %d two bevelled edges of a corner are so nearly in line in the faces about it that whether Blender takes them for one is not evaluated", v)
		} else if off < pipeFlat {
			return i, nil
		}
	}
	return -1, nil
}

// flatTee says whether two of the bevelled edges of a corner, whose groups and profiles' corners are groups and mids in the patch's order, are in line in a plane or nearly so with the edges between them, where Blender divides by next to nothing to move the patch onto the bevel through them: of three edges, the two either side of one face, in line or turned from it by up to 2 degrees towards the third, and of four, two that cross two others not quite in line.
func (b *beveller) flatTee(v int32, groups []*bevelGroup, mids []vec3) bool {
	const oneLine, nearLine = 0.9e-4, 5e-4
	k, o := len(groups), b.pos[v]
	for i, g := range groups {
		x, y := b.unit(v, g.ea), b.unit(v, groups[(i+2)%k].ea)
		if g.kind != groupMeet || groups[(i+1)%k].kind != groupMeet || dot3(x, y) > -math.Cos(profileFlat*math.Pi/180) || len3(cross3(x, sub3(mids[i], o))) < 1e-9 {
			continue
		}
		apart := len3(add3(x, y))
		if k == 3 && (apart < nearLine || b.reflex(v, g.faces[0])) {
			return true
		}
		if k == 4 && apart < nearLine {
			p, q := b.unit(v, groups[(i+1)%k].ea), b.unit(v, groups[(i+3)%k].ea)
			if c := len3(add3(p, q)); c > oneLine && dot3(p, q) < -math.Cos(profileFlat*math.Pi/180) {
				return true
			}
		}
	}
	return false
}

// snapToPipe moves the points of the patch g onto the bevel that runs on along the unit vector along where two bevelled edges are in line: seen along it, onto the profile between a and c whose corner is m, scaling each about the profile's middle, or where that profile is straight square onto it, or to its nearer end. Blender leaves the first half of each boundary run where it is, which shows where the runs are not already on the profile, as in a number of segments that is not a power of two. A point beside the profile, past one of its ends, goes to the end but where the profile is a circle.
func snapToPipe(g vgrid, along, a, c, m vec3, s float64) {
	flat := func(p vec3) vec3 { return sub3(p, scale3(along, dot3(p, along))) }
	r := superExponent(s)
	straight := flatProfile(flat(a), flat(c), flat(m))
	if !straight && math.IsInf(r, 1) {
		return
	}
	o := m
	a, c = flat(sub3(a, o)), flat(sub3(c, o))
	n := cross3(a, c)
	area := dot3(n, n)
	chord := norm3(sub3(c, a))
	for i := range g {
		for j := range g[i] {
			for q, p := range g[i][j] {
				if q == 0 && j > 0 {
					continue
				}
				p = sub3(p, o)
				t := scale3(along, dot3(p, along))
				if straight {
					g[i][j][q] = add3(add3(o, t), add3(a, scale3(chord, min(max(dot3(sub3(p, a), chord), 0), dot3(sub3(c, a), chord)))))
					continue
				}
				x, y := 1-dot3(cross3(a, p), n)/area, 1-dot3(cross3(p, c), n)/area
				if r != 2 {
					x, y = max(0, x), max(0, y)
				}
				l := math.Pow(math.Pow(math.Abs(x), r)+math.Pow(math.Abs(y), r), 1/r)
				if l < 1e-9 {
					continue
				}
				g[i][j][q] = add3(add3(o, t), add3(scale3(a, 1-y/l), scale3(c, 1-x/l)))
			}
		}
	}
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

// turns returns by how many degrees the faces about vertex v turn at each of its edges between two faces, bevelled or not, positive one way and negative the other.
func (b *beveller) turns(v int32, bv *bevelVertex) []float64 {
	fn := b.normals()
	var fan []fanFace
	for _, g := range bv.groups {
		fan = append(fan, g.faces...)
	}
	var out []float64
	for i, f := range fan {
		h := fan[(i+1)%len(fan)]
		if f.c < 0 || h.c < 0 {
			continue
		}
		x, y := fn[b.face[f.c]], fn[b.face[h.c]]
		// The angle between the two normals, which the edge itself need not be square to where a face is not flat.
		turn := cross3(x, y)
		out = append(out, math.Copysign(math.Atan2(len3(turn), dot3(x, y)), dot3(turn, b.unit(v, f.out)))*180/math.Pi)
	}
	return out
}

// lowest is the index of the group that starts at the bevelled edge of the lowest index about a vertex, and whether the edge after that one about the vertex has a lower index than the edge before it. Which of the corner's points and edges Blender takes first evidently follows from the two.
func (b *beveller) lowest(v int32, bv *bevelVertex) (int, bool) {
	index := func(to int32) int32 { return b.edgeIndex[edgeKey(v, to)] }
	first := 0
	for i, g := range bv.groups {
		if index(g.ea) < index(bv.groups[first].ea) {
			first = i
		}
	}
	before := bv.before(first)
	return first, index(bv.groups[first].faces[0].out) < index(before.faces[len(before.faces)-1].in)
}

// before is the group before group i.
func (bv *bevelVertex) before(i int) *bevelGroup {
	return bv.groups[(i+len(bv.groups)-1)%len(bv.groups)]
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

// patchStart is the sector Blender makes first of the patch at vertex v, whose groups run against the vertex's: that of gonGroup's group, or where the border of an open mesh lies in a group, the one before that in winding order.
func (b *beveller) patchStart(v int32, bv *bevelVertex) int {
	k := len(bv.groups)
	for i, g := range bv.groups {
		if slices.ContainsFunc(g.faces, func(f fanFace) bool { return f.c < 0 }) {
			return (k - i) % k
		}
	}
	return k - 1 - b.gonGroup(v, bv)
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

// partedAt says whether a UV seam or the border of an open mesh reaches vertex v, where the face that closes it takes the values of the vertex's lowestFace.
func (b *beveller) partedAt(v int32, bv *bevelVertex) bool {
	uv := b.uvSeams()
	for _, g := range bv.groups {
		for _, f := range g.faces {
			if f.c < 0 || uv.seam[edgeKey(v, f.out)] {
				return true
			}
		}
	}
	return false
}

// intoFace is where the point of vertex id takes its values in the face of corner c at vertex v: at its own place when it lies above or below the face, otherwise, even where the face itself runs through it, on the nearer of the face's two edges at v.
func (b *beveller) intoFace(v, c, id int32) cornerFrom {
	if p := b.position(id); b.over(v, c, p) {
		return cornerFrom{b.face[c], p}
	}
	return b.ontoEdge(v, c, id)
}

// ontoEdge is where the point of vertex id takes its values on the nearer of the two edges at v of the face of corner c.
func (b *beveller) ontoEdge(v, c, id int32) cornerFrom {
	p, f := b.position(id), b.face[c]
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
		seam := b.partedAt(v, bv)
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

// endFan is the fan of triangles from the point apex to the segments of a profile that starts at the point first.
type endFan struct{ first, apex int32 }

// endCap closes the hole at the end of a single bevelled edge at vertex v. Where the vertex has three edges the third face, or an open mesh's gap, takes the bevel's profile and there is none. With two edges, or with four and more than one segment, triangles join each of the profile's segments to the vertex on the edge opposite; otherwise one face runs along the profile and through the vertices on the other edges. Where a UV seam ends at the vertex or the border of an open mesh does, Blender takes the values of one of the vertex's faces, at a border mostly, and at a seam in one segment mostly, the first in the seams' order (lowestFace); its choice at the other seams was not found, and this takes the same.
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
	seam := b.partedAt(v, bv)
	low := b.lowestFace(bv)
	source := func(id int32, f fanFace) cornerFrom {
		if seam {
			// The points inside the profile stay at their own places in its first half, and move onto an edge of the face from the middle on, wherever they lie.
			switch t := slices.Index(prof, id); {
			case t <= 0 || t == n:
				return b.intoFace(v, low, id)
			case t < n/2:
				return cornerFrom{b.face[low], b.position(id)}
			}
			return b.ontoEdge(v, low, id)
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
		// Blender gives these triangles' corners the mean of the UVs about them in one segment and leaves most their own in more (weldUVs).
		if n > 1 {
			b.fans[v] = endFan{first: prof[0], apex: apex}
		}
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

// emitCornerPatch adds the faces of vertex v's patch. Each sector's quads take the attributes of the first face of the group of its corner, and its corners the values of that face: at their own points, but with an even number of segments those on the sector's inner lines on the group's edges, the patch's middle on the one it starts at. With an odd number the strips between sectors take the attributes of the sector before and each corner its own sector's values, and the face in the middle those of gonGroup. Across a UV seam such a strip takes one face's values, the one first in the seams' order, as does the middle face of a vertex a seam or the border of an open mesh ends at, and the points the other side of the middle move onto the seam's edge.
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
	// The sectors come from patchStart's on, each followed by the strip between it and the next, and the middle face last, the order Blender makes them in.
	start := b.patchStart(v, bv)
	for t := range k {
		i := (start + t) % k
		for q := range h {
			for j := range h {
				var vs []int32
				var from []cornerFrom
				for _, x := range [4][2]int{{j, q}, {j + 1, q}, {j + 1, q + 1}, {j, q + 1}} {
					vs, from = append(vs, id(i, x[0], x[1])), append(from, place(i, x[0], x[1], face(i)))
				}
				add(vs, face(i), from)
			}
		}
		if n%2 == 0 {
			continue
		}
		before := i
		i = (i + 1) % k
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
	if n%2 == 1 {
		seam := b.partedAt(v, bv)
		src := b.face[bv.groups[b.gonGroup(v, bv)].first()]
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
