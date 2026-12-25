package blendgen

import (
	"fmt"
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
	// groups are the groups of the sectors of a corner of bevelled edges, nil for the other patches, whose sectors take their values from source.
	groups []*bevelGroup
}

// buildPatches makes the corner patches of two or more segments that bevel_vmesh.go builds, before any face is made, so that the bevels and faces that end on a patch take its boundary as their profile there: at each vertex where three or more bevelled edges meet, and at each vertex a vertex bevel of two or more segments cuts off.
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
		if bv := b.about[int32(v)]; bv != nil {
			if len(bv.groups) > 2 {
				if err := b.buildCornerPatch(int32(v), bv); err != nil {
					return err
				}
			}
			continue
		}
		if len(cs) < 3 {
			continue
		}
		order, err := b.around(int32(v), cs)
		if err != nil {
			return err
		}
		if err := b.buildPatch(int32(v), order); err != nil {
			return err
		}
	}
	return nil
}

// buildPatch makes the patch that closes vertex v, cut off by a vertex bevel, whose corners about it are order: its corners are the new vertices on the vertex's edges, and the corner of each of its runs, which lie in the faces, the vertex itself.
func (b *beveller) buildPatch(v int32, order []int32) error {
	n, s := b.opts.Segments, b.opts.Shape
	k := len(order)
	// The patch's corners wind round it as the faces about the vertex face.
	corner := func(c int32) int32 { return b.slide[[2]int32{v, b.vert(b.next[c])}] }
	pts := make([]vec3, k)
	for i, c := range order {
		pts[i] = b.position(corner(c))
	}
	var ring, out vec3
	for i := range pts {
		ring = add3(ring, cross3(pts[i], pts[(i+1)%k]))
	}
	fn := b.normals()
	for _, c := range order {
		out = add3(out, fn[b.face[c]])
	}
	if dot3(ring, out) < 0 {
		order = slices.Clone(order)
		slices.Reverse(order)
		slices.Reverse(pts)
	}
	o := b.pos[v]
	g, err := vmeshFallback(o, pts, func(N int) [][]vec3 {
		runs := make([][]vec3, k)
		for i := range k {
			runs[i] = profileRun(pts[i], pts[(i+1)%k], o, N, s)
		}
		return runs
	}, n, s)
	if err != nil {
		return fmt.Errorf("bevel: vertex %d: %w", v, err)
	}
	p := &vpatch{n: n, ids: map[[3]int]int32{}, order: order, cross: make([][2]int32, k), faces: vmeshFaces(k, n)}
	ids := make([]int32, k)
	for i, c := range order {
		ids[i] = corner(c)
		p.source = append(p.source, b.face[c])
	}
	b.placePatch(v, p, g, ids)
	return nil
}

// emitPatch adds the faces of the patch of a vertex v that a vertex bevel cuts off or whose miters add points: each sector's quads take the attributes of the face its corner lies in, as do the strips between the sectors of an odd number of segments, and the face in their middle those of the vertex's first face (firstFace), each corner taking its values at its own point. A corner of Harden Normals takes the normal of the face a patch corner lies in, the mean of the bevel's faces either side of a point inside a profile, and the patch's faces' weighted by angle elsewhere. The patch's lines from its centre to the middles of its profiles are Bevelled.Mid's.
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
