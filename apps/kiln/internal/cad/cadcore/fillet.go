package cadcore

import (
	"fmt"
	"math"
	"slices"
)

// filletSweep rounds the selected edges of m, which must form chains or loops along which each vertex has at most two selected edges, the way a ball of radius r rolled along them would, for seams such as the one where a boolean joined two cylinders: there the faces on either side of the seam are fragments of all sizes, so Bevel's per-edge setbacks clamp to the smallest of them and its corners degenerate. At each seam vertex the ball touches the tangent planes of the faces on either side; its arc between the contact points, swept along the seam, is the fillet's surface. The swept solid reaches past the contact points along each plane and below it, so it crosses the part's faceted surface at an angle instead of touching it, and a concave seam is filled by union with it, a convex one rounded by subtracting it.
func filletSweep(m *PolyMesh, edges []EdgeKey, r float64, segs int) (*PolyMesh, int, error) {
	if segs < 2 {
		return nil, 0, fmt.Errorf("fillet: needs at least 2 segments")
	}
	type halfEdge struct{ a, b int }
	heFace := make(map[halfEdge]int, len(m.Faces)*4)
	for fi, f := range m.Faces {
		for i, a := range f.Verts {
			heFace[halfEdge{a, f.Verts[(i+1)%len(f.Verts)]}] = fi
		}
	}
	// An edge between coplanar faces has nothing to round.
	var sel []EdgeKey
	for _, e := range edges {
		fl, okL := heFace[halfEdge{e.A, e.B}]
		fr, okR := heFace[halfEdge{e.B, e.A}]
		if okL && okR && m.FaceNormalArea(m.Faces[fl].Verts).Norm().Dot(m.FaceNormalArea(m.Faces[fr].Verts).Norm()) > bevelFlatCos {
			continue
		}
		sel = append(sel, e)
	}
	if len(sel) == 0 {
		return nil, 0, fmt.Errorf("fillet: no edge to round")
	}
	nbr := make(map[int][]int)
	for _, e := range sel {
		nbr[e.A] = append(nbr[e.A], e.B)
		nbr[e.B] = append(nbr[e.B], e.A)
	}
	var verts []int
	for v, ns := range nbr {
		if len(ns) > 2 {
			return nil, 0, fmt.Errorf("fillet: vertex at %v joins %d selected edges", m.Verts[v], len(ns))
		}
		verts = append(verts, v)
	}
	slices.Sort(verts)

	// Walk each chain from an end, or each loop from its lowest vertex, in vertex order so the result is deterministic.
	type chain struct {
		v      []int
		closed bool
	}
	var chains []chain
	used := make(map[int]bool)
	walk := func(start int) chain {
		c := chain{v: []int{start}}
		used[start] = true
		prev, cur := -1, start
		for {
			next := -1
			for _, n := range nbr[cur] {
				if n != prev && !used[n] {
					next = n
					break
				}
			}
			if next < 0 {
				c.closed = len(c.v) > 2 && slices.Contains(nbr[cur], start)
				return c
			}
			used[next] = true
			c.v = append(c.v, next)
			prev, cur = cur, next
		}
	}
	for _, v := range verts {
		if len(nbr[v]) == 1 && !used[v] {
			chains = append(chains, walk(v))
		}
	}
	for _, v := range verts {
		if !used[v] {
			chains = append(chains, walk(v))
		}
	}

	out := m
	for _, c := range chains {
		tool, concave, err := filletChainSolid(m, c.v, c.closed, func(a, b int) (int, int, bool) {
			fl, okL := heFace[halfEdge{a, b}]
			fr, okR := heFace[halfEdge{b, a}]
			return fl, fr, okL && okR
		}, r, segs)
		if err != nil {
			return nil, 0, err
		}
		op := BoolUnion
		if !concave {
			op = BoolSubtract
		}
		if out, err = Boolean(out, tool, op); err != nil {
			return nil, 0, fmt.Errorf("fillet: %w", err)
		}
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.NonManifoldEdges > 0 || rep.OrientationErrors > 0 {
		return nil, 0, fmt.Errorf("fillet: produced non-manifold mesh (boundary=%d, nonManifold=%d, orientErr=%d)", rep.BoundaryEdges, rep.NonManifoldEdges, rep.OrientationErrors)
	}
	return out, len(sel), nil
}

// filletChainSolid returns the solid swept along one chain of seam vertices cv, whose consecutive vertices a, b have faces(a, b) on their left and right, and whether the seam is concave, so the solid is to be added rather than removed.
func filletChainSolid(m *PolyMesh, cv []int, closed bool, faces func(a, b int) (int, int, bool), r float64, segs int) (*PolyMesh, bool, error) {
	n := len(cv)
	norm := func(fi int) Vec3 { return m.FaceNormalArea(m.Faces[fi].Verts).Norm() }
	// The normals of the faces left and right of each vertex's seam edges.
	nL := make([]Vec3, n)
	nR := make([]Vec3, n)
	concaveVotes := 0
	edgesN := n - 1
	if closed {
		edgesN = n
	}
	for i := range edgesN {
		a, b := cv[i], cv[(i+1)%n]
		fl, fr, ok := faces(a, b)
		if !ok {
			return nil, false, fmt.Errorf("fillet: edge at %v is open", m.Verts[a])
		}
		l, rr := norm(fl), norm(fr)
		for _, j := range [2]int{i, (i + 1) % n} {
			nL[j] = nL[j].Add(l)
			nR[j] = nR[j].Add(rr)
		}
		// The seam is concave where the right face rises above the left face's plane.
		if m.faceCentroid(fr).Sub(m.Verts[a]).Dot(l) > 0 {
			concaveVotes++
		} else {
			concaveVotes--
		}
	}
	concave := concaveVotes > 0
	if concaveVotes != edgesN && concaveVotes != -edgesN {
		return nil, false, fmt.Errorf("fillet: the seam at %v is concave in places and convex in others", m.Verts[cv[0]])
	}
	s := 1.0
	if !concave {
		s = -1
	}
	reach, depth := 0.5*r, 0.3*r
	solid := NewPolyMesh()
	ring := segs + 4
	for i, v := range cv {
		q := m.Verts[v]
		a, b := nL[i].Norm(), nR[i].Norm()
		cosT := a.Dot(b)
		if cosT > 1-1e-6 || cosT < -1+1e-3 {
			return nil, false, fmt.Errorf("fillet: the faces at %v meet too flat or too sharp to round", q)
		}
		c := q.Add(a.Add(b).Scale(s * r / (1 + cosT)))
		pA, pB := c.Sub(a.Scale(s*r)), c.Sub(b.Scale(s*r))
		// The section runs from past A's contact point, over the ball's arc, to past B's and back through the seam, inside the part when concave and outside it when convex.
		tA, tB := pA.Sub(q).Norm(), pB.Sub(q).Norm()
		solid.AddVert(pA.Add(tA.Scale(reach)).Sub(a.Scale(s * depth)))
		phi := math.Acos(math.Max(-1, math.Min(1, cosT)))
		u0, u1 := a.Scale(-s), b.Scale(-s)
		for k := range segs + 1 {
			t := float64(k) / float64(segs)
			d := u0.Scale(math.Sin((1 - t) * phi)).Add(u1.Scale(math.Sin(t * phi))).Scale(1 / math.Sin(phi))
			solid.AddVert(c.Add(d.Scale(r)))
		}
		solid.AddVert(pB.Add(tB.Scale(reach)).Sub(b.Scale(s * depth)))
		solid.AddVert(q.Sub(a.Add(b).Norm().Scale(s * depth)))
	}
	sections := n
	if !closed {
		sections = n - 1
	}
	for i := range sections {
		j := (i + 1) % n
		for k := range ring {
			k1 := (k + 1) % ring
			solid.AddFace([]int{i*ring + k, i*ring + k1, j*ring + k1, j*ring + k}, "bevel", true)
		}
	}
	if !closed {
		first := make([]int, ring)
		last := make([]int, ring)
		for k := range ring {
			first[ring-1-k] = k
			last[k] = (n-1)*ring + k
		}
		solid.AddFace(first, "bevel", true)
		solid.AddFace(last, "bevel", true)
	}
	if solid.CheckTopology().Volume < 0 {
		for fi := range solid.Faces {
			slices.Reverse(solid.Faces[fi].Verts)
		}
	}
	// Only the arc is ever seen; the rest of the solid lies inside the part, or outside it when cut away.
	for fi, f := range solid.Faces {
		solid.Faces[fi].Smooth = len(f.Verts) == 4 && f.Verts[0]%ring > 0 && f.Verts[0]%ring <= segs
	}
	res, err := resolveSelfCrossings(solid)
	if err != nil {
		return nil, false, fmt.Errorf("fillet: the rounding sweep crosses itself where the seam bends tighter than its radius: %w", err)
	}
	return res, concave, nil
}
