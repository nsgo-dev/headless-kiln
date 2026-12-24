package blendgen

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Skin modifier's smooth shading flag and the skin vertex root flag as Blender saves them.
const (
	skinSmooth = 1
	skinRoot   = 1
)

// skinVertex is one vertex's skin data: its radii across the two axes of its ring and whether it is a root.
type skinVertex struct {
	r    [2]float64
	root bool
}

// avg is the mean of the vertex's radii, the size Skin measures edges and loose boxes by.
func (s skinVertex) avg() float64 { return (s.r[0] + s.r[1]) / 2 }

// ringCorners are the signs of a ring's corners along its frame's two axes.
var ringCorners = [4][2]float64{{1, -1}, {-1, -1}, {-1, 1}, {1, 1}}

// skinFrame is the two axes of a ring across a direction d: the ring's corners are a·r0 − b·r1, −a·r0 − b·r1, −a·r0 + b·r1 and a·r0 + b·r1.
type skinFrame struct{ a, b vec3 }

// rootFrame is the frame Skin starts along direction d with: a = Z × d, b = d × a, or X and Y along Z.
func rootFrame(d vec3) skinFrame {
	a := cross3(vec3{0, 0, 1}, d)
	if len3(a) < 1e-9 {
		return skinFrame{vec3{1, 0, 0}, vec3{0, 1, 0}}
	}
	a = norm3(a)
	return skinFrame{a, cross3(d, a)}
}

// turn is f turned by the smallest rotation that takes unit direction from to unit direction to.
func (f skinFrame) turn(from, to vec3) skinFrame {
	axis := cross3(from, to)
	s, c := len3(axis), dot3(from, to)
	if s < 1e-12 {
		return f
	}
	axis = scale3(axis, 1/s)
	ang := math.Atan2(s, c)
	return skinFrame{rotate3(f.a, axis, ang), rotate3(f.b, axis, ang)}
}

// ring is one ring of four corners Skin makes: its first output vertex.
type skinRing struct {
	first int32
	at    vec3
	f     skinFrame
	r     [2]float64
}

// Skin is Blender's Skin modifier: a quad tube around the mesh's edges, sized by each vertex's skin radii. From the root of each connected part, the frame of each ring follows the edges by the smallest rotation from one edge's direction to the next, starting across the root's edge at Z × direction; a vertex on a chain takes a ring across the mean of its two edges' directions, an end vertex a ring across its edge with a cap, and a root between two edges a ring across each edge set back by its mean radius, joined corner to corner as the first ring's frame turned by the smallest rotation onto the second edge meets the second, and each cap faces away from its edge. An edge of length L between vertices of mean radii r and s gets 1 + ⌊L / (r + s)⌋ segments, divided in float32, its rings at fractions (i / n)^((r + s) / 2r) from its first vertex with radii between theirs. A vertex without edges becomes a box of its radii, as deep as their mean. A vertex on three or more edges, a branch, has no ring of its own: each edge from it starts a frame afresh, and branchHull joins the rings nearest it on its edges. Before the hull, corners of two rings nearer each other than the mean of the rings' mean radii merge at their midpoint, nearest first and each once, as at most branches of four or more edges. Blender may cut a flat quad of a branch's hull along its other diagonal, which also moves the corners branch smoothing moves, and starts some of its faces at other corners; near the merging distance, at a ring close to a smaller branch vertex, Blender keeps some corners apart that kiln merges, and where rings at a branch overlap, for edges less than about 35 degrees apart, Blender's mesh has more vertices than kiln's. The result has none of the mesh's attributes; its faces are flat unless Smooth Shading is on. A part without a root vertex is an error, as Blender leaves it as degenerate faces.
func Skin(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	skin, err := skinVertices(m)
	if err != nil {
		return nil, err
	}
	nv := len(m.Positions)
	pos := make([]vec3, nv)
	for i, p := range m.Positions {
		pos[i] = f64(p)
	}
	edges := meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	type link struct{ e, v int }
	adj := make([][]link, nv)
	for e, ev := range edges {
		if ev[0] == ev[1] {
			continue
		}
		adj[ev[0]] = append(adj[ev[0]], link{e, int(ev[1])})
		adj[ev[1]] = append(adj[ev[1]], link{e, int(ev[0])})
	}

	// Walk each part depth first from its root, taking the edges in reverse order as Blender does: each edge's frame, the direction it is walked in and each vertex's incoming edge.
	edgeFrame := make([]skinFrame, len(edges))
	walked := make([]bool, len(edges))
	// The vertex each edge is walked from.
	from := make([]int, len(edges))
	inEdge := make([]int, nv)
	seen := make([]bool, nv)
	isRoot := make([]bool, nv)
	// The edge that closes a loop back onto a root, -1 for none.
	closing := make([]int, nv)
	// The edges that close a loop, walked onto a vertex already reached.
	closes := make([]bool, len(edges))
	for i := range inEdge {
		inEdge[i], closing[i] = -1, -1
	}
	dir := func(e int) vec3 {
		u, v := from[e], int(edges[e][0])+int(edges[e][1])-from[e]
		return norm3(sub3(pos[v], pos[u]))
	}
	for root := range nv {
		if seen[root] || len(adj[root]) == 0 || !skin[root].root {
			continue
		}
		isRoot[root] = true
		seen[root] = true
		type step struct{ e, from int }
		var stack []step
		for _, l := range adj[root] {
			stack = append(stack, step{l.e, root})
		}
		for len(stack) > 0 {
			s := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if walked[s.e] {
				continue
			}
			walked[s.e], from[s.e] = true, s.from
			to := int(edges[s.e][0]) + int(edges[s.e][1]) - s.from
			d := dir(s.e)
			if in := inEdge[s.from]; in >= 0 && len(adj[s.from]) < 3 {
				edgeFrame[s.e] = edgeFrame[in].turn(dir(in), d)
			} else {
				edgeFrame[s.e] = rootFrame(d)
			}
			if seen[to] {
				closes[s.e] = true
				if isRoot[to] {
					closing[to] = s.e
				}
				continue
			}
			seen[to] = true
			inEdge[to] = s.e
			for _, l := range adj[to] {
				if !walked[l.e] {
					stack = append(stack, step{l.e, to})
				}
			}
		}
	}
	for v := range nv {
		if len(adj[v]) > 0 && !seen[v] {
			return nil, errors.New("a part of the mesh has no root vertex, which Blender skins as degenerate faces")
		}
	}

	out := &blend.Mesh{Name: m.Name, Materials: m.Materials}
	addRing := func(at vec3, f skinFrame, r [2]float64) skinRing {
		ring := skinRing{int32(len(out.Positions)), at, f, r}
		for _, c := range ringCorners {
			out.Positions = append(out.Positions, f32(add3(at, add3(scale3(f.a, c[0]*r[0]), scale3(f.b, c[1]*r[1])))))
		}
		return ring
	}
	face := func(vs ...int32) {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, vs...)
	}
	ringPos := func(r skinRing) [4]vec3 {
		var c [4]vec3
		for i := range c {
			c[i] = f64(out.Positions[r.first+int32(i)])
		}
		return c
	}
	// tube joins ring a to ring b, b further along the walk, a's corner i to b's corner (shift ± i) mod 4, the minus when flip.
	tube := func(a, b skinRing, shift int, flip bool) {
		bi := func(i int) int32 {
			if flip {
				return b.first + int32((shift-i+8)%4)
			}
			return b.first + int32((i+shift)%4)
		}
		// A ring's corners run clockwise about the cross product of its frame's axes, so the faces face out when that of ring a points towards ring b and are turned round when it points back.
		inward := dot3(cross3(a.f.a, a.f.b), sub3(b.at, a.at)) < 0
		for i := range 4 {
			if inward {
				face(a.first+int32(i), a.first+int32((i+1)%4), bi(i+1), bi(i))
			} else {
				face(bi(i), bi(i+1), a.first+int32((i+1)%4), a.first+int32(i))
			}
		}
	}

	// The rings of each vertex, in vertex order, and the faces that close or join them.
	vertexRing := make([]skinRing, nv)
	// A hub's or two-edged root's ring set back along each of its edges.
	hubRings := make([]map[int]skinRing, nv)
	for v := range nv {
		s := skin[v]
		switch n := len(adj[v]); {
		case n == 0:
			h := s.avg()
			first := int32(len(out.Positions))
			for _, z := range []float64{h, -h} {
				for _, c := range ringCorners {
					out.Positions = append(out.Positions, f32(add3(pos[v], vec3{c[0] * s.r[0], c[1] * s.r[1], z})))
				}
			}
			q := func(a, b, c, d int32) { face(first+a, first+b, first+c, first+d) }
			q(0, 1, 5, 4)
			q(1, 2, 6, 5)
			q(2, 3, 7, 6)
			q(3, 0, 4, 7)
			q(3, 2, 1, 0)
			q(4, 5, 6, 7)
		case n == 1:
			// An end: a ring across its edge, capped facing away from the edge.
			vertexRing[v] = addRing(pos[v], edgeFrame[adj[v][0].e], s.r)
			r := vertexRing[v].first
			c := ringPos(vertexRing[v])
			if dot3(cross3(sub3(c[2], c[0]), sub3(c[3], c[1])), sub3(pos[adj[v][0].v], pos[v])) < 0 {
				face(r, r+1, r+2, r+3)
			} else {
				face(r+3, r+2, r+1, r)
			}
		case n == 2 && isRoot[v] && closing[v] >= 0:
			// A root on a loop: its frame turned to the mean of the loop's edges.
			out0 := adj[v][0].e
			if from[out0] != v || out0 == closing[v] {
				out0 = adj[v][1].e
			}
			din, dout := dir(closing[v]), dir(out0)
			vertexRing[v] = addRing(pos[v], edgeFrame[out0].turn(dout, bisector(din, dout)), s.r)
		case n == 2 && !isRoot[v]:
			e := inEdge[v]
			var next int
			for _, l := range adj[v] {
				if l.e != e {
					next = l.e
				}
			}
			din, dout := dir(e), dir(next)
			if from[next] != v {
				dout = scale3(dir(next), -1)
			}
			vertexRing[v] = addRing(pos[v], edgeFrame[e].turn(din, bisector(din, dout)), s.r)
		case n > 2:
			// A branch: the hull of the rings nearest it on its edges, made once they are.
			continue
		default:
			// A two-edged root: a ring set back along each edge by the mean radius, joined to each other.
			hubRings[v] = map[int]skinRing{}
			for _, l := range adj[v] {
				d := norm3(sub3(pos[l.v], pos[v]))
				f := edgeFrame[l.e]
				if from[l.e] != v {
					f = edgeFrame[l.e].turn(dir(l.e), d)
				}
				hubRings[v][l.e] = addRing(add3(pos[v], scale3(d, s.avg())), f, s.r)
			}
			// The two rings join as the first ring's frame, turned from its edge to the other, meets the second.
			a, b := hubRings[v][adj[v][0].e], hubRings[v][adj[v][1].e]
			f := a.f.turn(norm3(sub3(a.at, pos[v])), norm3(sub3(b.at, pos[v])))
			var want, got [4]vec3
			c := ringPos(b)
			for i, k := range ringCorners {
				want[i] = add3(scale3(f.a, k[0]*s.r[0]), scale3(f.b, k[1]*s.r[1]))
				got[i] = sub3(c[i], b.at)
			}
			shift, flip := pairRings(want, got)
			tube(a, b, shift, flip)
		}
	}
	branch := func(v int) bool { return len(adj[v]) > 2 }
	// The ring nearest each branch along each of its edges.
	nearest := make([]map[int]skinRing, nv)

	// The rings along each edge and the tubes between them, from the edge's first vertex.
	for e, ev := range edges {
		if ev[0] == ev[1] {
			continue
		}
		u, v := int(ev[0]), int(ev[1])
		end := func(x int) skinRing {
			if hubRings[x] != nil {
				return hubRings[x][e]
			}
			return vertexRing[x]
		}
		ru, rv := skin[u].avg(), skin[v].avg()
		L := len3(sub3(pos[v], pos[u]))
		n := 1
		if ru+rv > 0 {
			// In float32, as Blender divides, so that an edge a whole number of radii long gets its last segment.
			n = 1 + int(math.Floor(float64(float32(L)/(float32(ru)+float32(rv)))))
		}
		k := 1.0
		if ru > 0 {
			k = (ru + rv) / (2 * ru)
		}
		var rings []skinRing
		if !branch(u) {
			rings = append(rings, end(u))
		}
		for i := 1; i < n; i++ {
			s := math.Pow(float64(i)/float64(n), k)
			var r [2]float64
			for c := range 2 {
				r[c] = skin[u].r[c] + s*(skin[v].r[c]-skin[u].r[c])
			}
			rings = append(rings, addRing(add3(pos[u], scale3(sub3(pos[v], pos[u]), s)), edgeFrame[e], r))
		}
		if !branch(v) {
			rings = append(rings, end(v))
		}
		if len(rings) == 0 {
			return nil, fmt.Errorf("the branches at vertices %d and %d are joined by an edge too short for a ring", u, v)
		}
		for x, r := range [2]skinRing{rings[0], rings[len(rings)-1]} {
			if w := [2]int{u, v}[x]; branch(w) {
				if nearest[w] == nil {
					nearest[w] = map[int]skinRing{}
				}
				nearest[w][e] = r
			}
		}
		// Faces wind by the walk: reverse the rings when the edge was walked from its second vertex.
		forward := from[e] == u
		for i := 0; i+1 < len(rings); i++ {
			a, b := rings[i], rings[i+1]
			if !forward {
				a, b = b, a
			}
			// A ring whose frame was not carried along this edge, at a hub, a two-edged root or across the edge that closes a loop, is matched by position.
			shift, flip := 0, false
			if closes[e] || (i == 0 && hubRings[u] != nil) || (i+2 == len(rings) && hubRings[v] != nil) {
				shift, flip = pairRings(ringPos(a), ringPos(b))
			}
			tube(a, b, shift, flip)
		}
	}
	symmetry := md.Value.Int("symmetry_axes")
	smoothing := md.Value.Float("branch_smoothing")
	merged := map[int32]int32{}
	for v := range nv {
		if !branch(v) {
			continue
		}
		var rings []skinRing
		for _, l := range adj[v] {
			rings = append(rings, nearest[v][l.e])
		}
		corners := mergeBranchCorners(out, rings, merged)
		if err := branchHull(out, corners, symmetry, smoothing, face); err != nil {
			return nil, fmt.Errorf("the branch at vertex %d: %w", v, err)
		}
	}
	if len(out.CornerVerts) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	if len(merged) > 0 {
		dropMerged(out, merged)
	}
	out.Edges = meshEdges(out.CornerVerts, out.FaceOffsets, nil)
	if md.Value.Int("flag")&skinSmooth == 0 && out.Faces() > 0 {
		out.SharpFaces = make([]bool, out.Faces())
		for f := range out.SharpFaces {
			out.SharpFaces[f] = true
		}
	}
	return out, nil
}

// mergeBranchCorners returns the corners of a branch's rings, merging pairs of corners of two rings that lie nearer each other than the mean of the rings' mean radii into one at their midpoint, nearest pairs first and each corner at most once, the second recorded in merged as the first; Blender merges them so before it joins the rings by their hull.
func mergeBranchCorners(out *blend.Mesh, rings []skinRing, merged map[int32]int32) [][4]int32 {
	at := func(v int32) vec3 { return f64(out.Positions[v]) }
	cs := make([][4]int32, len(rings))
	for i, r := range rings {
		for c := range int32(4) {
			cs[i][c] = r.first + c
		}
	}
	type pair struct {
		p, q int32
		d    float64
	}
	var pairs []pair
	for i := range rings {
		for j := i + 1; j < len(rings); j++ {
			limit := (rings[i].r[0] + rings[i].r[1] + rings[j].r[0] + rings[j].r[1]) / 4
			for _, p := range cs[i] {
				for _, q := range cs[j] {
					if d := len3(sub3(at(p), at(q))); d < limit {
						pairs = append(pairs, pair{p, q, d})
					}
				}
			}
		}
	}
	// The nearest pairs first, each corner merged once.
	slices.SortStableFunc(pairs, func(x, y pair) int { return cmp.Compare(x.d, y.d) })
	done := map[int32]bool{}
	for _, pr := range pairs {
		if done[pr.p] || done[pr.q] {
			continue
		}
		done[pr.p], done[pr.q] = true, true
		out.Positions[pr.p] = f32(scale3(add3(at(pr.p), at(pr.q)), 0.5))
		merged[pr.q] = pr.p
		for k := range cs {
			for c := range cs[k] {
				if cs[k][c] == pr.q {
					cs[k][c] = pr.p
				}
			}
		}
	}
	return cs
}

// dropMerged removes the vertices merged records as merged into others, the faces taking those in their place and the vertices after them renumbered.
func dropMerged(out *blend.Mesh, merged map[int32]int32) {
	keep := func(v int32) int32 {
		for {
			w, ok := merged[v]
			if !ok {
				return v
			}
			v = w
		}
	}
	index := make([]int32, len(out.Positions))
	var pos [][3]float32
	for v := range out.Positions {
		if _, ok := merged[int32(v)]; ok {
			continue
		}
		index[v] = int32(len(pos))
		pos = append(pos, out.Positions[v])
	}
	for i, v := range out.CornerVerts {
		out.CornerVerts[i] = index[keep(v)]
	}
	out.Positions = pos
}

// bisector is the unit direction halfway between unit directions a and b, or b when they point opposite ways.
func bisector(a, b vec3) vec3 {
	if n := add3(a, b); len3(n) > 1e-9 {
		return norm3(n)
	}
	return b
}

// pairRings returns how the corners b follow the corners a, a's corner i matching b's corner (shift ± i) mod 4, the minus when flip: the pairing with the least total distance.
func pairRings(a, b [4]vec3) (int, bool) {
	best, bestShift, bestFlip := math.Inf(1), 0, false
	for _, flip := range []bool{false, true} {
		for shift := range 4 {
			d := 0.0
			for i := range 4 {
				j := (i + shift) % 4
				if flip {
					j = (shift - i + 8) % 4
				}
				d += len3(sub3(a[i], b[j]))
			}
			if d < best-1e-12 {
				best, bestShift, bestFlip = d, shift, flip
			}
		}
	}
	return bestShift, bestFlip
}

// branchHull joins a branch's rings, four corners each, by their convex hull, but for the triangles across one ring. It then joins pairs of triangles into quads, those nearest square first: by the least sum of their corners' departures from right angles, but not across a plane of symmetry, X = 0, Y = 0 or Z = 0 by the bits of symmetry, unless the quad is its own mirror image. Branch smoothing then moves each corner by smoothing/2 of the way to the mean of it and its neighbours on the joined faces.
func branchHull(out *blend.Mesh, ringCorners [][4]int32, symmetry int64, smoothing float64, face func(vs ...int32)) error {
	// Corners merged across rings are one point of the hull, on each of their rings.
	var corners []int32
	rings := map[int32][]int{}
	for r, rc := range ringCorners {
		for _, c := range rc {
			if rings[c] == nil {
				corners = append(corners, c)
			}
			rings[c] = append(rings[c], r)
		}
	}
	pts := make([]cadcore.Vec3, len(corners))
	for i, c := range corners {
		p := f64(out.Positions[c])
		pts[i] = cadcore.Vec3{X: p[0], Y: p[1], Z: p[2]}
	}
	hullTris, err := cadcore.QuickHull(pts)
	if err != nil {
		return err
	}
	var tris [][3]int32
	for _, t := range hullTris {
		a, b, c := corners[t[0]], corners[t[1]], corners[t[2]]
		if slices.ContainsFunc(rings[a], func(r int) bool { return slices.Contains(rings[b], r) && slices.Contains(rings[c], r) }) {
			continue
		}
		tris = append(tris, [3]int32{a, b, c})
	}
	at := func(v int32) vec3 { return f64(out.Positions[v]) }
	// The quad two triangles sharing an edge make, wound as the first.
	quad := func(a, b [3]int32) ([4]int32, bool) {
		for i := range 3 {
			s1, s2 := a[(i+1)%3], a[(i+2)%3]
			for j := range 3 {
				if b[j] == s2 && b[(j+1)%3] == s1 {
					return [4]int32{a[i], s1, b[(j+2)%3], s2}, true
				}
			}
		}
		return [4]int32{}, false
	}
	type pair struct {
		a, b  int
		q     [4]int32
		error float64
	}
	var pairs []pair
	for i := range tris {
		for j := i + 1; j < len(tris); j++ {
			q, ok := quad(tris[i], tris[j])
			if !ok || !symmetric(q, at, symmetry) {
				continue
			}
			e := 0.0
			for k := range 4 {
				p, c, n := at(q[(k+3)%4]), at(q[k]), at(q[(k+1)%4])
				e += math.Abs(angle3(sub3(p, c), sub3(n, c)) - math.Pi/2)
			}
			pairs = append(pairs, pair{i, j, q, e})
		}
	}
	slices.SortStableFunc(pairs, func(x, y pair) int { return cmp.Compare(x.error, y.error) })
	used := make([]bool, len(tris))
	var faces [][]int32
	for _, p := range pairs {
		if used[p.a] || used[p.b] {
			continue
		}
		used[p.a], used[p.b] = true, true
		faces = append(faces, p.q[:])
	}
	for i, t := range tris {
		if !used[i] {
			faces = append(faces, t[:])
		}
	}
	if smoothing != 0 {
		in := map[int32]bool{}
		for _, c := range corners {
			in[c] = true
		}
		near := map[int32]map[int32]bool{}
		for _, f := range faces {
			for i, v := range f {
				if near[v] == nil {
					near[v] = map[int32]bool{}
				}
				for _, w := range []int32{f[(i+1)%len(f)], f[(i+len(f)-1)%len(f)]} {
					if in[w] {
						near[v][w] = true
					}
				}
			}
		}
		moved := make([]vec3, len(corners))
		for i, c := range corners {
			sum, n := at(c), 1.0
			// The neighbours add up in vertex order, so the sum rounds the same way on every run.
			for _, w := range slices.Sorted(maps.Keys(near[c])) {
				sum = add3(sum, at(w))
				n++
			}
			moved[i] = add3(at(c), scale3(sub3(scale3(sum, 1/n), at(c)), smoothing/2))
		}
		for i, c := range corners {
			out.Positions[c] = f32(moved[i])
		}
	}
	for _, f := range faces {
		face(f...)
	}
	return nil
}

// symmetric reports whether quad q may be joined under the planes of symmetry: it lies on one side of each, or is its own mirror image across it.
func symmetric(q [4]int32, at func(int32) vec3, symmetry int64) bool {
	const eps = 1e-6
	for a := range 3 {
		if symmetry&(1<<a) == 0 {
			continue
		}
		below, above := false, false
		for _, v := range q {
			below = below || at(v)[a] < -eps
			above = above || at(v)[a] > eps
		}
		if !below || !above {
			continue
		}
		for _, v := range q {
			m := at(v)
			m[a] = -m[a]
			if !slices.ContainsFunc(q[:], func(w int32) bool { return len3(sub3(at(w), m)) < eps }) {
				return false
			}
		}
	}
	return true
}

// skinVertices reads each vertex's skin radii and root flag from the mesh's skin layer.
func skinVertices(m *blend.Mesh) ([]skinVertex, error) {
	v := m.Value
	if !v.Valid() {
		return nil, errors.New("the mesh has no skin vertex layer")
	}
	f := v.File()
	cd := v.Sub("vdata", "vert_data")
	lb := cd.Deref("layers")
	if lb == nil {
		return nil, errors.New("the mesh has no skin vertex layer")
	}
	for i, l := range f.Elems(lb) {
		if i >= int(cd.Int("totlayer")) {
			break
		}
		b := l.Deref("data")
		if b == nil || f.SDNA.Structs[b.SDNAIndex].Name != "MVertSkin" {
			continue
		}
		elems := f.Elems(b)
		if len(elems) != len(m.Positions) {
			return nil, fmt.Errorf("skin data for %d vertices on a mesh of %d", len(elems), len(m.Positions))
		}
		out := make([]skinVertex, len(elems))
		for i, e := range elems {
			r := e.Floats("radius")
			if len(r) >= 2 {
				out[i].r = [2]float64{r[0], r[1]}
			}
			out[i].root = e.Int("flag")&skinRoot != 0
		}
		return out, nil
	}
	return nil, errors.New("the mesh has no skin vertex layer")
}

// angle3 is the angle between a and b.
func angle3(a, b vec3) float64 { return math.Atan2(len3(cross3(a, b)), dot3(a, b)) }
