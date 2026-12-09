package cad

import "slices"

// SelfIntersections counts the pairs of m's triangles that pass through each other and returns a point on the first such crossing. A closed mesh can be watertight and manifold yet cross itself, as a shell's inner wall does when it is offset past a rounded corner, and then it bounds no solid. Triangles sharing a vertex (welded by position) meet by construction and are never counted, nor are triangles that only touch. It runs at the normalized size of normScale, so its tolerances follow the mesh's size.
func (m *PolyMesh) SelfIntersections() (int, Vec3) {
	if len(m.Faces) == 0 {
		return 0, Vec3{}
	}
	s := normScale(m.Bounds())
	verts := m.Verts
	if s != 1 {
		verts = make([]Vec3, len(m.Verts))
		for i, p := range m.Verts {
			verts[i] = p.Scale(s)
		}
	}
	canon := m.weldedVerts()
	var tris []BVHTri
	var ids [][3]int
	for _, f := range m.Faces {
		for _, t := range m.triangulateFace(f.Verts) {
			p0, p1, p2 := verts[t[0]], verts[t[1]], verts[t[2]]
			n := p1.Sub(p0).Cross(p2.Sub(p0))
			if n.LenSq() < 1e-18 {
				continue
			}
			bb := EmptyBBox()
			bb.Expand(p0)
			bb.Expand(p1)
			bb.Expand(p2)
			tris = append(tris, BVHTri{V: [3]Vec3{p0, p1, p2}, Normal: n.Norm(), Bounds: bb, Index: len(tris)})
			ids = append(ids, [3]int{canon[t[0]], canon[t[1]], canon[t[2]]})
		}
	}
	bvh := NewTriBVH(tris)
	count := 0
	first := [2]int{-1, -1}
	bvh.selfOverlaps(1e-7, func(i, j int) {
		if i > j {
			i, j = j, i
		}
		if slices.ContainsFunc(ids[i][:], func(v int) bool { return slices.Contains(ids[j][:], v) }) {
			return
		}
		a, b := &tris[i], &tris[j]
		if !trisStrictlyCross(a.V, a.Normal, b.V, b.Normal) {
			return
		}
		count++
		if first[0] < 0 || i < first[0] || i == first[0] && j < first[1] {
			first = [2]int{i, j}
		}
	})
	if count == 0 {
		return 0, Vec3{}
	}
	a, b := &tris[first[0]], &tris[first[1]]
	seg, _ := intersectTriangles3D(a.V, a.Normal, b.V, b.Normal)
	return count, seg[0][0].Add(seg[0][1]).Scale(0.5 / s)
}

// selfOverlaps calls fn once for every unordered pair of distinct triangles whose bounds overlap within eps, visiting each pair of nodes once rather than in both orders as OverlapPairs(b) would.
func (b *TriBVH) selfOverlaps(eps float64, fn func(i, j int)) {
	if len(b.nodes) == 0 {
		return
	}
	type nodePair struct{ a, b int }
	stack := []nodePair{{0, 0}}
	for len(stack) > 0 {
		np := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		na, nb := &b.nodes[np.a], &b.nodes[np.b]
		if np.a == np.b {
			if na.left < 0 {
				for x := na.start; x < na.start+na.count; x++ {
					for y := x + 1; y < na.start+na.count; y++ {
						ti, tj := b.order[x], b.order[y]
						if boxesOverlap(b.tris[ti].Bounds, b.tris[tj].Bounds, eps) {
							fn(ti, tj)
						}
					}
				}
				continue
			}
			stack = append(stack, nodePair{na.left, na.left}, nodePair{na.right, na.right}, nodePair{na.left, na.right})
			continue
		}
		if !boxesOverlap(na.bounds, nb.bounds, eps) {
			continue
		}
		switch {
		case na.left < 0 && nb.left < 0:
			for x := na.start; x < na.start+na.count; x++ {
				ti := b.order[x]
				for y := nb.start; y < nb.start+nb.count; y++ {
					if tj := b.order[y]; boxesOverlap(b.tris[ti].Bounds, b.tris[tj].Bounds, eps) {
						fn(ti, tj)
					}
				}
			}
		case na.left < 0:
			stack = append(stack, nodePair{np.a, nb.left}, nodePair{np.a, nb.right})
		case nb.left < 0:
			stack = append(stack, nodePair{na.left, np.b}, nodePair{na.right, np.b})
		default:
			stack = append(stack, nodePair{na.left, nb.left}, nodePair{na.left, nb.right}, nodePair{na.right, nb.left}, nodePair{na.right, nb.right})
		}
	}
}
