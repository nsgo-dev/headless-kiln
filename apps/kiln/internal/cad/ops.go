package cad

import (
	"fmt"
	"math"
	"slices"
)

// ShellOptions configures hollowing / solidifying a PolyMesh into a constant-wall-thickness shell.
type ShellOptions struct {
	Thickness     float64      // wall thickness (> 0 = inward, < 0 = outward)
	OpenTop       bool         // shortcut to open faces matching "top"
	HasOpenFaces  bool         // whether OpenFaces selector is active
	OpenFaces     FaceSelector // optional face selector for openings
	InnerMaterial string       // optional material for inner wall faces
}

// ShellFoldError reports a shell whose inner wall passes through itself or the outer wall: each vertex moves inward along its own miter, so a rounded or bevelled corner narrower than the wall turns inside out. MaxThickness is the thickest wall of the same sign, found by bisection, whose surface does not cross itself, or 0 when none does.
type ShellFoldError struct {
	Thickness    float64
	Crossings    int
	At           Vec3
	MaxThickness float64
}

func (e *ShellFoldError) Error() string {
	return fmt.Sprintf("shell: thickness %g passes through itself near [%.4g, %.4g, %.4g] (%d crossing triangle pairs)", e.Thickness, e.At.X, e.At.Y, e.At.Z, e.Crossings)
}

// Shell hollows a solid PolyMesh to a constant wall thickness, optionally opening selected faces (such as the top face) and bridging the boundary rims. A wall that folds through itself is a *ShellFoldError.
func Shell(m *PolyMesh, opts ShellOptions) (*PolyMesh, error) {
	out, err := shellOffset(m, opts)
	if err != nil {
		return nil, err
	}
	n, at := out.SelfIntersections()
	if n == 0 {
		return out, nil
	}
	return nil, &ShellFoldError{Thickness: opts.Thickness, Crossings: n, At: at, MaxThickness: maxShellThickness(m, opts)}
}

// maxShellThickness bisects between 0 and opts.Thickness for the thickest wall whose shell is valid and does not cross itself, rounded down to three significant digits; the fold only grows with the wall, so the rounded value is valid too.
func maxShellThickness(m *PolyMesh, opts ShellOptions) float64 {
	lo, hi := 0.0, math.Abs(opts.Thickness)
	sign := math.Copysign(1, opts.Thickness)
	for range 12 {
		mid := (lo + hi) / 2
		o := opts
		o.Thickness = sign * mid
		if out, err := shellOffset(m, o); err == nil {
			if n, _ := out.SelfIntersections(); n == 0 {
				lo = mid
				continue
			}
		}
		hi = mid
	}
	if lo <= 0 {
		return 0
	}
	f := math.Pow(10, math.Floor(math.Log10(lo))-2)
	return sign * math.Floor(lo/f) * f
}

// shellOffset builds the shell by moving each vertex of the kept faces inward along its miter, without checking the inner wall for folds.
func shellOffset(m *PolyMesh, opts ShellOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("shell: empty mesh")
	}
	if math.Abs(opts.Thickness) < 1e-9 {
		return nil, fmt.Errorf("shell: thickness must be non-zero")
	}

	openSet := make(map[int]bool)
	if opts.OpenTop {
		for _, fi := range m.SelectFaces(FaceSelector{Kind: "top"}) {
			openSet[fi] = true
		}
	}
	if opts.HasOpenFaces {
		for _, fi := range m.SelectFaces(opts.OpenFaces) {
			openSet[fi] = true
		}
	}
	if len(openSet) == len(m.Faces) {
		return nil, fmt.Errorf("shell: openFaces removed all faces of the mesh")
	}

	// Collect kept faces and compute per-vertex plane-offset vectors using only kept faces.
	var keptFaces []int
	vertKeptNorms := make([][]Vec3, len(m.Verts))
	usedVert := make([]bool, len(m.Verts))

	for fi, f := range m.Faces {
		if openSet[fi] {
			continue
		}
		keptFaces = append(keptFaces, fi)
		fn := m.faceNormalArea(f.Verts).Norm()
		for _, vi := range f.Verts {
			usedVert[vi] = true
			if fn.LenSq() > 0 {
				vertKeptNorms[vi] = append(vertKeptNorms[vi], fn)
			}
		}
	}

	out := NewPolyMesh()
	outerMap := make([]int, len(m.Verts))
	innerMap := make([]int, len(m.Verts))
	for i := range outerMap {
		outerMap[i] = -1
		innerMap[i] = -1
	}

	// Create outer and inner vertices for all vertices belonging to kept faces.
	for vi, p := range m.Verts {
		if !usedVert[vi] {
			continue
		}
		outerMap[vi] = out.AddVert(p)
		offDir := planeOffsetDirection(vertKeptNorms[vi])
		// Positive thickness offsets inward (-offDir); negative offsets outward (+offDir).
		innerPos := p.Sub(offDir.Scale(opts.Thickness))
		innerMap[vi] = out.AddVert(innerPos)
	}

	// Track directed half-edges of kept outer faces to locate open boundary rims.
	type dirEdge struct{ a, b int }
	keptHalfEdges := make(map[dirEdge]bool, len(keptFaces)*4)
	var keptHalfEdgeList []dirEdge

	// Emit outer shell faces.
	for _, fi := range keptFaces {
		f := m.Faces[fi]
		vs := make([]int, len(f.Verts))
		for i, vi := range f.Verts {
			vs[i] = outerMap[vi]
		}
		idx := out.AddFace(vs, f.Tag, f.Smooth)
		out.Faces[idx].Material = f.Material
		out.Faces[idx].Surface = f.Surface

		nv := len(f.Verts)
		for i := range nv {
			a, b := f.Verts[i], f.Verts[(i+1)%nv]
			de := dirEdge{a, b}
			keptHalfEdges[de] = true
			keptHalfEdgeList = append(keptHalfEdgeList, de)
			if w := m.EdgeCrease(a, b); w > 0 {
				out.SetEdgeSharp(outerMap[a], outerMap[b], w)
				out.SetEdgeSharp(innerMap[a], innerMap[b], w)
			}
		}
	}

	// Emit inner shell faces (reversed winding).
	for _, fi := range keptFaces {
		f := m.Faces[fi]
		nv := len(f.Verts)
		vs := make([]int, nv)
		for i := range nv {
			vs[i] = innerMap[f.Verts[nv-1-i]]
		}
		idx := out.AddFace(vs, "inner", f.Smooth)
		if opts.InnerMaterial != "" {
			out.Faces[idx].Material = opts.InnerMaterial
		} else {
			out.Faces[idx].Material = f.Material
		}
	}

	// Bridge every boundary half-edge (a -> b where b -> a is not in keptHalfEdges) with a rim quad.
	for _, de := range keptHalfEdgeList {
		if keptHalfEdges[dirEdge{de.b, de.a}] {
			continue
		}
		oa, ob := outerMap[de.a], outerMap[de.b]
		ia, ib := innerMap[de.a], innerMap[de.b]
		// Outer face uses oa->ob, inner reversed face uses ib->ia.
		// Rim quad [ob, oa, ia, ib] pairs ob->oa with outer and ia->ib with inner.
		idx := out.AddFace([]int{ob, oa, ia, ib}, "rim", false)
		out.Faces[idx].Material = ""
		out.SetEdgeSharp(oa, ob, 1.0)
		out.SetEdgeSharp(ia, ib, 1.0)
	}

	if opts.Thickness < 0 {
		// Outward shell swapped inner/outer roles; ensure positive signed volume.
		out.EnsureOutwardWinding()
	}

	rep := out.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("shell: produced invalid geometry (watertight=%v, volume=%g); try a smaller thickness", rep.Watertight, rep.Volume)
	}
	return out, nil
}

// planeOffsetDirection computes the exact miter offset vector x such that
// n_i . x == 1 for the unique unit normals incident to a vertex, clamped to
// prevent extreme spikes at acute wedges.
func planeOffsetDirection(norms []Vec3) Vec3 {
	// Deduplicate nearly parallel normals deterministically.
	var uniq []Vec3
	for _, n := range norms {
		if n.LenSq() < 1e-12 {
			continue
		}
		dup := false
		for _, u := range uniq {
			if n.Dot(u) > 0.9995 {
				dup = true
				break
			}
		}
		if !dup {
			uniq = append(uniq, n)
		}
	}
	if len(uniq) == 0 {
		return Vec3{0, 1, 0}
	}
	if len(uniq) == 1 {
		return uniq[0]
	}
	if len(uniq) == 2 {
		n1, n2 := uniq[0], uniq[1]
		d := n1.Dot(n2)
		if 1.0+d > 1e-4 {
			x := n1.Add(n2).Scale(1.0 / (1.0 + d))
			return clampVecLen(x, 3.0)
		}
		return n1.Add(n2).Norm()
	}

	// Solve (sum n_i n_i^T) x = sum n_i via 3x3 Gaussian elimination with tiny ridge.
	var A [3][3]float64
	var b [3]float64
	for _, n := range uniq {
		v := [3]float64{n.X, n.Y, n.Z}
		for r := range 3 {
			b[r] += v[r]
			for c := range 3 {
				A[r][c] += v[r] * v[c]
			}
		}
	}
	x, ok := solve3x3(A, b)
	if !ok {
		const ridge = 1e-6
		A[0][0] += ridge
		A[1][1] += ridge
		A[2][2] += ridge
		x, ok = solve3x3(A, b)
	}
	if !ok {
		var avg Vec3
		for _, n := range uniq {
			avg = avg.Add(n)
		}
		return avg.Norm()
	}
	return clampVecLen(x, 3.0)
}

func clampVecLen(v Vec3, maxLen float64) Vec3 {
	l := v.Len()
	if l > maxLen && l > 1e-12 {
		return v.Scale(maxLen / l)
	}
	return v
}

func solve3x3(A [3][3]float64, b [3]float64) (Vec3, bool) {
	// Determinant via cofactor expansion.
	det := A[0][0]*(A[1][1]*A[2][2]-A[1][2]*A[2][1]) -
		A[0][1]*(A[1][0]*A[2][2]-A[1][2]*A[2][0]) +
		A[0][2]*(A[1][0]*A[2][1]-A[1][1]*A[2][0])
	if math.Abs(det) < 1e-12 {
		return Vec3{}, false
	}
	invDet := 1.0 / det
	x := (b[0]*(A[1][1]*A[2][2]-A[1][2]*A[2][1]) -
		A[0][1]*(b[1]*A[2][2]-A[1][2]*b[2]) +
		A[0][2]*(b[1]*A[2][1]-A[1][1]*b[2])) * invDet
	y := (A[0][0]*(b[1]*A[2][2]-A[1][2]*b[2]) -
		b[0]*(A[1][0]*A[2][2]-A[1][2]*A[2][0]) +
		A[0][2]*(A[1][0]*b[2]-b[1]*A[2][0])) * invDet
	z := (A[0][0]*(A[1][1]*b[2]-b[1]*A[2][1]) -
		A[0][1]*(A[1][0]*b[2]-b[1]*A[2][0]) +
		b[0]*(A[1][0]*A[2][1]-A[1][1]*A[2][0])) * invDet
	return Vec3{x, y, z}, true
}

// InsetOptions configures face insetting (armor seams, recessed panels, bosses).
type InsetOptions struct {
	Faces        FaceSelector
	Amount       float64 // inward inset distance (> 0)
	Depth        float64 // optional displacement along face normal (< 0 = recess, > 0 = raise)
	Material     string  // optional material for the inner inset face
	SideMaterial string  // optional material for the side bevel/wall faces
}

// Inset insets each selected face inward by opts.Amount and optionally offsets
// it along its face normal by opts.Depth, keeping the mesh watertight and manifold.
func Inset(m *PolyMesh, opts InsetOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("inset: empty mesh")
	}
	if opts.Amount <= 0 {
		return nil, fmt.Errorf("inset: amount must be positive, got %g", opts.Amount)
	}
	selFaces := m.SelectFaces(opts.Faces)
	if len(selFaces) == 0 {
		return m.Clone(), nil
	}
	selSet := make(map[int]bool, len(selFaces))
	for _, fi := range selFaces {
		selSet[fi] = true
	}

	out := NewPolyMesh()
	out.Verts = slices.Clone(m.Verts)
	for k, w := range m.SharpEdges {
		out.SharpEdges[k] = w
	}

	for fi, f := range m.Faces {
		if !selSet[fi] {
			idx := out.AddFace(f.Verts, f.Tag, f.Smooth)
			out.Faces[idx].Material = f.Material
			out.Faces[idx].Surface = f.Surface
			continue
		}

		n := len(f.Verts)
		fn := m.faceNormalArea(f.Verts).Norm()
		if fn.LenSq() == 0 {
			idx := out.AddFace(f.Verts, f.Tag, f.Smooth)
			out.Faces[idx].Material = f.Material
			out.Faces[idx].Surface = f.Surface
			continue
		}

		// Compute polygon centroid and clamp inset amount so edges never cross.
		var centroid Vec3
		for _, vi := range f.Verts {
			centroid = centroid.Add(m.Verts[vi])
		}
		centroid = centroid.Scale(1.0 / float64(n))

		effAmt := opts.Amount
		for i := range n {
			p0 := m.Verts[f.Verts[i]]
			p1 := m.Verts[f.Verts[(i+1)%n]]
			edgeDir := p1.Sub(p0).Norm()
			inward := fn.Cross(edgeDir).Norm()
			distToCenter := centroid.Sub(p0).Dot(inward)
			if distToCenter > 1e-9 && effAmt > 0.85*distToCenter {
				effAmt = 0.85 * distToCenter
			}
		}

		innerPos := make([]Vec3, n)
		for i := range n {
			vPrev := m.Verts[f.Verts[(i+n-1)%n]]
			vCurr := m.Verts[f.Verts[i]]
			vNext := m.Verts[f.Verts[(i+1)%n]]

			uIn := vPrev.Sub(vCurr).Norm()
			uOut := vNext.Sub(vCurr).Norm()
			cr := uOut.Cross(uIn) // points along +fn for convex corner
			sinT := cr.Len()

			var pos Vec3
			if sinT > 1e-4 {
				// Exact miter intersection of the two inward-offset edges.
				miterLen := effAmt / sinT
				// Clamp miter spike on sharp corners.
				maxMiter := 3.0 * effAmt
				if miterLen > maxMiter {
					miterLen = maxMiter
				}
				sign := 1.0
				if cr.Dot(fn) < 0 {
					// Reflex corner: offset outward from corner bisector.
					sign = -1.0
				}
				pos = vCurr.Add(uIn.Add(uOut).Scale(sign * miterLen))
			} else {
				inward := fn.Cross(uOut).Norm()
				pos = vCurr.Add(inward.Scale(effAmt))
			}
			innerPos[i] = pos
		}

		// Verify no inset edge inverted (which can happen when insetting a polygon
		// with short bevel segments by more than their local offset limit).
		// If any edge flipped, fall back to clean non-inverting centroid-proportional inset.
		inverted := false
		for i := range n {
			ni := (i + 1) % n
			origE := m.Verts[f.Verts[ni]].Sub(m.Verts[f.Verts[i]])
			newE := innerPos[ni].Sub(innerPos[i])
			if newE.Dot(origE) <= 1e-12 {
				inverted = true
				break
			}
		}
		if inverted {
			var minR float64 = math.Inf(1)
			for i := range n {
				r := m.Verts[f.Verts[i]].Sub(centroid).Len()
				if r > 1e-9 && r < minR {
					minR = r
				}
			}
			frac := effAmt / minR
			if frac > 0.85 {
				frac = 0.85
			}
			for i := range n {
				innerPos[i] = m.Verts[f.Verts[i]].Lerp(centroid, frac)
			}
		}

		innerVerts := make([]int, n)
		for i := range n {
			innerVerts[i] = out.AddVert(innerPos[i].Add(fn.Scale(opts.Depth)))
		}

		// Inner inset face.
		innerMat := f.Material
		if opts.Material != "" {
			innerMat = opts.Material
		}
		innerIdx := out.AddFace(innerVerts, f.Tag, f.Smooth)
		out.Faces[innerIdx].Material = innerMat

		// Side wall quads connecting outer ring to inner ring.
		sideMat := f.Material
		if opts.SideMaterial != "" {
			sideMat = opts.SideMaterial
		}
		for i := range n {
			ni := (i + 1) % n
			qIdx := out.AddFace([]int{f.Verts[i], f.Verts[ni], innerVerts[ni], innerVerts[i]}, "sides", false)
			out.Faces[qIdx].Material = sideMat
			if math.Abs(opts.Depth) > 1e-9 {
				out.SetEdgeSharp(f.Verts[i], f.Verts[ni], 1.0)
				out.SetEdgeSharp(innerVerts[i], innerVerts[ni], 1.0)
			}
		}
	}

	return out, nil
}

// ExtrudeOptions configures extruding selected faces along their normal.
type ExtrudeOptions struct {
	Faces        FaceSelector
	Distance     float64 // extrusion distance along outward normal (may be negative)
	Scale        float64 // optional uniform scale of extruded cap around its centroid (0 or 1 = no scale)
	Material     string  // optional material for extruded cap faces
	SideMaterial string  // optional material for newly created side wall quads
}

// Extrude extrudes the selected face region along its outward normal by
// opts.Distance, bridging the region boundary with manifold side quads.
func Extrude(m *PolyMesh, opts ExtrudeOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("extrude: empty mesh")
	}
	if math.Abs(opts.Distance) < 1e-9 {
		return m.Clone(), nil
	}
	scale := opts.Scale
	if scale == 0 {
		scale = 1.0
	}
	if scale <= 0 {
		return nil, fmt.Errorf("extrude: scale must be positive, got %g", scale)
	}

	selFaces := m.SelectFaces(opts.Faces)
	if len(selFaces) == 0 {
		return m.Clone(), nil
	}
	selSet := make(map[int]bool, len(selFaces))
	for _, fi := range selFaces {
		selSet[fi] = true
	}

	// Collect vertices and normals belonging to selected faces.
	vertSelNorms := make([][]Vec3, len(m.Verts))
	inSelVert := make([]bool, len(m.Verts))
	type dirEdge struct{ a, b int }
	selHalfEdges := make(map[dirEdge]bool, len(selFaces)*4)
	var selHalfEdgeList []dirEdge
	selEdgeMat := make(map[dirEdge]string, len(selFaces)*4)

	var centroid Vec3
	selVertCount := 0
	for _, fi := range selFaces {
		f := m.Faces[fi]
		fn := m.faceNormalArea(f.Verts).Norm()
		nv := len(f.Verts)
		for i := range nv {
			vi := f.Verts[i]
			if !inSelVert[vi] {
				inSelVert[vi] = true
				centroid = centroid.Add(m.Verts[vi])
				selVertCount++
			}
			if fn.LenSq() > 0 {
				vertSelNorms[vi] = append(vertSelNorms[vi], fn)
			}
			de := dirEdge{vi, f.Verts[(i+1)%nv]}
			selHalfEdges[de] = true
			selHalfEdgeList = append(selHalfEdgeList, de)
			selEdgeMat[de] = f.Material
		}
	}
	if selVertCount > 0 {
		centroid = centroid.Scale(1.0 / float64(selVertCount))
	}

	// If every face is selected, simply offset all vertices along their plane offset.
	if len(selFaces) == len(m.Faces) {
		out := m.Clone()
		for vi := range out.Verts {
			offDir := planeOffsetDirection(vertSelNorms[vi])
			p := out.Verts[vi]
			if scale != 1.0 {
				p = centroid.Add(p.Sub(centroid).Scale(scale))
			}
			out.Verts[vi] = p.Add(offDir.Scale(opts.Distance))
		}
		return out, nil
	}

	out := NewPolyMesh()
	out.Verts = slices.Clone(m.Verts)
	for k, w := range m.SharpEdges {
		out.SharpEdges[k] = w
	}

	// Create extruded duplicate vertices for every vertex used by selected faces.
	extMap := make([]int, len(m.Verts))
	for i := range extMap {
		extMap[i] = -1
	}
	for vi, used := range inSelVert {
		if !used {
			continue
		}
		offDir := planeOffsetDirection(vertSelNorms[vi])
		p := m.Verts[vi]
		if scale != 1.0 {
			p = centroid.Add(p.Sub(centroid).Scale(scale))
		}
		extMap[vi] = out.AddVert(p.Add(offDir.Scale(opts.Distance)))
	}

	// Emit unselected faces unchanged and selected faces on extruded vertices.
	for fi, f := range m.Faces {
		if !selSet[fi] {
			idx := out.AddFace(f.Verts, f.Tag, f.Smooth)
			out.Faces[idx].Material = f.Material
			out.Faces[idx].Surface = f.Surface
			continue
		}
		vs := make([]int, len(f.Verts))
		for i, vi := range f.Verts {
			vs[i] = extMap[vi]
		}
		idx := out.AddFace(vs, f.Tag, f.Smooth)
		if opts.Material != "" {
			out.Faces[idx].Material = opts.Material
		} else {
			out.Faces[idx].Material = f.Material
		}
		// Propagate sharp edges inside the extruded cap.
		nv := len(f.Verts)
		for i := range nv {
			a, b := f.Verts[i], f.Verts[(i+1)%nv]
			if w := m.EdgeCrease(a, b); w > 0 {
				out.SetEdgeSharp(extMap[a], extMap[b], w)
			}
		}
	}

	// Bridge every boundary half-edge (a -> b where b -> a is not in selHalfEdges) with a side quad.
	for _, de := range selHalfEdgeList {
		if selHalfEdges[dirEdge{de.b, de.a}] {
			continue
		}
		ea, eb := extMap[de.a], extMap[de.b]
		// Unselected neighbor has b->a, extruded face has ea->eb.
		// Side quad [a, b, eb, ea] pairs a->b with neighbor and eb->ea with extruded face.
		qIdx := out.AddFace([]int{de.a, de.b, eb, ea}, "sides", false)
		if opts.SideMaterial != "" {
			out.Faces[qIdx].Material = opts.SideMaterial
		} else {
			out.Faces[qIdx].Material = selEdgeMat[de]
		}
		out.SetEdgeSharp(de.a, de.b, 1.0)
		out.SetEdgeSharp(ea, eb, 1.0)
	}

	out.EnsureOutwardWinding()
	return out, nil
}
