package cadcore

import (
	"fmt"
)

// SubsurfOptions configures crease-aware Catmull-Clark subdivision.
type SubsurfOptions struct {
	Levels int  // subdivision iterations in [1, 4]
	Crease bool // preserve PolyMesh.SharpEdges crease weights
	Smooth bool // mark output faces smooth (sharp edges still split normals)
}

// Subsurf applies crease-aware Catmull-Clark subdivision (DeRose-Kass-Truong
// semi-sharp rules) to m, returning a new watertight quad-only PolyMesh.
func Subsurf(m *PolyMesh, opts SubsurfOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("subsurf: empty mesh")
	}
	if opts.Levels < 1 || opts.Levels > 4 {
		return nil, fmt.Errorf("subsurf: levels must be in [1, 4], got %d", opts.Levels)
	}
	cur := m.Clone()
	for range opts.Levels {
		next, err := catmullClarkStep(cur, opts.Crease, opts.Smooth)
		if err != nil {
			return nil, err
		}
		cur = next
	}
	return cur, nil
}

func catmullClarkStep(m *PolyMesh, keepCrease, smooth bool) (*PolyMesh, error) {
	adj := buildAdjacency(m)

	// 1. Face points: centroid of each face.
	facePt := make([]Vec3, len(m.Faces))
	for fi, f := range m.Faces {
		var sum Vec3
		for _, vi := range f.Verts {
			sum = sum.Add(m.Verts[vi])
		}
		facePt[fi] = sum.Scale(1.0 / float64(len(f.Verts)))
	}

	// 2. Edge points: smooth or crease-blended.
	edgePt := make(map[EdgeKey]Vec3, len(adj.edges))
	edgeMid := make(map[EdgeKey]Vec3, len(adj.edges))
	vertEdges := make([][]EdgeKey, len(m.Verts))
	vertFaces := make([][]int, len(m.Verts))

	for fi, f := range m.Faces {
		for _, vi := range f.Verts {
			vertFaces[vi] = append(vertFaces[vi], fi)
		}
	}

	for _, ek := range adj.edges {
		pA, pB := m.Verts[ek.A], m.Verts[ek.B]
		mid := pA.Add(pB).Scale(0.5)
		edgeMid[ek] = mid
		vertEdges[ek.A] = append(vertEdges[ek.A], ek)
		vertEdges[ek.B] = append(vertEdges[ek.B], ek)

		inc := adj.edgeFaces[ek]
		w := 0.0
		if keepCrease {
			w = m.EdgeCrease(ek.A, ek.B)
		}
		if len(inc) != 2 || w >= 1.0 {
			edgePt[ek] = mid
		} else {
			epSmooth := pA.Add(pB).Add(facePt[inc[0]]).Add(facePt[inc[1]]).Scale(0.25)
			if w <= 0 {
				edgePt[ek] = epSmooth
			} else {
				edgePt[ek] = epSmooth.Lerp(mid, w)
			}
		}
	}

	// 3. Updated original vertex positions using smooth / crease / corner rules.
	newVerts := make([]Vec3, len(m.Verts))
	for vi, p := range m.Verts {
		incF := vertFaces[vi]
		incE := vertEdges[vi]
		if len(incF) == 0 || len(incE) == 0 {
			newVerts[vi] = p
			continue
		}

		// Smooth Catmull-Clark position: (Q + 2*R + (n-3)*P) / n
		var qSum, rSum Vec3
		for _, fi := range incF {
			qSum = qSum.Add(facePt[fi])
		}
		Q := qSum.Scale(1.0 / float64(len(incF)))

		var sharpNeighbors []int
		var sharpWeightSum float64
		for _, ek := range incE {
			rSum = rSum.Add(edgeMid[ek])
			if keepCrease {
				w := m.EdgeCrease(ek.A, ek.B)
				if w > 0 {
					other := ek.A
					if other == vi {
						other = ek.B
					}
					sharpNeighbors = append(sharpNeighbors, other)
					sharpWeightSum += w
				}
			}
		}
		R := rSum.Scale(1.0 / float64(len(incE)))
		n := float64(len(incE))
		pSmooth := Q.Add(R.Scale(2.0)).Add(p.Scale(n - 3.0)).Scale(1.0 / n)

		switch {
		case len(sharpNeighbors) < 2:
			newVerts[vi] = pSmooth
		case len(sharpNeighbors) == 2:
			// Crease rule: (u1 + 6*P + u2) / 8
			pCrease := m.Verts[sharpNeighbors[0]].Add(p.Scale(6.0)).Add(m.Verts[sharpNeighbors[1]]).Scale(0.125)
			avgW := sharpWeightSum / 2.0
			if avgW >= 1.0 {
				newVerts[vi] = pCrease
			} else {
				newVerts[vi] = pSmooth.Lerp(pCrease, avgW)
			}
		default:
			// Corner rule (>= 3 incident crease edges): pin at P.
			avgW := sharpWeightSum / float64(len(sharpNeighbors))
			if avgW >= 1.0 {
				newVerts[vi] = p
			} else {
				newVerts[vi] = pSmooth.Lerp(p, avgW)
			}
		}
	}

	// 4. Assemble new PolyMesh deterministically.
	out := NewPolyMesh()
	// Original vertices occupy indices [0, len(m.Verts)).
	out.Verts = append(out.Verts, newVerts...)

	// Face points in face order.
	faceVertIdx := make([]int, len(m.Faces))
	for fi := range m.Faces {
		faceVertIdx[fi] = out.AddVert(facePt[fi])
	}

	// Edge points in sorted edge order.
	edgeVertIdx := make(map[EdgeKey]int, len(adj.edges))
	for _, ek := range adj.edges {
		ev := out.AddVert(edgePt[ek])
		edgeVertIdx[ek] = ev
		if keepCrease {
			if w := m.EdgeCrease(ek.A, ek.B); w > 0 {
				out.SetEdgeSharp(ek.A, ev, w)
				out.SetEdgeSharp(ev, ek.B, w)
			}
		}
	}

	// Emit one quad per face corner.
	for fi, f := range m.Faces {
		nv := len(f.Verts)
		fv := faceVertIdx[fi]
		for i := range nv {
			vCurr := f.Verts[i]
			vNext := f.Verts[(i+1)%nv]
			vPrev := f.Verts[(i+nv-1)%nv]
			eNext := edgeVertIdx[MakeEdgeKey(vCurr, vNext)]
			ePrev := edgeVertIdx[MakeEdgeKey(vPrev, vCurr)]
			idx := out.AddFace([]int{vCurr, eNext, fv, ePrev}, f.Tag, smooth)
			out.Faces[idx].Material = f.Material
		}
	}

	return out, nil
}
