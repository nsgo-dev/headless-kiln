package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// vpatch is a corner patch built from sector grids (bevel_vmesh.go): its vertex of b.out by each grid key, the corners about its vertex in the order its boundary runs, the original edge each run crosses, its faces by key, and the source face of each sector.
type vpatch struct {
	n      int
	ids    map[[3]int]int32
	order  []int32
	cross  [][2]int32
	faces  [][][3]int
	source []int32
}

// buildPatches makes the corner patches of two or more segments that bevel_vmesh.go builds, before any face is made, so that the bevels and faces that end on a patch take its boundary as their profile there: at each vertex where three or more bevelled edges meet, other than a corner of two segments the sphere patch closes (sphereCorner), and at each vertex a vertex bevel of two or more segments cuts off.
func (b *beveller) buildPatches(vcorners [][]int32) error {
	n := b.opts.Segments
	if n < 2 {
		return nil
	}
	b.vmesh = map[int32]*vpatch{}
	for v, cs := range vcorners {
		if mv := b.mitres[int32(v)]; mv != nil {
			if err := b.buildMitrePatch(int32(v), mv); err != nil {
				return err
			}
			continue
		}
		if len(cs) < 3 {
			continue
		}
		vertex := b.opts.VertexSlides != nil
		if !vertex {
			all := true
			for _, c := range cs {
				all = all && b.meet[b.at[c]]
			}
			if !all {
				continue
			}
		}
		order, err := b.around(int32(v), cs)
		if err != nil {
			return err
		}
		if !vertex && n == 2 && b.sphereCorner(int32(v), order) {
			continue
		}
		if err := b.buildPatch(int32(v), order, vertex); err != nil {
			return err
		}
	}
	return nil
}

// sphereCorner says whether the patch of two segments in patch closes vertex v's corner, its corners in order about it: all its offsets equal and its profiles sharing their centre.
func (b *beveller) sphereCorner(v int32, order []int32) bool {
	w0, _ := b.offset(order[0], v)
	for _, c := range order {
		wi, _ := b.offset(b.prev[c], v)
		wo, _ := b.offset(c, v)
		if math.Abs(wi-w0) > 1e-9*(1+w0) || math.Abs(wo-w0) > 1e-9*(1+w0) {
			return false
		}
	}
	var centre vec3
	for i, c := range order {
		d := order[(i+1)%len(order)]
		e := edgeKey(v, b.vert(b.prev[c]))
		o := b.pos[e[0]]
		dir := norm3(sub3(b.pos[e[1]], o))
		mid := add3(o, scale3(dir, dot3(sub3(b.position(b.at[c]), o), dir)))
		x := sub3(add3(b.position(b.at[c]), b.position(b.at[d])), mid)
		if i > 0 && len3(sub3(x, centre)) > 1e-6 {
			return false
		}
		centre = x
	}
	return true
}

// buildPatch makes the patch of vertex v, whose corners about it are order, and registers its boundary runs as the profiles between its corners. An edge bevel's patch corners are the points where its offsets meet in each face; a vertex bevel's are its new vertices on the vertex's edges, the corner of each run being the vertex itself, in the face holding both its ends.
func (b *beveller) buildPatch(v int32, order []int32, vertex bool) error {
	n, s := b.opts.Segments, b.opts.Shape
	k := len(order)
	corner := func(c int32) int32 {
		if vertex {
			return b.slide[[2]int32{v, b.vert(b.next[c])}]
		}
		return b.at[c]
	}
	// The patch's corners wind round it as the faces about the vertex face.
	pts := make([]vec3, k)
	for i, c := range order {
		pts[i] = b.position(corner(c))
	}
	var ring, out vec3
	for i := range pts {
		ring = add3(ring, cross3(pts[i], pts[(i+1)%k]))
	}
	fn := faceNormals(b.m)
	for _, c := range order {
		out = add3(out, fn[b.face[c]])
	}
	if dot3(ring, out) < 0 {
		order = slices.Clone(order)
		slices.Reverse(order)
		slices.Reverse(pts)
	}
	ids := make([]int32, k)
	for i, c := range order {
		ids[i] = corner(c)
	}
	// Each run crosses the edge the faces of its two corners share, or for a vertex bevel lies in the face holding both its ends.
	cross := make([][2]int32, k)
	dirs := make([]vec3, k)
	for i, c := range order {
		d := order[(i+1)%k]
		if vertex {
			continue
		}
		shared := int32(-1)
		for _, x := range [2]int32{b.vert(b.prev[c]), b.vert(b.next[c])} {
			if x == b.vert(b.prev[d]) || x == b.vert(b.next[d]) {
				shared = x
			}
		}
		if shared < 0 {
			return fmt.Errorf("bevel: the faces about vertex %d do not share edges in turn", v)
		}
		cross[i] = edgeKey(v, shared)
		dirs[i] = norm3(sub3(b.pos[shared], b.pos[v]))
	}
	o := b.pos[v]
	var g vgrid
	var err error
	switch {
	case vertex:
		g, err = vmeshFallback(o, pts, func(N int) [][]vec3 {
			runs := make([][]vec3, k)
			for i := range k {
				runs[i] = profileRun(pts[i], pts[(i+1)%k], o, N, s)
			}
			return runs
		}, n, s)
	default:
		equal := true
		w0, _ := b.offset(order[0], v)
		for _, c := range order {
			wi, _ := b.offset(b.prev[c], v)
			wo, _ := b.offset(c, v)
			equal = equal && math.Abs(wi-w0) <= 1e-9*(1+w0) && math.Abs(wo-w0) <= 1e-9*(1+w0)
		}
		// Where its offsets differ, the profiles Blender bounds the patch with leave the equal-chord superellipse by a rule not reproduced: a box three times as long as it is wide, bevelled by Percent in two segments, has its runs' middles 5e-3 from it.
		if !equal {
			return errors.New("bevel: a corner patch whose offsets differ is not evaluated")
		}
		if isCubeCorner(dirs, equal) {
			g = cubePatch(o, pts, n, s)
			break
		}
		// Elsewhere each run's corner is the foot of the perpendicular from the middle of its ends onto the edge it crosses.
		g, err = vmeshFallback(o, pts, func(N int) [][]vec3 {
			runs := make([][]vec3, k)
			for i := range k {
				a, c := pts[i], pts[(i+1)%k]
				foot := add3(o, scale3(dirs[i], dot3(sub3(scale3(add3(a, c), 0.5), o), dirs[i])))
				runs[i] = profileRun(a, c, foot, N, s)
			}
			return runs
		}, n, s)
	}
	if err != nil {
		return fmt.Errorf("bevel: vertex %d: %w", v, err)
	}
	h := n / 2
	p := &vpatch{n: n, ids: map[[3]int]int32{}, order: order, cross: cross, faces: vmeshFaces(k, n)}
	key := func(i, j, q int) [3]int { return vmeshKey(k, h, n, i, j, q) }
	for i := range k {
		p.ids[key(i, 0, 0)] = ids[i]
		p.source = append(p.source, b.face[order[i]])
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
		run := make([]int32, n+1)
		for t := 0; t <= n; t++ {
			if t <= h {
				run[t] = p.ids[key(i, t, 0)]
			} else {
				run[t] = p.ids[key((i+1)%k, 0, n-t)]
			}
		}
		if run[0] > run[n] {
			run = slices.Clone(run)
			slices.Reverse(run)
		}
		b.profiles[[2]int32{run[0], run[n]}] = run
	}
	b.vmesh[v] = p
	return nil
}

// emitPatch adds the faces of vertex v's patch: each sector's quads take the attributes of the face its corner lies in, as do the strips between the sectors of an odd number of segments, and the face in their middle those of the vertex's first face (firstFace), each corner taking its values at its own point. A corner of Harden Normals takes the normal of the face a patch corner lies in, the mean of the bevel's faces either side of a point inside a profile, and the patch's faces' weighted by angle elsewhere. The patch's lines from its centre to the middles of its profiles are Bevelled.Mid's.
func (b *beveller) emitPatch(v int32, emit func([]int32, int32, int, []vec3, []int32)) {
	p := b.vmesh[v]
	k, h := len(p.order), p.n/2
	corners := map[int32]int32{}
	for i, c := range p.order {
		corners[p.ids[[3]int{i, 0, 0}]] = b.face[c]
	}
	boundary := map[int32]bool{}
	for i := range k {
		for j := 0; j <= h; j++ {
			boundary[p.ids[vmeshKey(k, h, p.n, i, j, 0)]] = true
			boundary[p.ids[vmeshKey(k, h, p.n, i, 0, j)]] = true
		}
	}
	nq := k * h * h
	for f, keys := range p.faces {
		vs := make([]int32, len(keys))
		for i, kk := range keys {
			vs[i] = p.ids[kk]
		}
		src := b.firstFace(v)
		switch {
		case f < nq:
			src = p.source[f/(h*h)]
		case f < nq+k*h:
			src = p.source[(f-nq)/h]
		}
		emit(vs, src, BevelVertexFace, nil, nil)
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
	for i := range k {
		var prof []int32
		for t := 0; t <= p.n; t++ {
			if t <= h {
				prof = append(prof, p.ids[vmeshKey(k, h, p.n, i, t, 0)])
			} else {
				prof = append(prof, p.ids[vmeshKey(k, h, p.n, (i+1)%k, 0, p.n-t)])
			}
		}
		b.patchEnds[v] = append(b.patchEnds[v], patchEnd{p.cross[i], prof})
		if p.n%2 == 0 {
			for q := range h {
				b.mid[edgeKey(p.ids[vmeshKey(k, h, p.n, i, h, q)], p.ids[vmeshKey(k, h, p.n, i, h, q+1)])] = true
			}
		}
	}
}
