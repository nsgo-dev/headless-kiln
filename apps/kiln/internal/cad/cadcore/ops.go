package cadcore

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

// ShellFoldError reports a shell whose inner wall passes through itself or the outer wall even after Shell resolved the folds of narrow corners, as when the wall is thicker than half the part. Crossings is 0 for a wall that passed through itself whole and came out turned inside out, crossing nothing any more. MaxThickness is the thickest wall of the same sign, found by bisection, that Shell builds, or 0 when none does.
type ShellFoldError struct {
	Thickness    float64
	Crossings    int
	At           Vec3
	MaxThickness float64
}

func (e *ShellFoldError) Error() string {
	return fmt.Sprintf("shell: thickness %g passes through itself near [%.4g, %.4g, %.4g] (%s)", e.Thickness, e.At.X, e.At.Y, e.At.Z, e.How())
}

// How says what shows the fold: the triangle pairs that cross, or an inner wall turned inside out.
func (e *ShellFoldError) How() string {
	if e.Crossings == 0 {
		return "its inner wall comes out inside out"
	}
	return fmt.Sprintf("%d crossing triangle pairs", e.Crossings)
}

// Shell hollows a solid PolyMesh to a constant wall thickness, optionally opening selected faces (such as the top face) and bridging the boundary rims. Each vertex moves along its miter; where that folds the wall through itself, as a rounded or bevelled corner narrower than the wall does, the shell is rebuilt by shellWithoutFolds instead. A wall that cannot be built, as one thicker than the part, is a *ShellFoldError.
func Shell(m *PolyMesh, opts ShellOptions) (*PolyMesh, error) {
	out, err := buildShell(m, opts)
	if fold, ok := err.(*ShellFoldError); ok {
		fold.MaxThickness = maxShellThickness(m, opts)
	}
	return out, err
}

// buildShell is Shell without the search for a wall that works.
func buildShell(m *PolyMesh, opts ShellOptions) (*PolyMesh, error) {
	out, err := shellOffset(m, opts)
	var n int
	var at Vec3
	if err == nil {
		if n, at = out.SelfIntersections(); n == 0 {
			return out, nil
		}
	}
	if res, ferr := shellWithoutFolds(m, opts); ferr == nil {
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, &ShellFoldError{Thickness: opts.Thickness, Crossings: n, At: at}
}

// shellWithoutFolds builds the shell as a boolean between the part and its offset, so a corner narrower than the wall comes out with the sharp inner corner a constant wall needs instead of turning inside out. Each face of the offset moves by the wall along its normal, each vertex to where its faces' offset planes meet, and resolveSelfCrossings cuts away the loops this turns inside out at narrow corners; an open face moves the other way, so the offset pierces it. An inward shell is the part minus its inward offset, an outward one its outward offset minus the part extended through the openings.
func shellWithoutFolds(m *PolyMesh, opts ShellOptions) (*PolyMesh, error) {
	open, err := shellOpenFaces(m, opts)
	if err != nil {
		return nil, err
	}
	// The open faces are the rims the opening leaves. The offset is built from triangles, since a face whose outline the offset turns through itself has no triangulation of its own.
	tagged := NewPolyMesh()
	tagged.Verts = slices.Clone(m.Verts)
	var triOpen []bool
	for fi, f := range m.Faces {
		tris := m.TriangulateFace(f.Verts)
		if len(f.Verts) > 4 {
			// A cap is fanned from its centre, so where the offset turns a corner of its outline inside out only the small triangles at that corner turn, not slivers spanning the face.
			c := tagged.AddVert(m.faceCentroid(fi))
			tris = tris[:0]
			for i := range f.Verts {
				tris = append(tris, [3]int{c, f.Verts[i], f.Verts[(i+1)%len(f.Verts)]})
			}
		}
		for _, tr := range tris {
			ti := tagged.AddFace(tr[:], f.Tag, f.Smooth)
			tagged.Faces[ti].Material = f.Material
			if open[fi] {
				tagged.Faces[ti].Tag = "rim"
			}
			triOpen = append(triOpen, open[fi])
		}
	}
	for k, w := range m.SharpEdges {
		tagged.SetEdgeSharp(k.A, k.B, w)
	}
	t := math.Abs(opts.Thickness)
	wall := NewPolyMesh()
	wall.Verts = tagged.Verts
	for fi, f := range tagged.Faces {
		if !triOpen[fi] {
			wall.AddFace(f.Verts, f.Tag, f.Smooth)
		}
	}
	// grow returns the part with its kept faces moved kept*t and its open faces opened*t along their normals, and the loops this folds cut away.
	grow := func(kept, opened float64) (*PolyMesh, error) {
		dist := make([]float64, len(tagged.Faces))
		for fi := range tagged.Faces {
			dist[fi] = kept * t
			if triOpen[fi] {
				dist[fi] = opened * t
			}
		}
		res, err := resolveSelfCrossings(offsetFaces(tagged, dist))
		if err != nil || kept == 0 {
			return res, err
		}
		if res = dropStrayComponents(res, wall, math.Abs(kept)*t); len(res.Faces) == 0 || res.CheckTopology().Volume <= shellVolumeEps*m.CheckTopology().Volume {
			return nil, fmt.Errorf("shell: the wall is thicker than the part")
		}
		return res, nil
	}
	body, tool := tagged, (*PolyMesh)(nil)
	if opts.Thickness > 0 {
		tool, err = grow(-1, 1)
	} else if body, err = grow(1, 0); err == nil {
		tool, err = grow(0, 1)
	}
	if err != nil {
		return nil, err
	}
	if opts.InnerMaterial != "" {
		for fi := range tool.Faces {
			tool.Faces[fi].Material = opts.InnerMaterial
		}
	}
	out, err := Boolean(body, tool, BoolSubtract)
	if err != nil {
		return nil, err
	}
	if n, _ := out.SelfIntersections(); n > 0 {
		return nil, fmt.Errorf("shell: the wall still crosses itself")
	}
	return out, nil
}

// shellOpenFaces returns the faces of m that opts opens.
func shellOpenFaces(m *PolyMesh, opts ShellOptions) (map[int]bool, error) {
	open := make(map[int]bool)
	if opts.OpenTop {
		for _, fi := range m.SelectFaces(FaceSelector{Kind: "top"}) {
			open[fi] = true
		}
	}
	if opts.HasOpenFaces {
		for _, fi := range m.SelectFaces(opts.OpenFaces) {
			open[fi] = true
		}
	}
	if len(open) == len(m.Faces) {
		return nil, fmt.Errorf("shell: openFaces removed all faces of the mesh")
	}
	return open, nil
}

// faceOffsetMoves returns, for each canonical vertex of m (canon from weldedVerts), where it moves when every face fi moves dist[fi] along its outward normal: where its faces' offset planes meet, solved in the least-squares sense and clamped as planeOffsetDirection does.
func faceOffsetMoves(m *PolyMesh, canon []int, dist []float64) []Vec3 {
	moved := make([]Vec3, len(m.Verts))
	type plane struct {
		n Vec3
		d float64
	}
	vertPlanes := make(map[int][]plane)
	// A face of negligible area, such as one an offset has nearly collapsed, has no reliable normal and steers none of its vertices.
	b := m.Bounds()
	minArea := 1e-12 * b.Max.Sub(b.Min).LenSq()
	for fi, f := range m.Faces {
		na := m.FaceNormalArea(f.Verts)
		if na.Len() <= minArea {
			continue
		}
		n := na.Norm()
		seen := make(map[int]bool, len(f.Verts))
		for _, vi := range f.Verts {
			if cv := canon[vi]; !seen[cv] {
				seen[cv] = true
				vertPlanes[cv] = append(vertPlanes[cv], plane{n, dist[fi]})
			}
		}
	}
	for cv, ps := range vertPlanes {
		// Merge nearly parallel planes, averaging their offsets, as planeOffsetDirection merges normals.
		var uniq []plane
		var count []float64
		for _, p := range ps {
			merged := false
			for i := range uniq {
				if p.n.Dot(uniq[i].n) > 0.9995 {
					uniq[i].d = (uniq[i].d*count[i] + p.d) / (count[i] + 1)
					count[i]++
					merged = true
					break
				}
			}
			if !merged {
				uniq = append(uniq, p)
				count = append(count, 1)
			}
		}
		maxD := 0.0
		for _, p := range uniq {
			maxD = math.Max(maxD, math.Abs(p.d))
		}
		var x Vec3
		switch len(uniq) {
		case 1:
			x = uniq[0].n.Scale(uniq[0].d)
		case 2:
			n1, n2, c := uniq[0].n, uniq[1].n, uniq[0].n.Dot(uniq[1].n)
			if det := 1 - c*c; det > 1e-8 {
				a := (uniq[0].d - c*uniq[1].d) / det
				b := (uniq[1].d - c*uniq[0].d) / det
				x = n1.Scale(a).Add(n2.Scale(b))
			} else {
				x = n1.Add(n2).Norm().Scale((uniq[0].d + uniq[1].d) / 2)
			}
		default:
			var A [3][3]float64
			var b [3]float64
			for _, p := range uniq {
				v := [3]float64{p.n.X, p.n.Y, p.n.Z}
				for r := range 3 {
					b[r] += p.d * v[r]
					for c := range 3 {
						A[r][c] += v[r] * v[c]
					}
				}
			}
			var ok bool
			if x, ok = solve3x3(A, b); !ok {
				for i := range 3 {
					A[i][i] += 1e-6
				}
				if x, ok = solve3x3(A, b); !ok {
					var avg Vec3
					for _, p := range uniq {
						avg = avg.Add(p.n.Scale(p.d))
					}
					x = avg.Scale(1 / float64(len(uniq)))
				}
			}
		}
		moved[cv] = clampVecLen(x, 3*maxD)
	}
	return moved
}

// offsetFaces returns a copy of m with every face fi moved dist[fi] along its outward normal, each vertex by faceOffsetMoves. It crosses itself where a face is narrower than the offset.
func offsetFaces(m *PolyMesh, dist []float64) *PolyMesh {
	out := m.Clone()
	canon := m.weldedVerts()
	moved := faceOffsetMoves(m, canon, dist)
	maxD := 0.0
	for _, d := range dist {
		maxD = math.Max(maxD, math.Abs(d))
	}
	// Vertices the offset brings within a thousandth of it of one another, as those of a round almost exactly as tight as the offset, are snapped together, so the faces between them collapse instead of leaving slivers no crossing can be cut along.
	snap := newPointWelder(1e-3 * maxD)
	for vi := range out.Verts {
		out.Verts[vi] = snap.pts[snap.Add(out.Verts[vi].Add(moved[canon[vi]]))]
	}
	for fi := range out.Faces {
		out.Faces[fi].Surface = nil
	}
	return out
}

// maxShellThickness bisects between 0 and opts.Thickness for the thickest wall buildShell builds, rounded down to three significant digits.
func maxShellThickness(m *PolyMesh, opts ShellOptions) float64 {
	lo, hi := 0.0, math.Abs(opts.Thickness)
	sign := math.Copysign(1, opts.Thickness)
	for range 12 {
		mid := (lo + hi) / 2
		o := opts
		o.Thickness = sign * mid
		if _, err := buildShell(m, o); err == nil {
			lo = mid
		} else {
			hi = mid
		}
	}
	// Right at the limit a wall may build at one thickness and not at one a hair thinner, so the rounded one must build itself.
	for range 4 {
		if lo <= 0 {
			break
		}
		lo = FloorDigits(lo, 3)
		o := opts
		o.Thickness = sign * lo
		if _, err := buildShell(m, o); err == nil {
			return o.Thickness
		}
		lo *= 1 - 1e-4
	}
	return 0
}

// FloorDigits rounds v, which must be positive, down to n significant digits, so a limit named to that many digits is still within it.
func FloorDigits(v float64, n int) float64 {
	f := math.Pow(10, math.Floor(math.Log10(v))-float64(n-1))
	return math.Floor(v/f) * f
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
		fn := m.FaceNormalArea(f.Verts).Norm()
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
	innerFirst := len(out.Faces)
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

	if at, ok := out.shellTurned(m, keptFaces, innerFirst); ok {
		return nil, &ShellFoldError{Thickness: opts.Thickness, At: at}
	}

	if opts.Thickness < 0 {
		// Outward shell swapped inner/outer roles; ensure positive signed volume.
		out.EnsureOutwardWinding()
	}

	rep := out.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("shell: produced invalid geometry (watertight=%v, volume=%g); try a smaller thickness", rep.Watertight, rep.Volume)
	}
	// An inward wall takes a hollow out of the part, so one that leaves as much as the part holds has none: its opposite sides met or passed each other.
	if opts.Thickness > 0 && rep.Volume >= (1-shellVolumeEps)*m.CheckTopology().Volume {
		return nil, &ShellFoldError{Thickness: opts.Thickness, At: out.faceCentroid(innerFirst)}
	}
	return out, nil
}

// shellVolumeEps is the share of the part's volume under which a shell's hollow counts as none.
const shellVolumeEps = 1e-9

// shellTurned returns the centre of the first inner face of the shell s that the offset turned over, and whether there is one. Faces kept[i] of m and innerFirst+i of s are the same face, before and after, wound opposite ways. A wall thicker than half the part moves a face's edges past each other, which turns it over even when the whole inner wall passes through itself and crosses nothing any more. Faces of negligible area, before or after, have no normal to compare.
func (s *PolyMesh) shellTurned(m *PolyMesh, kept []int, innerFirst int) (Vec3, bool) {
	b := m.Bounds()
	minArea := 1e-12 * b.Max.Sub(b.Min).LenSq()
	for i, fi := range kept {
		before, after := m.FaceNormalArea(m.Faces[fi].Verts), s.FaceNormalArea(s.Faces[innerFirst+i].Verts)
		if before.Len() > minArea && after.Len() > minArea && before.Dot(after) > 0 {
			return s.faceCentroid(innerFirst + i), true
		}
	}
	return Vec3{}, false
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
		fn := m.FaceNormalArea(f.Verts).Norm()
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
		fn := m.FaceNormalArea(f.Verts).Norm()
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

// dropStrayComponents removes the closed pieces of res, an offset of a part by t resolved by resolveSelfCrossings, whose faces other than the moved openings (tagged rim) come nearer than t to wall, the part's faces that were offset. Every point of a true offset is at least t from them, less the thousandth offsetFaces may snap a vertex by, but where folds meet at a compound corner, such as a tight vertical round meeting a bevelled bottom, the winding number can also leave a small piece inside that band, which would otherwise come out as a void in the wall, and a wall thicker than the part leaves only such pieces.
func dropStrayComponents(res, wall *PolyMesh, t float64) *PolyMesh {
	parent := make([]int, len(res.Verts))
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, f := range res.Faces {
		for _, v := range f.Verts[1:] {
			if a, b := find(f.Verts[0]), find(v); a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	comps := make(map[int][]int)
	var roots []int
	for fi, f := range res.Faces {
		r := find(f.Verts[0])
		if _, ok := comps[r]; !ok {
			roots = append(roots, r)
		}
		comps[r] = append(comps[r], fi)
	}
	wallBVH := BuildMeshBVH(wall)
	drop := make(map[int]bool)
	for _, r := range roots {
		piece := NewPolyMesh()
		piece.Verts = res.Verts
		for _, fi := range comps[r] {
			if res.Faces[fi].Tag != "rim" {
				piece.AddFace(res.Faces[fi].Verts, "", false)
			}
		}
		d := wallBVH.MinDistance(BuildMeshBVH(piece))
		if d < (1-2e-3)*t {
			drop[r] = true
		}
	}
	if len(drop) == 0 {
		return res
	}
	out := res.Clone()
	out.Faces = out.Faces[:0]
	for _, f := range res.Faces {
		if !drop[find(f.Verts[0])] {
			out.Faces = append(out.Faces, f)
		}
	}
	return weldCollapsed(out)
}
