package cad

import (
	"fmt"
	"math"
	"slices"
)

// BevelOptions configures multi-segment chamfer/fillet edge beveling.
type BevelOptions struct {
	Edges    EdgeSelector
	Width    float64 // offset distance along adjacent faces (> 0)
	Segments int     // number of profile segments (>= 1; 1 = flat chamfer, >= 2 = circular fillet)
	Clamp    bool    // clamp width so adjacent faces never invert
}

type bevelCornerKey struct {
	face int
	vert int
}

type bevelProfileKey struct {
	edge EdgeKey
	vert int
}

type bevelPatchFace struct {
	verts    []int
	material string
	smooth   bool
}

// Bevel bevels the selected edges of m with a multi-segment chamfer or
// circular-arc fillet, preserving watertightness, outward CCW winding,
// per-face tags/materials, and shading continuity.
func Bevel(m *PolyMesh, opts BevelOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("bevel: empty mesh")
	}
	if opts.Width <= 0 {
		return nil, fmt.Errorf("bevel: width must be positive, got %g", opts.Width)
	}
	segs := opts.Segments
	if segs <= 0 {
		segs = 1
	}

	selEdges := m.SelectEdges(opts.Edges)
	if len(selEdges) == 0 {
		return m.Clone(), nil
	}
	isSel := make(map[EdgeKey]bool, len(selEdges))
	for _, ek := range selEdges {
		isSel[ek] = true
	}

	// Build half-edge adjacency and verify closed manifold input.
	type halfEdge struct{ a, b int }
	heFace := make(map[halfEdge]int, len(m.Faces)*4)
	faceVertPos := make([]map[int]int, len(m.Faces))
	vertAnyFace := make([]int, len(m.Verts))
	for i := range vertAnyFace {
		vertAnyFace[i] = -1
	}
	for fi, f := range m.Faces {
		nv := len(f.Verts)
		faceVertPos[fi] = make(map[int]int, nv)
		for i := range nv {
			a, b := f.Verts[i], f.Verts[(i+1)%nv]
			heFace[halfEdge{a, b}] = fi
			faceVertPos[fi][a] = i
			if vertAnyFace[a] < 0 {
				vertAnyFace[a] = fi
			}
		}
	}

	// Clamp bevel width so no affected edge collapses or inverts.
	effWidth := opts.Width
	if opts.Clamp {
		maxW := math.Inf(1)
		for _, f := range m.Faces {
			nv := len(f.Verts)
			for i := range nv {
				vPrev := f.Verts[(i+nv-1)%nv]
				vCurr := f.Verts[i]
				vNext := f.Verts[(i+1)%nv]
				ePrev := MakeEdgeKey(vPrev, vCurr)
				eNext := MakeEdgeKey(vCurr, vNext)
				if isSel[ePrev] || isSel[eNext] {
					lPrev := m.Verts[vCurr].Sub(m.Verts[vPrev]).Len()
					lNext := m.Verts[vNext].Sub(m.Verts[vCurr]).Len()
					if !isSel[ePrev] && 0.45*lPrev < maxW {
						maxW = 0.45 * lPrev
					}
					if !isSel[eNext] && 0.45*lNext < maxW {
						maxW = 0.45 * lNext
					}
					if isSel[ePrev] && 0.45*lPrev < maxW {
						maxW = 0.45 * lPrev
					}
					if isSel[eNext] && 0.45*lNext < maxW {
						maxW = 0.45 * lNext
					}
				}
			}
		}
		if effWidth > maxW {
			effWidth = maxW
		}
	}
	if effWidth < 1e-9 || math.IsInf(effWidth, 0) {
		return nil, fmt.Errorf("bevel: effective width %g is too small after clamping", effWidth)
	}

	// Walk outward CCW cyclic fan of incident faces around each vertex.
	type fanItem struct {
		face     int
		prevVert int // vertex before v in face (edgePrev = (v, prevVert) lies between fan[j] and fan[j+1])
		nextVert int // vertex after v in face  (edgeNext = (v, nextVert) lies between fan[j-1] and fan[j])
		edgePrev EdgeKey
		edgeNext EdgeKey
	}
	vertFans := make([][]fanItem, len(m.Verts))
	vertSelCount := make([]int, len(m.Verts))

	for v := range m.Verts {
		startF := vertAnyFace[v]
		if startF < 0 {
			continue
		}
		var fan []fanItem
		curF := startF
		visited := make(map[int]bool)
		for !visited[curF] {
			visited[curF] = true
			f := m.Faces[curF]
			nv := len(f.Verts)
			pos := faceVertPos[curF][v]
			prevV := f.Verts[(pos+nv-1)%nv]
			nextV := f.Verts[(pos+1)%nv]
			item := fanItem{
				face:     curF,
				prevVert: prevV,
				nextVert: nextV,
				edgePrev: MakeEdgeKey(v, prevV),
				edgeNext: MakeEdgeKey(v, nextV),
			}
			fan = append(fan, item)
			if isSel[item.edgeNext] {
				vertSelCount[v]++
			}
			// Next face CCW around v shares edge (prevV -> v) in reverse as (v -> prevV).
			nextF, ok := heFace[halfEdge{v, prevV}]
			if !ok {
				return nil, fmt.Errorf("bevel: input mesh is not a closed manifold at vertex %d", v)
			}
			curF = nextF
		}
		vertFans[v] = fan
	}

	out := NewPolyMesh()
	// Untouched vertices keep a direct mapping.
	origVertIdx := make([]int, len(m.Verts))
	for v := range m.Verts {
		origVertIdx[v] = -1
		if vertSelCount[v] == 0 {
			origVertIdx[v] = out.AddVert(m.Verts[v])
		}
	}

	// For each (face, vert) corner, store the list of output vertex indices that
	// replace vert in face (usually 1 vertex, or s+1 vertices for a k==1, deg==3 cap,
	// or 2 vertices when an adjacent unselected edge has a slid neighbor).
	cornerRepl := make(map[bevelCornerKey][]int, len(m.Faces)*4)

	// For each selected edge endpoint (edge, v), store the s+1 profile vertex indices
	// ordered in outward CCW direction around v (from fan[j-1] to fan[j], where
	// edge == fan[j].edgeNext == fan[j-1].edgePrev).
	edgeProfile := make(map[bevelProfileKey][]int, len(selEdges)*2)

	// Store extra corner patch faces to emit after building all vertices.
	var cornerPatches []bevelPatchFace

	// Helper: compute offset distance along edge e=(v, u) inside face f when adjacent edge is beveled.
	slideDistAlong := func(v, u, other int) float64 {
		uEdge := m.Verts[u].Sub(m.Verts[v])
		eLen := uEdge.Len()
		if eLen < 1e-12 {
			return 0
		}
		d1 := uEdge.Scale(1.0 / eLen)
		d2 := m.Verts[other].Sub(m.Verts[v]).Norm()
		sinT := d1.Cross(d2).Len()
		dist := effWidth
		if sinT > 1e-4 {
			dist = effWidth / sinT
		}
		if dist > 0.45*eLen {
			dist = 0.45 * eLen
		}
		return dist
	}

	// Helper: compute offset corner inside face fi when BOTH e_in and e_out are selected.
	bothInsetPos := func(fi, v, prevV, nextV int) Vec3 {
		uIn := m.Verts[prevV].Sub(m.Verts[v])
		uOut := m.Verts[nextV].Sub(m.Verts[v])
		lIn, lOut := uIn.Len(), uOut.Len()
		if lIn < 1e-12 || lOut < 1e-12 {
			return m.Verts[v]
		}
		dIn := uIn.Scale(1.0 / lIn)
		dOut := uOut.Scale(1.0 / lOut)
		fn := m.faceNormalArea(m.Faces[fi].Verts).Norm()
		cr := dOut.Cross(dIn)
		sinT := cr.Len()
		if sinT > 1e-4 {
			a := math.Min(effWidth/sinT, 0.45*lIn)
			b := math.Min(effWidth/sinT, 0.45*lOut)
			sign := 1.0
			if cr.Dot(fn) < 0 {
				sign = -1.0
			}
			return m.Verts[v].Add(dIn.Scale(sign * a)).Add(dOut.Scale(sign * b))
		}
		inward := fn.Cross(dOut).Norm()
		return m.Verts[v].Add(inward.Scale(effWidth))
	}

	// Process every vertex v that has at least 1 selected incident edge.
	for v := range m.Verts {
		k := vertSelCount[v]
		if k == 0 {
			continue
		}
		fan := vertFans[v]
		deg := len(fan)
		pV := m.Verts[v]

		// Determine primary material for corner patches at v.
		patchMat := m.Faces[fan[0].face].Material

		// Case A: k == 1 (dead-end of a single selected edge).
		if k == 1 {
			// Find j such that fan[j].edgeNext is the single selected edge.
			selJ := -1
			for j := range deg {
				if isSel[fan[j].edgeNext] {
					selJ = j
					break
				}
			}
			jPrev := (selJ + deg - 1) % deg
			fPrev := fan[jPrev] // edgePrev is selected, edgeNext is unselected
			fCurr := fan[selJ]  // edgeNext is selected, edgePrev is unselected
			ek := fCurr.edgeNext

			// Slide fPrev along its unselected edgeNext, and fCurr along its unselected edgePrev.
			dPrev := slideDistAlong(v, fPrev.nextVert, fPrev.prevVert)
			pPrev := pV.Add(m.Verts[fPrev.nextVert].Sub(pV).Norm().Scale(dPrev))
			vPrevIdx := out.AddVert(pPrev)

			dCurr := slideDistAlong(v, fCurr.prevVert, fCurr.nextVert)
			pCurr := pV.Add(m.Verts[fCurr.prevVert].Sub(pV).Norm().Scale(dCurr))
			vCurrIdx := out.AddVert(pCurr)

			cornerRepl[bevelCornerKey{fPrev.face, v}] = []int{vPrevIdx}
			cornerRepl[bevelCornerKey{fCurr.face, v}] = []int{vCurrIdx}

			// Build circular arc profile from pPrev to pCurr with control point pV.
			prof := buildArcProfile(out, vPrevIdx, vCurrIdx, pPrev, pV, pCurr, segs)
			edgeProfile[bevelProfileKey{ek, v}] = prof

			if deg == 3 {
				// The single remaining unselected face walks prevVert (fPrev.nextVert) -> v -> nextVert (fCurr.prevVert),
				// which matches prof (vPrevIdx -> ... -> vCurrIdx) directly.
				jOther := (selJ + 1) % deg
				fOther := fan[jOther]
				cornerRepl[bevelCornerKey{fOther.face, v}] = slices.Clone(prof)
			} else {
				// Keep original vertex v for unselected faces, insert vCurrIdx on fCurr's neighbor
				// and vPrevIdx on fPrev's neighbor, and close the bevel end with a triangle fan from v.
				vCenter := out.AddVert(pV)
				origVertIdx[v] = vCenter
				for step := 1; step < deg-1; step++ {
					j := (selJ + step) % deg
					fj := fan[j]
					switch {
					case step == 1 && step == deg-2:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vPrevIdx, vCenter, vCurrIdx}
					case step == 1:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vCenter, vCurrIdx}
					case step == deg-2:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vPrevIdx, vCenter}
					default:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vCenter}
					}
				}
				// Fan cap triangles: prof[i] -> prof[i+1] -> vCenter (CCW around v).
				for i := range segs {
					cornerPatches = append(cornerPatches, bevelPatchFace{
						verts:    []int{prof[i], prof[i+1], vCenter},
						material: patchMat,
						smooth:   segs >= 2,
					})
				}
			}
			continue
		}

		// Case B: k == 2 and the two selected edges are adjacent in the fan (1 face between them)
		// AND only 1 unselected edge separates them on the other side (deg == 3, e.g. top_rim on box/cylinder!).
		if k == 2 && deg == 3 {
			// Find the face that has BOTH edges selected.
			bothJ := -1
			for j := range 3 {
				if isSel[fan[j].edgeNext] && isSel[fan[j].edgePrev] {
					bothJ = j
					break
				}
			}
			if bothJ >= 0 {
				fBoth := fan[bothJ]
				fLeft := fan[(bothJ+2)%3]  // shares fBoth.edgeNext (as its edgePrev)
				fRight := fan[(bothJ+1)%3] // shares fBoth.edgePrev (as its edgeNext)
				// Unselected edge is shared between fLeft.edgeNext and fRight.edgePrev.
				unVert := fLeft.nextVert

				pIn := bothInsetPos(fBoth.face, v, fBoth.prevVert, fBoth.nextVert)
				vIn := out.AddVert(pIn)

				dL := slideDistAlong(v, unVert, fLeft.prevVert)
				dR := slideDistAlong(v, unVert, fRight.nextVert)
				dUn := math.Min(dL, dR)
				pOut := pV.Add(m.Verts[unVert].Sub(pV).Norm().Scale(dUn))
				vOut := out.AddVert(pOut)

				cornerRepl[bevelCornerKey{fBoth.face, v}] = []int{vIn}
				cornerRepl[bevelCornerKey{fLeft.face, v}] = []int{vOut}
				cornerRepl[bevelCornerKey{fRight.face, v}] = []int{vOut}

				// Profile from vOut (fLeft) -> vIn (fBoth) for fBoth.edgeNext:
				profOutToIn := buildArcProfile(out, vOut, vIn, pOut, pV, pIn, segs)
				edgeProfile[bevelProfileKey{fBoth.edgeNext, v}] = profOutToIn

				// Profile from vIn (fBoth) -> vOut (fRight) for fBoth.edgePrev is exact reverse!
				profInToOut := slices.Clone(profOutToIn)
				slices.Reverse(profInToOut)
				edgeProfile[bevelProfileKey{fBoth.edgePrev, v}] = profInToOut
				continue
			}
		}

		// Case C: General corner (k >= 2, including k == 3 box corners, k == 4 quad corners,
		// k >= 5 pole corners, and k == 2 on valence >= 4 vertices like cylinder/grid rims).
		// Step C1: Compute corner vertex index for each face fan[j], sharing across any
		// unselected edge whose two incident faces both slide along it.
		faceCornerIdx := make([]int, deg)
		for j := range deg {
			faceCornerIdx[j] = -1
		}

		// First handle shared unselected edges between two faces that both have their OTHER edge selected.
		for j := range deg {
			fA := fan[j]
			fB := fan[(j+1)%deg]
			// Edge between fA and fB is fA.edgePrev == fB.edgeNext.
			if isSel[fA.edgePrev] {
				continue
			}
			aSel := isSel[fA.edgeNext]
			bSel := isSel[fB.edgePrev]
			if aSel && bSel {
				unVert := fA.prevVert
				dA := slideDistAlong(v, unVert, fA.nextVert)
				dB := slideDistAlong(v, unVert, fB.prevVert)
				d := math.Min(dA, dB)
				pos := pV.Add(m.Verts[unVert].Sub(pV).Norm().Scale(d))
				idx := out.AddVert(pos)
				faceCornerIdx[j] = idx
				faceCornerIdx[(j+1)%deg] = idx
			}
		}

		// Now fill remaining faces around v.
		needCenterV := false
		for j := range deg {
			if faceCornerIdx[j] >= 0 {
				continue
			}
			fj := fan[j]
			sNext := isSel[fj.edgeNext]
			sPrev := isSel[fj.edgePrev]
			switch {
			case sNext && sPrev:
				pos := bothInsetPos(fj.face, v, fj.prevVert, fj.nextVert)
				faceCornerIdx[j] = out.AddVert(pos)
			case sNext && !sPrev:
				d := slideDistAlong(v, fj.prevVert, fj.nextVert)
				pos := pV.Add(m.Verts[fj.prevVert].Sub(pV).Norm().Scale(d))
				faceCornerIdx[j] = out.AddVert(pos)
			case !sNext && sPrev:
				d := slideDistAlong(v, fj.nextVert, fj.prevVert)
				pos := pV.Add(m.Verts[fj.nextVert].Sub(pV).Norm().Scale(d))
				faceCornerIdx[j] = out.AddVert(pos)
			default:
				needCenterV = true
			}
		}
		vCenter := -1
		if needCenterV {
			vCenter = out.AddVert(pV)
			for j := range deg {
				if faceCornerIdx[j] < 0 {
					faceCornerIdx[j] = vCenter
				}
			}
		}

		// Assign cornerRepl for each face, inserting slid neighbor vertices along unselected edges
		// so there are zero T-junctions.
		for j := range deg {
			fj := fan[j]
			cCurr := faceCornerIdx[j]
			if !isSel[fj.edgeNext] && !isSel[fj.edgePrev] {
				// Unselected face: may need to insert neighbor slid vertices on edgeNext/edgePrev.
				cPrevFace := faceCornerIdx[(j+deg-1)%deg]
				cNextFace := faceCornerIdx[(j+1)%deg]
				var repl []int
				if cNextFace != cCurr {
					repl = append(repl, cNextFace)
				}
				repl = append(repl, cCurr)
				if cPrevFace != cCurr {
					repl = append(repl, cPrevFace)
				}
				cornerRepl[bevelCornerKey{fj.face, v}] = repl
			} else {
				cornerRepl[bevelCornerKey{fj.face, v}] = []int{cCurr}
			}
		}

		// Step C2: Build profiles for each selected edge around v and collect the closed corner loop.
		type sideArc struct {
			verts []int // length segs+1 (or 2 for unselected bridge)
			ctrl  Vec3
		}
		var sides []sideArc
		var loopVerts []int
		allSelected := (k == deg)

		for j := range deg {
			fj := fan[j]
			jPrev := (j + deg - 1) % deg
			c0 := faceCornerIdx[jPrev]
			c1 := faceCornerIdx[j]
			if isSel[fj.edgeNext] {
				// Compute edge control point along fj.edgeNext.
				otherV := fj.nextVert
				eDir := m.Verts[otherV].Sub(pV).Norm()
				p0, p1 := out.Verts[c0], out.Verts[c1]
				tProj := 0.5 * (p0.Sub(pV).Dot(eDir) + p1.Sub(pV).Dot(eDir))
				if tProj < 0 {
					tProj = 0
				}
				ctrl := pV.Add(eDir.Scale(tProj))
				prof := buildArcProfile(out, c0, c1, p0, ctrl, p1, segs)
				edgeProfile[bevelProfileKey{fj.edgeNext, v}] = prof
				sides = append(sides, sideArc{verts: prof, ctrl: ctrl})
				loopVerts = append(loopVerts, prof[:len(prof)-1]...)
			} else if c0 != c1 {
				// Unselected edge separating two different corner vertices (e.g. slid vs vCenter).
				loopVerts = append(loopVerts, c0)
			}
		}

		// Step C3: Emit the corner patch filling loopVerts (CCW around v).
		if len(loopVerts) < 3 {
			continue
		}
		if segs == 1 {
			cornerPatches = append(cornerPatches, bevelPatchFace{
				verts:    loopVerts,
				material: patchMat,
				smooth:   false,
			})
			continue
		}

		switch {
		case allSelected && k == 3:
			// Exact 3-way rational Bezier triangular fillet patch matching all 3 boundary arcs!
			emitTriCornerPatch(out, sides[0].verts, sides[1].verts, sides[2].verts,
				sides[0].ctrl, sides[1].ctrl, sides[2].ctrl, segs, patchMat, &cornerPatches)
		case allSelected && k == 4:
			// Exact 4-way bilinear/spherical quad grid matching all 4 boundary arcs!
			emitQuadCornerPatch(out, sides[0].verts, sides[1].verts, sides[2].verts, sides[3].verts,
				pV, segs, patchMat, &cornerPatches)
		default:
			// General N-gon corner patch: add smoothed center vertex and radiate triangles.
			var sum Vec3
			for _, vi := range loopVerts {
				sum = sum.Add(out.Verts[vi])
			}
			avg := sum.Scale(1.0 / float64(len(loopVerts)))
			// Lift center slightly toward pV for rounded fillet curvature.
			centerPos := avg.Lerp(pV, 0.35)
			cIdx := out.AddVert(centerPos)
			nL := len(loopVerts)
			for i := range nL {
				cornerPatches = append(cornerPatches, bevelPatchFace{
					verts:    []int{loopVerts[i], loopVerts[(i+1)%nL], cIdx},
					material: patchMat,
					smooth:   true,
				})
			}
		}
	}

	// Emit all modified original faces.
	for fi, f := range m.Faces {
		var newVerts []int
		for _, v := range f.Verts {
			if repl, ok := cornerRepl[bevelCornerKey{fi, v}]; ok {
				newVerts = append(newVerts, repl...)
			} else {
				newVerts = append(newVerts, origVertIdx[v])
			}
		}
		// Deduplicate adjacent identical vertices if any.
		newVerts = dedupRing(newVerts)
		if len(newVerts) < 3 {
			continue
		}
		idx := out.AddFace(newVerts, f.Tag, f.Smooth)
		out.Faces[idx].Material = f.Material
	}

	// Emit bevel ribbon quads along every selected edge.
	for _, ek := range selEdges {
		// Find the two incident faces: fL has half-edge (ek.A -> ek.B), fR has (ek.B -> ek.A).
		fL, okL := heFace[halfEdge{ek.A, ek.B}]
		fR, okR := heFace[halfEdge{ek.B, ek.A}]
		if !okL || !okR {
			continue
		}
		// At ek.B, CCW around ek.B goes from fL (edgePrev = ek) to fR (edgeNext = ek).
		// Wait: in fL, ek is (A -> B), so B's prevVert is A => fL.edgePrev == ek!
		// In fR, ek is (B -> A), so B's nextVert is A => fR.edgeNext == ek!
		// Therefore at ek.B, edgeProfile[{ek, ek.B}] goes from fL -> fR!
		profB := edgeProfile[bevelProfileKey{ek, ek.B}]
		// At ek.A, in fR, ek is (B -> A), so A's prevVert is B => fR.edgePrev == ek!
		// In fL, ek is (A -> B), so A's nextVert is B => fL.edgeNext == ek!
		// Therefore at ek.A, edgeProfile[{ek, ek.A}] goes from fR -> fL!
		// Reverse it so profA ALSO goes from fL -> fR!
		profARaw := edgeProfile[bevelProfileKey{ek, ek.A}]
		if len(profB) != segs+1 || len(profARaw) != segs+1 {
			return nil, fmt.Errorf("bevel: missing profile for edge (%d, %d)", ek.A, ek.B)
		}
		profA := slices.Clone(profARaw)
		slices.Reverse(profA)

		mat := m.Faces[fL].Material
		if mat == "" {
			mat = m.Faces[fR].Material
		}
		isSmooth := segs >= 2
		for i := range segs {
			// fL has profA[0] -> profB[0], so quad must have profB[0] -> profA[0]:
			// [profB[i], profA[i], profA[i+1], profB[i+1]]
			qIdx := out.AddFace([]int{profB[i], profA[i], profA[i+1], profB[i+1]}, "bevel", isSmooth)
			out.Faces[qIdx].Material = mat
		}
		if segs == 1 {
			// Chamfer boundaries remain crisp.
			out.SetEdgeSharp(profA[0], profB[0], 1.0)
			out.SetEdgeSharp(profA[segs], profB[segs], 1.0)
		}
	}

	// Emit corner patch faces.
	for _, pf := range cornerPatches {
		idx := out.AddFace(pf.verts, "bevel", pf.smooth)
		out.Faces[idx].Material = pf.material
	}

	// Propagate sharp weights on unselected edges whose endpoints stayed intact.
	for ek, w := range m.SharpEdges {
		if isSel[ek] {
			continue
		}
		if vertSelCount[ek.A] == 0 && vertSelCount[ek.B] == 0 {
			out.SetEdgeSharp(origVertIdx[ek.A], origVertIdx[ek.B], w)
		}
	}

	rep := out.CheckTopology()
	if !rep.Watertight || rep.NonManifoldEdges > 0 || rep.BoundaryEdges > 0 || rep.OrientationErrors > 0 {
		return nil, fmt.Errorf("bevel: produced non-manifold mesh (boundary=%d, nonManifold=%d, orientErr=%d)",
			rep.BoundaryEdges, rep.NonManifoldEdges, rep.OrientationErrors)
	}
	return out, nil
}

// buildArcProfile creates segs-1 intermediate vertices along the rational
// quadratic Bezier circular arc from p0 to p1 with middle control point ctrl,
// returning the full slice of segs+1 vertex indices [v0, ..., v1].
func buildArcProfile(out *PolyMesh, v0, v1 int, p0, ctrl, p1 Vec3, segs int) []int {
	prof := make([]int, segs+1)
	prof[0] = v0
	prof[segs] = v1
	if segs == 1 {
		return prof
	}
	w := arcBezierWeight(p0, ctrl, p1)
	for i := 1; i < segs; i++ {
		t := float64(i) / float64(segs)
		pos := evalRationalQuadBezier(p0, ctrl, p1, w, t)
		prof[i] = out.AddVert(pos)
	}
	return prof
}

func arcBezierWeight(p0, ctrl, p1 Vec3) float64 {
	t0 := p0.Sub(ctrl).Norm()
	t1 := p1.Sub(ctrl).Norm()
	if t0.LenSq() == 0 || t1.LenSq() == 0 {
		return 1.0
	}
	cosAlpha := math.Max(-1.0, math.Min(1.0, t0.Dot(t1)))
	// sin(alpha/2) = sqrt((1 - cos(alpha)) / 2)
	w := math.Sqrt(math.Max(0.0, 0.5*(1.0-cosAlpha)))
	if w < 0.1 {
		return 0.1
	}
	return w
}

func evalRationalQuadBezier(p0, ctrl, p1 Vec3, w, t float64) Vec3 {
	u := 1.0 - t
	b0 := u * u
	b1 := 2.0 * u * t * w
	b2 := t * t
	den := b0 + b1 + b2
	if den < 1e-12 {
		return p0.Lerp(p1, t)
	}
	return p0.Scale(b0).Add(ctrl.Scale(b1)).Add(p1.Scale(b2)).Scale(1.0 / den)
}

func dedupRing(vs []int) []int {
	if len(vs) == 0 {
		return vs
	}
	out := make([]int, 0, len(vs))
	for _, v := range vs {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	if len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	return out
}

// emitTriCornerPatch fills a 3-sided fillet corner bounded by 3 arc profiles
// s0 (c0->c1), s1 (c1->c2), s2 (c2->c0) each of length segs+1 using a
// rational quadratic Bezier triangle grid.
func emitTriCornerPatch(out *PolyMesh, s0, s1, s2 []int, m01, m12, m20 Vec3, segs int, mat string, dst *[]bevelPatchFace) {
	c0, c1, c2 := out.Verts[s0[0]], out.Verts[s1[0]], out.Verts[s2[0]]
	w01 := arcBezierWeight(c0, m01, c1)
	w12 := arcBezierWeight(c1, m12, c2)
	w20 := arcBezierWeight(c2, m20, c0)

	// grid[i][j] for i in [0..segs], j in [0..segs-i]:
	// barycentric: a = segs - i - j (weight on c0), b = j (weight on c1), c = i (weight on c2).
	// Boundary i==0: s0[j] (c0 -> c1)
	// Boundary a==0 (i+j==segs): s1[i] (c1 -> c2)
	// Boundary j==0: s2[segs-i] (c2 -> c0)
	grid := make([][]int, segs+1)
	for i := range segs + 1 {
		rowLen := segs - i + 1
		grid[i] = make([]int, rowLen)
		for j := range rowLen {
			a := segs - i - j
			switch {
			case i == 0:
				grid[i][j] = s0[j]
			case a == 0:
				grid[i][j] = s1[i]
			case j == 0:
				grid[i][j] = s2[segs-i]
			default:
				u := float64(a) / float64(segs)
				v := float64(j) / float64(segs)
				w := float64(i) / float64(segs)
				num := c0.Scale(u * u).
					Add(c1.Scale(v * v)).
					Add(c2.Scale(w * w)).
					Add(m01.Scale(2.0 * u * v * w01)).
					Add(m12.Scale(2.0 * v * w * w12)).
					Add(m20.Scale(2.0 * w * u * w20))
				den := u*u + v*v + w*w + 2.0*(u*v*w01+v*w*w12+w*u*w20)
				grid[i][j] = out.AddVert(num.Scale(1.0 / den))
			}
		}
	}

	for i := range segs {
		for j := range segs - i {
			// Upward triangle: grid[i][j] -> grid[i][j+1] -> grid[i+1][j]
			*dst = append(*dst, bevelPatchFace{
				verts:    []int{grid[i][j], grid[i][j+1], grid[i+1][j]},
				material: mat,
				smooth:   true,
			})
			if j+1 < segs-i {
				// Inverted triangle: grid[i][j+1] -> grid[i+1][j+1] -> grid[i+1][j]
				*dst = append(*dst, bevelPatchFace{
					verts:    []int{grid[i][j+1], grid[i+1][j+1], grid[i+1][j]},
					material: mat,
					smooth:   true,
				})
			}
		}
	}
}

// emitQuadCornerPatch fills a 4-sided fillet corner bounded by s0 (c0->c1),
// s1 (c1->c2), s2 (c2->c3), s3 (c3->c0) using a Coons quad grid lifted toward pV.
func emitQuadCornerPatch(out *PolyMesh, s0, s1, s2, s3 []int, pV Vec3, segs int, mat string, dst *[]bevelPatchFace) {
	c0, c1, c2, c3 := out.Verts[s0[0]], out.Verts[s1[0]], out.Verts[s2[0]], out.Verts[s3[0]]
	grid := make([][]int, segs+1)
	for i := range segs + 1 {
		grid[i] = make([]int, segs+1)
		for j := range segs + 1 {
			switch {
			case i == 0:
				grid[i][j] = s0[j]
			case j == segs:
				grid[i][j] = s1[i]
			case i == segs:
				grid[i][j] = s2[segs-j]
			case j == 0:
				grid[i][j] = s3[segs-i]
			default:
				u := float64(j) / float64(segs)
				v := float64(i) / float64(segs)
				// Coons patch interpolation of the 4 boundary curves.
				pTop := out.Verts[s0[j]]
				pBot := out.Verts[s2[segs-j]]
				pLeft := out.Verts[s3[segs-i]]
				pRight := out.Verts[s1[i]]
				bilin := c0.Scale((1 - u) * (1 - v)).
					Add(c1.Scale(u * (1 - v))).
					Add(c2.Scale(u * v)).
					Add(c3.Scale((1 - u) * v))
				coons := pTop.Scale(1 - v).Add(pBot.Scale(v)).
					Add(pLeft.Scale(1 - u)).Add(pRight.Scale(u)).
					Sub(bilin)
				// Gentle interior bulge toward pV matching the corner arc.
				bulge := 4.0 * u * (1 - u) * 4.0 * v * (1 - v) * 0.15
				grid[i][j] = out.AddVert(coons.Lerp(pV, bulge))
			}
		}
	}
	for i := range segs {
		for j := range segs {
			*dst = append(*dst, bevelPatchFace{
				verts:    []int{grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j]},
				material: mat,
				smooth:   true,
			})
		}
	}
}
