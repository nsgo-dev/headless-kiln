package cadcore

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sync"
)

// BooleanOp identifies a manifold 3D CSG boolean operation.
type BooleanOp string

const (
	BoolUnion     BooleanOp = "union"
	BoolSubtract  BooleanOp = "subtract"
	BoolIntersect BooleanOp = "intersect"
)

// EmptyBooleanError is the error of a boolean whose result holds no geometry, such as a subtraction that takes all of its target away.
type EmptyBooleanError struct{ msg string }

func (e *EmptyBooleanError) Error() string { return e.msg }

// Boolean performs a BVH-accelerated watertight manifold CSG boolean between a and b.
func Boolean(a, b *PolyMesh, op BooleanOp) (*PolyMesh, error) {
	return normalizedBoolean(a, []*PolyMesh{b}, op, booleanPair)
}

// BooleanBatch applies op between a and a slice of tool meshes bs.
// Mutually disjoint tool meshes (such as bolt-hole rings or vent arrays) are
// batched into a single BVH-accelerated boolean pass to avoid repeated
// re-triangulation and keep topology clean.
func BooleanBatch(a *PolyMesh, bs []*PolyMesh, op BooleanOp) (*PolyMesh, error) {
	return normalizedBoolean(a, bs, op, booleanBatch)
}

// normalizedBoolean runs run on copies of a and bs scaled by the power of two that brings their combined bounds to normalized size, and scales the result back. The engine's tolerances are absolute, so this makes them relative to the operands: a part modelled in metres gets the same result as in millimetres. A power of two scales exactly, so vertices come back where they would be without it.
func normalizedBoolean(a *PolyMesh, bs []*PolyMesh, op BooleanOp, run func(*PolyMesh, []*PolyMesh, BooleanOp) (*PolyMesh, error)) (*PolyMesh, error) {
	if a == nil || len(a.Faces) == 0 {
		return run(a, bs, op)
	}
	bb := a.Bounds()
	for _, b := range bs {
		if b != nil && len(b.Faces) > 0 {
			bb.ExpandBox(b.Bounds())
		}
	}
	s := normScale(bb)
	if s == 1 {
		return run(a, bs, op)
	}
	scale := func(m *PolyMesh, f float64) *PolyMesh {
		if m == nil {
			return nil
		}
		c := m.Clone()
		c.Transform(Mat4Scale(Vec3{f, f, f}))
		return c
	}
	sb := make([]*PolyMesh, len(bs))
	for i, b := range bs {
		sb[i] = scale(b, s)
	}
	out, err := run(scale(a, s), sb, op)
	if err != nil {
		return nil, err
	}
	out.Transform(Mat4Scale(Vec3{1 / s, 1 / s, 1 / s}))
	return out, nil
}

// normScale is the power of two that scales bounds b to a largest extent in [32, 64), the size the boolean engine's and CheckTopology's absolute tolerances are set for, or 1 for empty or degenerate bounds.
func normScale(b BBox) float64 {
	sz := b.Size()
	e := max(sz.X, sz.Y, sz.Z)
	if b.IsEmpty() || !(e > 0) || math.IsInf(e, 0) {
		return 1
	}
	_, exp := math.Frexp(e)
	return math.Ldexp(1, 6-exp)
}

// booleanPair is Boolean on operands already at normalized size.
func booleanPair(a *PolyMesh, bs []*PolyMesh, op BooleanOp) (*PolyMesh, error) {
	b := bs[0]
	if a == nil || len(a.Faces) == 0 {
		return nil, fmt.Errorf("boolean %s: left mesh is empty", op)
	}
	if b == nil || len(b.Faces) == 0 {
		if op == BoolUnion || op == BoolSubtract {
			return a.Clone(), nil
		}
		return nil, fmt.Errorf("boolean %s: right mesh is empty", op)
	}
	return booleanCore(a, b, op)
}

// booleanBatch is BooleanBatch on operands already at normalized size.
func booleanBatch(a *PolyMesh, bs []*PolyMesh, op BooleanOp) (*PolyMesh, error) {
	if a == nil || len(a.Faces) == 0 {
		return nil, fmt.Errorf("boolean %s: target mesh is empty", op)
	}
	var nonEmpty []*PolyMesh
	for _, b := range bs {
		if b != nil && len(b.Faces) > 0 {
			nonEmpty = append(nonEmpty, b)
		}
	}
	if len(nonEmpty) == 0 {
		if op == BoolUnion || op == BoolSubtract {
			return a.Clone(), nil
		}
		return nil, fmt.Errorf("boolean %s: tool mesh list is empty", op)
	}
	if len(nonEmpty) == 1 {
		return booleanPair(a, nonEmpty[:1], op)
	}

	if op == BoolIntersect {
		cur := a.Clone()
		for i, b := range nonEmpty {
			next, err := booleanPair(cur, []*PolyMesh{b}, BoolIntersect)
			if err != nil {
				return nil, fmt.Errorf("intersect[%d]: %w", i, err)
			}
			cur = next
		}
		return cur, nil
	}

	// Partition nonEmpty into minimal disjoint batches (by BBox) so each batch
	// runs in one BVH boolean pass without self-intersecting tools.
	bounds := make([]BBox, len(nonEmpty))
	for i, b := range nonEmpty {
		bounds[i] = b.Bounds()
	}
	type batch struct {
		indices []int
	}
	var batches []batch
	for i := range nonEmpty {
		placed := false
		for bi := range batches {
			overlaps := false
			for _, j := range batches[bi].indices {
				if BoxesOverlap(bounds[i], bounds[j], 1e-6) {
					overlaps = true
					break
				}
			}
			if !overlaps {
				batches[bi].indices = append(batches[bi].indices, i)
				placed = true
				break
			}
		}
		if !placed {
			batches = append(batches, batch{indices: []int{i}})
		}
	}

	cur := a.Clone()
	for bi, bt := range batches {
		combined := NewPolyMesh()
		for _, idx := range bt.indices {
			combined.Merge(nonEmpty[idx])
		}
		next, err := booleanPair(cur, []*PolyMesh{combined}, op)
		if err != nil {
			return nil, fmt.Errorf("boolean %s batch %d: %w", op, bi, err)
		}
		cur = next
	}
	return cur, nil
}

// --- Internal exact triangle-mesh CSG engine ---

const (
	csgWeldEps  = 1e-7
	csgPlaneEps = 1e-7
	csgCoplEps  = 1e-6
	// csgCoplCos is the cosine above which two faces' normals count as parallel for coplanarity: a sub-triangle keeps its parent face's normal, so coplanar faces differ only by rounding, while facets of two nearly tangent curved surfaces meet at a degree or two and are told apart by winding.
	csgCoplCos = 1 - 1e-6
)

type csgTri struct {
	V         [3]int // canonical vertex indices in pointWelder
	Normal    Vec3
	Tag       string
	Material  string
	Smooth    bool
	Twisted   bool
	Surface   *Surface
	Origin    int
	Source    int     // 0 = A, 1 = B
	SharpEdge [3]bool // original sharp edges (v0-v1, v1-v2, v2-v0)
}

// pointWelder gives points within eps of one another one number, that of the nearest point added before.
type pointWelder struct {
	eps     float64
	invCell float64
	pts     []Vec3
	// head has 1 + the point last added for each hash of a grid cell, and next the one added before it with the same hash. Its length is a power of two.
	head, next []int32
}

func newPointWelder(eps float64) *pointWelder {
	// Cells much wider than eps leave most points one cell to look in.
	return &pointWelder{eps: eps, invCell: 1.0 / (eps * 8.0)}
}

// reserve makes room for n points more.
func (w *pointWelder) reserve(n int) {
	if n += len(w.pts); n > len(w.head) {
		w.pts, w.next = slices.Grow(w.pts, n-len(w.pts)), slices.Grow(w.next, n-len(w.next))
		w.rehash(n)
	}
}

// rehash enlarges head to at least n entries and files every point again.
func (w *pointWelder) rehash(n int) {
	size := max(16, len(w.head))
	for size < n {
		size *= 2
	}
	w.head = make([]int32, size)
	for i, p := range w.pts {
		h := w.hash(w.cell(p.X), w.cell(p.Y), w.cell(p.Z))
		w.next[i], w.head[h] = w.head[h], int32(i+1)
	}
}

func (w *pointWelder) cell(x float64) int64 { return int64(math.Floor(x * w.invCell)) }

func (w *pointWelder) hash(x, y, z int64) uint64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(z)*0x165667b19e3779f9
	h = (h ^ h>>32) * 0xd6e8feb86659fd93
	return (h ^ h>>32) & uint64(len(w.head)-1)
}

func (w *pointWelder) Add(p Vec3) int {
	if len(w.pts) >= len(w.head) {
		w.rehash(2 * len(w.head))
	}
	epsSq := w.eps * w.eps
	bestIdx := -1
	bestDistSq := epsSq
	// A little more than eps, so rounding leaves out no cell that holds a point within it.
	reach := w.eps * 1.001
	x0, y0, z0 := w.cell(p.X-reach), w.cell(p.Y-reach), w.cell(p.Z-reach)
	nx, ny, nz := w.cell(p.X+reach)-x0, w.cell(p.Y+reach)-y0, w.cell(p.Z+reach)-z0
	for dx := int64(0); dx <= nx; dx++ {
		for dy := int64(0); dy <= ny; dy++ {
			for dz := int64(0); dz <= nz; dz++ {
				for i := w.head[w.hash(x0+dx, y0+dy, z0+dz)]; i != 0; i = w.next[i-1] {
					idx := int(i - 1)
					dSq := w.pts[idx].Sub(p).LenSq()
					if dSq <= bestDistSq {
						if dSq < bestDistSq || bestIdx < 0 || idx < bestIdx {
							bestDistSq = dSq
							bestIdx = idx
						}
					}
				}
			}
		}
	}
	if bestIdx >= 0 {
		return bestIdx
	}
	idx := len(w.pts)
	h := w.hash(w.cell(p.X), w.cell(p.Y), w.cell(p.Z))
	w.pts, w.next = append(w.pts, p), append(w.next, w.head[h])
	w.head[h] = int32(idx + 1)
	return idx
}

func meshToCSGTris(m *PolyMesh, src int, w *pointWelder) ([]csgTri, []BVHTri) {
	vertMap := make([]int, len(m.Verts))
	w.reserve(len(m.Verts))
	for i, p := range m.Verts {
		vertMap[i] = w.Add(p)
	}
	ctris := make([]csgTri, 0, len(m.Faces))
	btris := make([]BVHTri, 0, len(m.Faces))
	sharp := func(a, b int) bool { return len(m.SharpEdges) > 0 && m.IsEdgeSharp(a, b) }
	var one [1][3]int
	for _, f := range m.Faces {
		for _, t := range m.faceTriangles(f.Verts, &one) {
			v0, v1, v2 := vertMap[t[0]], vertMap[t[1]], vertMap[t[2]]
			if v0 == v1 || v1 == v2 || v2 == v0 {
				continue
			}
			p0, p1, p2 := w.pts[v0], w.pts[v1], w.pts[v2]
			cr := p1.Sub(p0).Cross(p2.Sub(p0))
			if cr.LenSq() < 1e-22 {
				continue
			}
			n := cr.Norm()
			idx := len(ctris)
			ctris = append(ctris, csgTri{
				V:        [3]int{v0, v1, v2},
				Normal:   n,
				Tag:      f.Tag,
				Material: f.Material,
				Smooth:   f.Smooth,
				Twisted:  f.Twisted,
				Surface:  f.Surface,
				Origin:   f.Origin,
				Source:   src,
				SharpEdge: [3]bool{
					sharp(t[0], t[1]),
					sharp(t[1], t[2]),
					sharp(t[2], t[0]),
				},
			})
			bb := EmptyBBox()
			bb.Expand(p0)
			bb.Expand(p1)
			bb.Expand(p2)
			btris = append(btris, BVHTri{
				V:      [3]Vec3{p0, p1, p2},
				Normal: n,
				Bounds: bb,
				Index:  idx,
			})
		}
	}
	return ctris, btris
}

type csgSeg struct {
	a, b int // canonical vertex indices in pointWelder
}

// both runs f and g at once.
func both(f, g func()) {
	var wg sync.WaitGroup
	wg.Go(f)
	g()
	wg.Wait()
}

func booleanCore(a, b *PolyMesh, op BooleanOp) (*PolyMesh, error) {
	welder := newPointWelder(csgWeldEps)
	trisA, bvhTrisA := meshToCSGTris(a, 0, welder)
	trisB, bvhTrisB := meshToCSGTris(b, 1, welder)
	if len(trisA) == 0 || len(trisB) == 0 {
		return nil, fmt.Errorf("boolean %s: degenerate input mesh", op)
	}

	var bvhA, bvhB *TriBVH
	both(func() { bvhA = NewTriBVH(bvhTrisA) }, func() { bvhB = NewTriBVH(bvhTrisB) })

	// 1. Find all overlapping triangle pairs via BVH.
	pairs := bvhA.OverlapPairs(bvhB, csgCoplEps)

	// Fast path when A and B surfaces have no overlapping triangle AABBs.
	if len(pairs) == 0 {
		return booleanDisjoint(a, b, bvhA, bvhB, op)
	}

	segsA := make(map[int][]csgSeg)
	segsB := make(map[int][]csgSeg)
	var allIsectPts []int
	seenIsectPt := make(map[int]bool)
	recordPt := func(vi int) {
		if !seenIsectPt[vi] {
			seenIsectPt[vi] = true
			allIsectPts = append(allIsectPts, vi)
		}
	}

	// 2. Compute exact 3D intersection segments for every overlapping pair.
	for _, pair := range pairs {
		iA, iB := pair[0], pair[1]
		tA, tB := &trisA[iA], &trisB[iB]
		pA := [3]Vec3{welder.pts[tA.V[0]], welder.pts[tA.V[1]], welder.pts[tA.V[2]]}
		pB := [3]Vec3{welder.pts[tB.V[0]], welder.pts[tB.V[1]], welder.pts[tB.V[2]]}

		sA, sB := intersectTriangles3D(pA, tA.Normal, pB, tB.Normal)
		for _, s := range sA {
			v0 := welder.Add(s[0])
			v1 := welder.Add(s[1])
			if v0 != v1 {
				segsA[iA] = append(segsA[iA], csgSeg{v0, v1})
				recordPt(v0)
				recordPt(v1)
			}
		}
		for _, s := range sB {
			v0 := welder.Add(s[0])
			v1 := welder.Add(s[1])
			if v0 != v1 {
				segsB[iB] = append(segsB[iB], csgSeg{v0, v1})
				recordPt(v0)
				recordPt(v1)
			}
		}
	}

	// 3. Propagate intersection points onto any boundary edge of ANY triangle in A or B
	// so adjacent triangles split their shared edges at identical canonical vertices (zero T-junctions).
	edgePtsA := make(map[int][]int)
	edgePtsB := make(map[int][]int)
	var candBuf []int
	for _, vi := range allIsectPts {
		p := welder.pts[vi]
		candBuf = bvhA.QueryPoint(p, csgWeldEps*2, candBuf[:0])
		for _, ti := range candBuf {
			if pointStrictlyOnTriEdge(p, welder.pts[trisA[ti].V[0]], welder.pts[trisA[ti].V[1]], welder.pts[trisA[ti].V[2]], csgWeldEps*2) {
				edgePtsA[ti] = append(edgePtsA[ti], vi)
			}
		}
		candBuf = bvhB.QueryPoint(p, csgWeldEps*2, candBuf[:0])
		for _, ti := range candBuf {
			if pointStrictlyOnTriEdge(p, welder.pts[trisB[ti].V[0]], welder.pts[trisB[ti].V[1]], welder.pts[trisB[ti].V[2]], csgWeldEps*2) {
				edgePtsB[ti] = append(edgePtsB[ti], vi)
			}
		}
	}

	// 4. Conformally split touched triangles using 2D PSLG arrangement, then heal any
	// residual edge T-junctions created by secondary 2D crossings.
	seamA, seamB := make(map[EdgeKey]bool), make(map[EdgeKey]bool)
	splitA := splitCSGTriangles(trisA, segsA, edgePtsA, welder, seamA)
	splitB := splitCSGTriangles(trisB, segsB, edgePtsB, welder, seamB)
	both(func() { splitA = healTJunctions(splitA, welder, seamA) }, func() { splitB = healTJunctions(splitB, welder, seamB) })

	// 5. Classify every sub-triangle of A against B and every sub-triangle of B against A.
	var keepA, keepB []bool
	both(func() { keepA = classifyPatches(splitA, 0, bvhB, welder, op, seamA) }, func() { keepB = classifyPatches(splitB, 1, bvhA, welder, op, seamB) })
	kept := make([]csgTri, 0, len(splitA)+len(splitB))
	for i, t := range splitA {
		if keepA[i] {
			kept = append(kept, t)
		}
	}
	for i, t := range splitB {
		if keepB[i] {
			if op == BoolSubtract {
				// Flip winding of inner cutter triangles for subtraction; the walls a cutter leaves are inner faces.
				t.Tag = "inner"
				t.V[1], t.V[2] = t.V[2], t.V[1]
				t.Normal = t.Normal.Neg()
				t.SharpEdge[0], t.SharpEdge[2] = t.SharpEdge[2], t.SharpEdge[0]
			}
			kept = append(kept, t)
		}
	}

	if len(kept) == 0 {
		return nil, &EmptyBooleanError{fmt.Sprintf("boolean %s produced empty geometry", op)}
	}

	// 6. Assemble output PolyMesh with compact vertex indices and sharp seam detection.
	out := NewPolyMesh()
	out.Faces = make([]Face, 0, len(kept))
	vRemap := make([]int32, len(welder.pts)) // 1 + the vertex in out
	getVert := func(vi int) int {
		if vRemap[vi] == 0 {
			vRemap[vi] = int32(out.AddVert(welder.pts[vi]) + 1)
		}
		return int(vRemap[vi] - 1)
	}

	edges := newEdgeIndex(len(welder.pts), len(kept)*3/2+16)
	edgeSrc := make([]uint8, 0, len(kept)*3/2+16) // bitmask: 1=A, 2=B
	var corners cornerPool
	for _, t := range kept {
		v0, v1, v2 := getVert(t.V[0]), getVert(t.V[1]), getVert(t.V[2])
		if v0 == v1 || v1 == v2 || v2 == v0 {
			continue
		}
		vs := [3]int{v0, v1, v2}
		out.Faces = append(out.Faces, Face{Verts: corners.copyOf(vs[:]), Tag: t.Tag, Material: t.Material, Smooth: t.Smooth, Twisted: t.Twisted, Surface: t.Surface, Origin: t.Origin})
		bit := uint8(1) << t.Source
		for e := range 3 {
			a, b := vs[e], vs[(e+1)%3]
			id := edges.add(a, b)
			if id == len(edgeSrc) {
				edgeSrc = append(edgeSrc, 0)
			}
			// New boolean intersection seam edges (shared between A and B) are sharp too.
			if edgeSrc[id] |= bit; t.SharpEdge[e] || edgeSrc[id] == 3 {
				out.SetEdgeSharp(a, b, 1.0)
			}
		}
	}

	rep := out.CheckTopology()
	if rep.BoundaryEdges > 0 {
		// Near-degenerate crossings, such as two operands' triangle diagonals passing within the weld distance of one another, can leave one crossing as a few points just farther apart than csgWeldEps, the triangles around them meeting along a crack; welding the crack's ends closes it when they lie within csgCoplEps.
		if closed := closeCracks(out, csgCoplEps); closed != nil {
			if crep := closed.CheckTopology(); crep.Watertight && crep.NonManifoldEdges == 0 && crep.BoundaryEdges == 0 && crep.OrientationErrors == 0 {
				out, rep = closed, crep
			}
		}
	}
	if !rep.Watertight || rep.NonManifoldEdges > 0 || rep.BoundaryEdges > 0 || rep.OrientationErrors > 0 {
		return nil, fmt.Errorf("boolean %s produced non-manifold geometry (boundary=%d, nonManifold=%d, orientErr=%d)",
			op, rep.BoundaryEdges, rep.NonManifoldEdges, rep.OrientationErrors)
	}
	if rep.Volume <= 0 {
		return nil, fmt.Errorf("boolean %s produced non-positive volume (%g)", op, rep.Volume)
	}
	merged := mergeCoplanarTriangles(weldCollapsed(out))
	if mrep := merged.CheckTopology(); !mrep.Watertight {
		return nil, fmt.Errorf("boolean %s: merging coplanar faces broke the mesh (boundary=%d, nonManifold=%d, orientErr=%d)",
			op, mrep.BoundaryEdges, mrep.NonManifoldEdges, mrep.OrientationErrors)
	}
	return merged, nil
}

// closeCracks returns m with the ends of its open edges that lie within eps of one another welded into one vertex and the faces that collapse dropped, or nil when no two ends are that close.
func closeCracks(m *PolyMesh, eps float64) *PolyMesh {
	canon := m.weldedVerts()
	count := make(map[EdgeKey]int, len(m.Faces)*3)
	for _, f := range m.Faces {
		for i, v := range f.Verts {
			a, b := canon[v], canon[f.Verts[(i+1)%len(f.Verts)]]
			if a != b {
				count[MakeEdgeKey(a, b)]++
			}
		}
	}
	var ends []int
	seen := make(map[int]bool)
	for e, n := range count {
		if n != 1 {
			continue
		}
		for _, v := range [2]int{e.A, e.B} {
			if !seen[v] {
				seen[v] = true
				ends = append(ends, v)
			}
		}
	}
	slices.Sort(ends)
	w := newPointWelder(eps)
	firstOf := make(map[int]int, len(ends))
	merged := false
	for _, v := range ends {
		wi := w.Add(m.Verts[v])
		if f, ok := firstOf[wi]; ok {
			canon[v] = f
			merged = true
		} else {
			firstOf[wi] = v
		}
	}
	if !merged {
		return nil
	}
	for i, c := range canon {
		canon[i] = canon[c]
	}
	// The faces as they are once welded, less those that collapse and the pairs that become one face both ways round, slivers along the crack that enclose nothing.
	rings := make([][]int, len(m.Faces))
	byVerts := make(map[string][]int)
	for i, f := range m.Faces {
		vs := make([]int, 0, len(f.Verts))
		for _, v := range f.Verts {
			vs = append(vs, canon[v])
		}
		if vs = dedupRing(vs); len(vs) < 3 {
			continue
		}
		rings[i] = vs
		key := fmt.Sprint(slices.Sorted(slices.Values(vs)))
		byVerts[key] = append(byVerts[key], i)
	}
	for _, fs := range byVerts {
		for x := 0; x < len(fs); x++ {
			for y := x + 1; y < len(fs); y++ {
				if p, q := rings[fs[x]], rings[fs[y]]; p != nil && q != nil && reversedRing(p, q) {
					rings[fs[x]], rings[fs[y]] = nil, nil
				}
			}
		}
	}
	out := NewPolyMesh()
	remap := make([]int, len(m.Verts))
	for i := range remap {
		remap[i] = -1
	}
	vert := func(c int) int {
		if remap[c] < 0 {
			remap[c] = out.AddVert(m.Verts[c])
		}
		return remap[c]
	}
	for i, f := range m.Faces {
		if rings[i] == nil {
			continue
		}
		vs := make([]int, len(rings[i]))
		for j, c := range rings[i] {
			vs[j] = vert(c)
		}
		fi := out.AddFace(vs, f.Tag, f.Smooth)
		out.Faces[fi].Material = f.Material
		out.Faces[fi].Surface = f.Surface
		out.Faces[fi].Twisted = f.Twisted
		out.Faces[fi].Origin = f.Origin
	}
	for k, sw := range m.SharpEdges {
		if a, b := remap[canon[k.A]], remap[canon[k.B]]; a >= 0 && b >= 0 && a != b {
			out.SetEdgeSharp(a, b, sw)
		}
	}
	return out
}

// reversedRing reports whether ring q runs through the vertices of ring p in the opposite direction.
func reversedRing(p, q []int) bool {
	n := len(p)
	if len(q) != n {
		return false
	}
	k := slices.Index(q, p[0])
	if k < 0 {
		return false
	}
	for i := range n {
		if q[((k-i)%n+n)%n] != p[i] {
			return false
		}
	}
	return true
}

func booleanDisjoint(a, b *PolyMesh, bvhA, bvhB *TriBVH, op BooleanOp) (*PolyMesh, error) {
	// Test containment using one vertex of A in B and one vertex of B in A.
	aInB := bvhB.Inside(a.Verts[0])
	bInA := bvhA.Inside(b.Verts[0])

	switch op {
	case BoolUnion:
		if aInB {
			return b.Clone(), nil
		}
		if bInA {
			return a.Clone(), nil
		}
		out := a.Clone()
		out.Merge(b)
		return out, nil
	case BoolSubtract:
		if aInB {
			return nil, &EmptyBooleanError{"boolean subtract removed entire target solid"}
		}
		if bInA {
			// B is an internal cavity inside A.
			out := a.Clone()
			cav := b.Clone()
			cav.FlipWinding()
			for i := range cav.Faces {
				cav.Faces[i].Tag = "inner"
			}
			out.Merge(cav)
			return out, nil
		}
		return a.Clone(), nil
	case BoolIntersect:
		if aInB {
			return a.Clone(), nil
		}
		if bInA {
			return b.Clone(), nil
		}
		return nil, &EmptyBooleanError{"boolean intersect produced empty geometry (solids are disjoint)"}
	default:
		return nil, fmt.Errorf("unknown boolean op %q", op)
	}
}

// csgSliverDist is the distance, at normalized size, within which a sub-triangle's centroid is too close to the other operand's surface for its winding number to classify it: a sliver along a seam where two faces nearly touch, whose side is decided by rounding.
const csgSliverDist = 1e-5

// classifyPatches decides which sub-triangles of one operand to keep. Triangles joined by an edge that is not on the intersection seam lie on the same side of the other operand, so a triangle whose centroid is within csgSliverDist of the other surface takes the decision of the clearly classified triangles of its patch when they agree; otherwise, and for every other triangle, its own classification stands.
func classifyPatches(tris []csgTri, src int, other *TriBVH, w *pointWelder, op BooleanOp, seam map[EdgeKey]bool) []bool {
	keep := make([]bool, len(tris))
	onOther := make([]bool, len(tris)) // whether lying on the other operand's surface settled it
	clear := make([]bool, len(tris))
	inChunks(len(tris), func(start, end int) {
		var cands []int
		for i := start; i < end; i++ {
			keep[i], onOther[i], cands = keepOnSurface(&tris[i], src, other, w, op, cands[:0])
			clear[i] = true
			if onOther[i] {
				continue
			}
			t := &tris[i]
			cent := w.pts[t.V[0]].Add(w.pts[t.V[1]]).Add(w.pts[t.V[2]]).Scale(1.0 / 3.0)
			cands = other.QueryPoint(cent, csgSliverDist, cands[:0])
			for _, ti := range cands {
				ot := &other.tris[ti]
				if pointTriDistSq(cent, ot.V[0], ot.V[1], ot.V[2]) <= csgSliverDist*csgSliverDist {
					clear[i] = false
					break
				}
			}
		}
	})
	edges, edgesOf := triEdges(tris, len(w.pts))
	in := insideOf(tris, other, w, edges.len(), edgesOf)
	for i := range tris {
		if !onOther[i] {
			// A union keeps what lies outside the other operand, an intersection what lies inside, and a subtraction the former of A and the latter of B.
			keep[i] = in(i) == (op == BoolIntersect || op == BoolSubtract && src == 1)
		}
	}
	parent := make([]int32, len(tris))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int) int32 {
		x := int32(i)
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	// owner has 1 + the first triangle at each edge, or -1 for an edge on the seam.
	owner := make([]int32, edges.len())
	for k := range seam {
		if e := edges.find(k.A, k.B); e >= 0 {
			owner[e] = -1
		}
	}
	for i := range tris {
		for _, e := range edgesOf[i] {
			switch j := owner[e]; {
			case j == 0:
				owner[e] = int32(i + 1)
			case j > 0:
				if ri, rj := find(i), find(int(j-1)); ri != rj {
					parent[max(ri, rj)] = min(ri, rj)
				}
			}
		}
	}
	// votes[root] has bit 1 when a clear triangle of the patch is kept and bit 2 when one is dropped.
	votes := make([]uint8, len(tris))
	for i := range tris {
		if clear[i] {
			bit := uint8(2)
			if keep[i] {
				bit = 1
			}
			votes[find(i)] |= bit
		}
	}
	for i := range tris {
		if clear[i] {
			continue
		}
		switch votes[find(i)] {
		case 1:
			keep[i] = true
		case 2:
			keep[i] = false
		}
	}
	return keep
}

// insideOf returns whether the centroid of the ith of tris lies inside other, as TriBVH.Inside has it. The winding number of a closed surface is the same all over a region the surface does not reach, so for a closed other the answer for one triangle holds for its neighbour across an edge when a box around both centroids, csgSliverDist wider on each side, meets none of other's triangles. It spreads from each triangle that is asked for to all it reaches so, and few triangles but those along the seam take a test of their own. edgesOf numbers the edges of each triangle below edges.
func insideOf(tris []csgTri, other *TriBVH, w *pointWelder, edges int, edgesOf [][3]int32) func(i int) bool {
	cent := func(i int) Vec3 {
		v := &tris[i].V
		return w.pts[v[0]].Add(w.pts[v[1]]).Add(w.pts[v[2]]).Scale(1.0 / 3.0)
	}
	if !other.closedSurface() {
		return func(i int) bool { return other.Inside(cent(i)) }
	}
	// next holds the triangle across each edge, -1 for none.
	next := make([][3]int32, len(tris))
	sides := make([][2]int32, edges) // 1 + the triangle last seen at each edge, and which of its edges that is
	for i := range tris {
		for e, k := range edgesOf[i] {
			next[i][e] = -1
			if s := sides[k]; s[0] > 0 {
				next[i][e], next[s[0]-1][s[1]] = s[0]-1, int32(i)
			}
			sides[k] = [2]int32{int32(i + 1), int32(e)}
		}
	}
	const outside, inside = 1, 2
	known := make([]uint8, len(tris))
	var reach []int32
	return func(i int) bool {
		if known[i] == 0 {
			known[i] = outside
			if other.Inside(cent(i)) {
				known[i] = inside
			}
			reach = append(reach[:0], int32(i))
			for len(reach) > 0 {
				a := reach[len(reach)-1]
				reach = reach[:len(reach)-1]
				ca := cent(int(a))
				for _, b := range next[a] {
					if b < 0 || known[b] != 0 {
						continue
					}
					box := EmptyBBox()
					box.Expand(ca)
					box.Expand(cent(int(b)))
					if !other.meetsBox(box, csgSliverDist) {
						known[b] = known[a]
						reach = append(reach, b)
					}
				}
			}
		}
		return known[i] == inside
	}
}

// keepOnSurface reports whether sub-triangle t of operand src is kept by op because it lies coplanar on the other operand's surface, and whether it does lie there. buf is room for candidates, returned for the next call.
func keepOnSurface(t *csgTri, src int, otherBVH *TriBVH, w *pointWelder, op BooleanOp, buf []int) (keep, on bool, _ []int) {
	p0, p1, p2 := w.pts[t.V[0]], w.pts[t.V[1]], w.pts[t.V[2]]
	cent := p0.Add(p1).Add(p2).Scale(1.0 / 3.0)

	// Check if the triangle lies coplanar on a triangle of the other mesh: its centroid on that triangle and every vertex on its plane. The centroid alone is not enough: a sliver along the seam of two nearly tangent faces, such as two 128-sided cylinders of almost equal radius, has its centroid within tolerance of the other face while a vertex stands off it, and must be classified by winding instead.
	onPlane := func(ot *BVHTri) bool {
		for _, p := range [3]Vec3{p0, p1, p2} {
			if math.Abs(p.Sub(ot.V[0]).Dot(ot.Normal)) > csgCoplEps {
				return false
			}
		}
		return true
	}
	buf = otherBVH.QueryPoint(cent, csgCoplEps*2, buf)
	for _, ti := range buf {
		ot := &otherBVH.tris[ti]
		if pointTriDistSq(cent, ot.V[0], ot.V[1], ot.V[2]) <= csgCoplEps*csgCoplEps {
			dot := t.Normal.Dot(ot.Normal)
			if math.Abs(dot) > csgCoplCos && onPlane(ot) {
				// Coplanar faces are always resolved by A (src == 0) to prevent duplicates.
				return src == 0 && (dot > 0) == (op != BoolSubtract), true, buf
			}
		}
	}
	return false, false, buf
}

func pointStrictlyOnTriEdge(p, a, b, c Vec3, eps float64) bool {
	epsSq := eps * eps
	edges := [3][2]Vec3{{a, b}, {b, c}, {c, a}}
	for _, e := range edges {
		ab := e[1].Sub(e[0])
		lSq := ab.LenSq()
		if lSq < 1e-20 {
			continue
		}
		t := p.Sub(e[0]).Dot(ab) / lSq
		if t <= 1e-6 || t >= 1.0-1e-6 {
			continue
		}
		proj := e[0].Add(ab.Scale(t))
		if p.Sub(proj).LenSq() <= epsSq {
			return true
		}
	}
	return false
}

// intersectTriangles3D computes the intersection segment(s) between triangles pA and pB,
// returning segments to record on A and segments to record on B.
func intersectTriangles3D(pA [3]Vec3, nA Vec3, pB [3]Vec3, nB Vec3) ([][2]Vec3, [][2]Vec3) {
	// Signed distances of pB's vertices to pA's plane.
	dB := [3]float64{
		pB[0].Sub(pA[0]).Dot(nA),
		pB[1].Sub(pA[0]).Dot(nA),
		pB[2].Sub(pA[0]).Dot(nA),
	}
	// Check coplanar case.
	if math.Abs(dB[0]) <= csgPlaneEps && math.Abs(dB[1]) <= csgPlaneEps && math.Abs(dB[2]) <= csgPlaneEps {
		sA := clipTriEdgesToTri(pB, pA, nA)
		sB := clipTriEdgesToTri(pA, pB, nB)
		return sA, sB
	}
	// All of B strictly on one side of A's plane?
	if (dB[0] > csgPlaneEps && dB[1] > csgPlaneEps && dB[2] > csgPlaneEps) ||
		(dB[0] < -csgPlaneEps && dB[1] < -csgPlaneEps && dB[2] < -csgPlaneEps) {
		return nil, nil
	}

	dA := [3]float64{
		pA[0].Sub(pB[0]).Dot(nB),
		pA[1].Sub(pB[0]).Dot(nB),
		pA[2].Sub(pB[0]).Dot(nB),
	}
	if (dA[0] > csgPlaneEps && dA[1] > csgPlaneEps && dA[2] > csgPlaneEps) ||
		(dA[0] < -csgPlaneEps && dA[1] < -csgPlaneEps && dA[2] < -csgPlaneEps) {
		return nil, nil
	}

	// Compute line of intersection direction L = nA x nB.
	lineDir := nA.Cross(nB)
	if lineDir.LenSq() < 1e-16 {
		return nil, nil
	}
	lineDir = lineDir.Norm()

	segA, okA := triPlaneSlice(pA, dA)
	segB, okB := triPlaneSlice(pB, dB)
	if !okA || !okB {
		return nil, nil
	}

	// Project both segments onto lineDir and take their 1D overlap.
	orig := segA[0]
	tA0 := 0.0
	tA1 := segA[1].Sub(orig).Dot(lineDir)
	if tA0 > tA1 {
		tA0, tA1 = tA1, tA0
		segA[0], segA[1] = segA[1], segA[0]
	}
	tB0 := segB[0].Sub(orig).Dot(lineDir)
	tB1 := segB[1].Sub(orig).Dot(lineDir)
	if tB0 > tB1 {
		tB0, tB1 = tB1, tB0
		segB[0], segB[1] = segB[1], segB[0]
	}

	tMin := math.Max(tA0, tB0)
	tMax := math.Min(tA1, tB1)
	if tMax-tMin <= 1e-9 {
		return nil, nil
	}

	var q0, q1 Vec3
	if tA0 >= tB0 {
		q0 = segA[0]
	} else {
		q0 = segB[0]
	}
	if tA1 <= tB1 {
		q1 = segA[1]
	} else {
		q1 = segB[1]
	}
	if q1.Sub(q0).LenSq() <= 1e-18 {
		return nil, nil
	}
	seg := [][2]Vec3{{q0, q1}}
	return seg, seg
}

// triPlaneSlice returns the 3D segment where triangle pts crosses the plane with
// vertex signed distances d.
func triPlaneSlice(pts [3]Vec3, d [3]float64) ([2]Vec3, bool) {
	var hits [4]Vec3
	n := 0
	for i := range 3 {
		if math.Abs(d[i]) <= csgPlaneEps {
			hits[n] = pts[i]
			n++
		}
	}
	for i := range 3 {
		j := (i + 1) % 3
		if (d[i] > csgPlaneEps && d[j] < -csgPlaneEps) || (d[i] < -csgPlaneEps && d[j] > csgPlaneEps) {
			t := d[i] / (d[i] - d[j])
			hits[n] = pts[i].Lerp(pts[j], t)
			n++
		}
	}
	if n < 2 {
		return [2]Vec3{}, false
	}
	// Pick the two farthest points among hits.
	bestD := -1.0
	var out [2]Vec3
	for i := range n {
		for j := i + 1; j < n; j++ {
			dSq := hits[j].Sub(hits[i]).LenSq()
			if dSq > bestD {
				bestD = dSq
				out[0], out[1] = hits[i], hits[j]
			}
		}
	}
	return out, bestD > 1e-18
}

// clipTriEdgesToTri clips each edge of src against coplanar triangle dst in dst's 2D plane.
func clipTriEdgesToTri(src, dst [3]Vec3, nDst Vec3) [][2]Vec3 {
	uAxis, vAxis := triFrame2D(dst[0], dst[1], nDst)
	proj := func(p Vec3) Vec2 {
		d := p.Sub(dst[0])
		return Vec2{d.Dot(uAxis), d.Dot(vAxis)}
	}
	unproj := func(q Vec2) Vec3 {
		return dst[0].Add(uAxis.Scale(q.X)).Add(vAxis.Scale(q.Y))
	}
	poly := [3]Vec2{proj(dst[0]), proj(dst[1]), proj(dst[2])}
	var out [][2]Vec3
	for i := range 3 {
		a := proj(src[i])
		b := proj(src[(i+1)%3])
		if ca, cb, ok := clipSegToTri2D(a, b, poly); ok {
			out = append(out, [2]Vec3{unproj(ca), unproj(cb)})
		}
	}
	return out
}

func triFrame2D(p0, p1, n Vec3) (Vec3, Vec3) {
	u := p1.Sub(p0).Norm()
	v := n.Cross(u).Norm()
	return u, v
}

// clipSegToTri2D clips 2D segment [a, b] against CCW triangle poly using Liang-Barsky.
func clipSegToTri2D(a, b Vec2, poly [3]Vec2) (Vec2, Vec2, bool) {
	t0, t1 := 0.0, 1.0
	d := b.Sub(a)
	for i := range 3 {
		e0 := poly[i]
		e1 := poly[(i+1)%3]
		edge := e1.Sub(e0)
		// Inward normal for CCW triangle: (-edge.Y, edge.X).
		// Signed distance = edge.Cross(p - e0) >= 0 inside.
		num := edge.Cross(a.Sub(e0))
		den := -edge.Cross(d)
		// Parallel is judged by angle, not by the cross product's size: along an edge 10 units long, rounding alone can lift the cross product above a fixed threshold, and the bogus crossing then cuts the segment short.
		edgeLen := edge.Len()
		if math.Abs(den) <= 1e-10*edgeLen*d.Len() {
			if num < -1e-9*edgeLen {
				return Vec2{}, Vec2{}, false
			}
			continue
		}
		t := num / den
		if den < 0 {
			// Entering half-plane
			if t > t0 {
				t0 = t
			}
		} else {
			// Leaving half-plane
			if t < t1 {
				t1 = t
			}
		}
		if t0 > t1+1e-9 {
			return Vec2{}, Vec2{}, false
		}
	}
	if t1-t0 <= 1e-9 {
		return Vec2{}, Vec2{}, false
	}
	ca := a.Add(d.Scale(t0))
	cb := a.Add(d.Scale(t1))
	if cb.Sub(ca).LenSq() <= 1e-18 {
		return Vec2{}, Vec2{}, false
	}
	return ca, cb, true
}

// splitCSGTriangles conformally splits every triangle that has intersection segments or boundary split points using a 2D PSLG arrangement, and adds the edges that lie along intersection segments to seam.
func splitCSGTriangles(tris []csgTri, segsMap map[int][]csgSeg, edgePtsMap map[int][]int, w *pointWelder, seam map[EdgeKey]bool) []csgTri {
	out := make([]csgTri, 0, len(tris))
	for ti, t := range tris {
		segs := segsMap[ti]
		edgePts := edgePtsMap[ti]
		if len(segs) == 0 && len(edgePts) == 0 {
			out = append(out, t)
			continue
		}
		subs := splitOneTriPSLG(t, segs, edgePts, w, seam)
		out = append(out, subs...)
	}
	return out
}

func splitOneTriPSLG(t csgTri, segs []csgSeg, edgePts []int, w *pointWelder, seam map[EdgeKey]bool) []csgTri {
	p0, p1, p2 := w.pts[t.V[0]], w.pts[t.V[1]], w.pts[t.V[2]]
	uAxis, vAxis := triFrame2D(p0, p1, t.Normal)
	proj := func(p Vec3) Vec2 {
		d := p.Sub(p0)
		return Vec2{d.Dot(uAxis), d.Dot(vAxis)}
	}
	unproj := func(q Vec2) Vec3 {
		return p0.Add(uAxis.Scale(q.X)).Add(vAxis.Scale(q.Y))
	}

	tri2 := [3]Vec2{proj(p0), proj(p1), proj(p2)}

	// Collect all 2D input segments: triangle boundary (3 edges) + clipped intersection segments.
	type seg2 struct {
		a, b   Vec2
		isEdge int // 0,1,2 for original tri edge, -1 for interior cut
	}
	rawSegs := make([]seg2, 0, 3+len(segs))
	rawSegs = append(rawSegs,
		seg2{tri2[0], tri2[1], 0},
		seg2{tri2[1], tri2[2], 1},
		seg2{tri2[2], tri2[0], 2},
	)
	for _, s := range segs {
		a2 := proj(w.pts[s.a])
		b2 := proj(w.pts[s.b])
		if ca, cb, ok := clipSegToTri2D(a2, b2, tri2); ok {
			rawSegs = append(rawSegs, seg2{ca, cb, -1})
		}
	}

	// Collect split parameters along each raw segment from:
	// (a) boundary edgePts, (b) all pairwise segment-segment intersections/overlaps.
	splits := make([][]float64, len(rawSegs))
	for i := range rawSegs {
		splits[i] = []float64{0, 1}
	}
	// A boundary point also splits any cut lying along that boundary, or the cut and the edge it overlaps end on different vertices.
	for _, vi := range edgePts {
		q := proj(w.pts[vi])
		for e := range rawSegs {
			if param, ok := pointOnSeg2DParam(q, rawSegs[e].a, rawSegs[e].b, csgWeldEps*2); ok {
				splits[e] = append(splits[e], param)
			}
		}
	}
	// Only segments whose bounds come within pad of each other can meet: it is far above the tolerances of segSegIsectParams2D and what rounding moves the crossing of two nearly parallel segments by.
	pad := 1e-5*max(tri2[1].Sub(tri2[0]).Len(), tri2[2].Sub(tri2[1]).Len(), tri2[0].Sub(tri2[2]).Len()) + csgWeldEps*4
	byX := make([]int, len(rawSegs))
	for i := range byX {
		byX[i] = i
	}
	left := func(i int) float64 { return min(rawSegs[i].a.X, rawSegs[i].b.X) }
	slices.SortFunc(byX, func(i, j int) int { return cmp.Or(cmp.Compare(left(i), left(j)), cmp.Compare(i, j)) })
	for n, i := range byX {
		si := rawSegs[i]
		right, lo, hi := max(si.a.X, si.b.X)+pad, min(si.a.Y, si.b.Y)-pad, max(si.a.Y, si.b.Y)+pad
		for _, j := range byX[n+1:] {
			if left(j) > right {
				break
			}
			if sj := rawSegs[j]; max(sj.a.Y, sj.b.Y) < lo || min(sj.a.Y, sj.b.Y) > hi {
				continue
			}
			i, j := min(i, j), max(i, j)
			tiList, tjList := segSegIsectParams2D(rawSegs[i].a, rawSegs[i].b, rawSegs[j].a, rawSegs[j].b, csgWeldEps*2)
			splits[i] = append(splits[i], tiList...)
			splits[j] = append(splits[j], tjList...)
		}
	}

	// Build elementary non-crossing segments with canonical 3D vertex indices.
	type elemEdge struct {
		a, b int // canonical 3D vertex indices
	}
	edgeMap := make(map[EdgeKey]bool)
	var elemEdges []elemEdge
	vert2D := make(map[int]Vec2)
	// Seed triangle corners.
	for i := range 3 {
		vert2D[t.V[i]] = tri2[i]
	}

	// Track which canonical edges lie on each original triangle edge (for preserving SharpEdge).
	origEdgeSegs := make(map[EdgeKey]int)

	for si, s := range rawSegs {
		ts := splits[si]
		slices.Sort(ts)
		// Deduplicate close parameters.
		var clean []float64
		for _, tv := range ts {
			if tv < 0 {
				tv = 0
			}
			if tv > 1 {
				tv = 1
			}
			if len(clean) == 0 || tv-clean[len(clean)-1] > 1e-7 {
				clean = append(clean, tv)
			}
		}
		if len(clean) < 2 {
			continue
		}
		d := s.b.Sub(s.a)
		for k := 0; k+1 < len(clean); k++ {
			q0 := s.a.Add(d.Scale(clean[k]))
			q1 := s.a.Add(d.Scale(clean[k+1]))
			if q1.Sub(q0).LenSq() < 1e-18 {
				continue
			}
			v0 := w.Add(unproj(q0))
			v1 := w.Add(unproj(q1))
			if v0 == v1 {
				continue
			}
			if _, ok := vert2D[v0]; !ok {
				vert2D[v0] = proj(w.pts[v0])
			}
			if _, ok := vert2D[v1]; !ok {
				vert2D[v1] = proj(w.pts[v1])
			}
			ek := MakeEdgeKey(v0, v1)
			if s.isEdge >= 0 {
				origEdgeSegs[ek] = s.isEdge
			} else {
				seam[ek] = true
			}
			if !edgeMap[ek] {
				edgeMap[ek] = true
				elemEdges = append(elemEdges, elemEdge{ek.A, ek.B})
			}
		}
	}

	if len(elemEdges) < 3 {
		return []csgTri{t}
	}

	// Build 2D planar subdivision half-edge graph and extract minimal cycles.
	type halfE struct{ u, v int }
	adj := make(map[int][]int, len(vert2D))
	for _, ee := range elemEdges {
		adj[ee.a] = append(adj[ee.a], ee.b)
		adj[ee.b] = append(adj[ee.b], ee.a)
	}
	// Sort outgoing neighbors at each vertex CCW by angle.
	for u, nbs := range adj {
		pu := vert2D[u]
		slices.SortFunc(nbs, func(a, b int) int {
			da := vert2D[a].Sub(pu)
			db := vert2D[b].Sub(pu)
			aa := math.Atan2(da.Y, da.X)
			ab := math.Atan2(db.Y, db.X)
			return cmp.Or(cmp.Compare(aa, ab), cmp.Compare(a, b))
		})
		adj[u] = nbs
	}

	visited := make(map[halfE]bool, len(elemEdges)*2)
	// Sort starting vertices deterministically.
	vertsSorted := make([]int, 0, len(adj))
	for u := range adj {
		vertsSorted = append(vertsSorted, u)
	}
	slices.Sort(vertsSorted)

	type polyLoop struct {
		verts []int
		pts   []Vec2
		area  float64
	}
	var posLoops []polyLoop
	var negLoops []polyLoop

	for _, u := range vertsSorted {
		for _, v := range adj[u] {
			start := halfE{u, v}
			if visited[start] {
				continue
			}
			var loop []int
			cur := start
			ok := true
			for step := 0; step <= len(elemEdges)*2+2; step++ {
				if visited[cur] {
					if cur != start {
						ok = false
					}
					break
				}
				visited[cur] = true
				loop = append(loop, cur.u)
				nbs := adj[cur.v]
				idx := slices.Index(nbs, cur.u)
				if idx < 0 {
					ok = false
					break
				}
				nextV := nbs[(idx-1+len(nbs))%len(nbs)]
				cur = halfE{cur.v, nextV}
			}
			if !ok || len(loop) < 3 {
				continue
			}
			pts := make([]Vec2, len(loop))
			for i, vi := range loop {
				pts[i] = vert2D[vi]
			}
			area := signedArea2D(pts)
			if area > 1e-12 {
				posLoops = append(posLoops, polyLoop{verts: loop, pts: pts, area: area})
			} else if area < -1e-12 {
				negLoops = append(negLoops, polyLoop{verts: loop, pts: pts, area: area})
			}
		}
	}

	// Attach any interior CW hole loops (negLoops whose area magnitude is smaller than an enclosing posLoop)
	// to their smallest enclosing CCW posLoop.
	holesByPos := make([][]polyLoop, len(posLoops))
	for _, nl := range negLoops {
		bestParent := -1
		bestArea := math.Inf(1)
		for pi, pl := range posLoops {
			if pl.area <= -nl.area+1e-12 {
				continue
			}
			// Test edge midpoints and vertices of nl so a hole touching pl at one vertex is still detected.
			inside := false
			for k := range nl.pts {
				mid := nl.pts[k].Add(nl.pts[(k+1)%len(nl.pts)]).Scale(0.5)
				if pointInPoly2DStrict(mid, pl.pts) {
					inside = true
					break
				}
			}
			if inside && pl.area < bestArea {
				bestArea = pl.area
				bestParent = pi
			}
		}
		if bestParent >= 0 {
			holesByPos[bestParent] = append(holesByPos[bestParent], nl)
		}
	}

	var result []csgTri
	for pi, pl := range posLoops {
		var tris2 [][3]int
		var allVerts []int
		if len(holesByPos[pi]) == 0 {
			allVerts = pl.verts
			tris2 = earClip2D(pl.pts)
		} else {
			allVerts = append(allVerts, pl.verts...)
			holePolys := make([][]Vec2, len(holesByPos[pi]))
			for hi, hl := range holesByPos[pi] {
				holePolys[hi] = hl.pts
				allVerts = append(allVerts, hl.verts...)
			}
			var err error
			tris2, err = triangulatePolyWithHoles2D(pl.pts, holePolys)
			if err != nil {
				continue
			}
		}
		for _, lt := range tris2 {
			v0, v1, v2 := allVerts[lt[0]], allVerts[lt[1]], allVerts[lt[2]]
			if v0 == v1 || v1 == v2 || v2 == v0 {
				continue
			}
			sub := csgTri{
				V:        [3]int{v0, v1, v2},
				Normal:   t.Normal,
				Tag:      t.Tag,
				Material: t.Material,
				Smooth:   t.Smooth,
				Twisted:  t.Twisted,
				Surface:  t.Surface,
				Origin:   t.Origin,
				Source:   t.Source,
			}
			vs := [3]int{v0, v1, v2}
			for e := range 3 {
				if origE, ok := origEdgeSegs[MakeEdgeKey(vs[e], vs[(e+1)%3])]; ok {
					sub.SharpEdge[e] = t.SharpEdge[origE]
				}
			}
			result = append(result, sub)
		}
	}

	if len(result) == 0 {
		return []csgTri{t}
	}
	return result
}

func pointOnSeg2DParam(p, a, b Vec2, eps float64) (float64, bool) {
	ab := b.Sub(a)
	lSq := ab.LenSq()
	if lSq < 1e-20 {
		return 0, false
	}
	t := p.Sub(a).Dot(ab) / lSq
	if t < -1e-6 || t > 1.0+1e-6 {
		return 0, false
	}
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	proj := a.Add(ab.Scale(t))
	if p.Sub(proj).LenSq() <= eps*eps {
		return t, true
	}
	return 0, false
}

func segSegIsectParams2D(a0, a1, b0, b1 Vec2, eps float64) ([]float64, []float64) {
	da := a1.Sub(a0)
	db := b1.Sub(b0)
	denom := da.Cross(db)
	diff := b0.Sub(a0)
	if math.Abs(denom) > 1e-10*da.Len()*db.Len() {
		t := diff.Cross(db) / denom
		u := diff.Cross(da) / denom
		if t >= -1e-6 && t <= 1.0+1e-6 && u >= -1e-6 && u <= 1.0+1e-6 {
			return []float64{math.Max(0, math.Min(1, t))}, []float64{math.Max(0, math.Min(1, u))}
		}
		return nil, nil
	}
	// Parallel / collinear: check if endpoints of one lie on the other.
	var ta, tb []float64
	if p, ok := pointOnSeg2DParam(b0, a0, a1, eps); ok {
		ta = append(ta, p)
	}
	if p, ok := pointOnSeg2DParam(b1, a0, a1, eps); ok {
		ta = append(ta, p)
	}
	if p, ok := pointOnSeg2DParam(a0, b0, b1, eps); ok {
		tb = append(tb, p)
	}
	if p, ok := pointOnSeg2DParam(a1, b0, b1, eps); ok {
		tb = append(tb, p)
	}
	return ta, tb
}

func pointInPoly2DStrict(p Vec2, poly []Vec2) bool {
	n := len(poly)
	inside := false
	for i := range n {
		a := poly[i]
		b := poly[(i+1)%n]
		if _, on := pointOnSeg2DParam(p, a, b, 1e-7); on {
			return false
		}
		if (a.Y > p.Y) != (b.Y > p.Y) {
			xInt := a.X + (p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y)
			if p.X < xInt {
				inside = !inside
			}
		}
	}
	return inside
}

// triangulatePolyWithHoles2D bridges an arbitrary number of CW holes into a CCW
// outer polygon using exact visibility + interior-sector verification (safe even
// when multiple holes share a bridge vertex) and ear-clips the merged simple polygon.
func triangulatePolyWithHoles2D(outer []Vec2, holes [][]Vec2) ([][3]int, error) {
	allPts := make([]Vec2, 0, len(outer))
	allPts = append(allPts, outer...)
	holeStarts := make([]int, len(holes))
	for i, h := range holes {
		holeStarts[i] = len(allPts)
		allPts = append(allPts, h...)
	}

	poly := make([]int, len(outer))
	for i := range outer {
		poly[i] = i
	}

	type holeRef struct {
		start  int
		length int
		maxIdx int
		maxPt  Vec2
	}
	refs := make([]holeRef, len(holes))
	for hi, hc := range holes {
		best := 0
		for i := 1; i < len(hc); i++ {
			if hc[i].X > hc[best].X || (hc[i].X == hc[best].X && hc[i].Y > hc[best].Y) {
				best = i
			}
		}
		refs[hi] = holeRef{
			start:  holeStarts[hi],
			length: len(hc),
			maxIdx: best,
			maxPt:  hc[best],
		}
	}
	slices.SortFunc(refs, func(a, b holeRef) int {
		return cmp.Or(cmp.Compare(b.maxPt.X, a.maxPt.X), cmp.Compare(b.maxPt.Y, a.maxPt.Y), cmp.Compare(a.start, b.start))
	})

	for hi, hr := range refs {
		M := hr.maxPt
		mVert := hr.start + hr.maxIdx
		hPrev := allPts[hr.start+(hr.maxIdx+hr.length-1)%hr.length]
		hNext := allPts[hr.start+(hr.maxIdx+1)%hr.length]

		bestPos := -1
		bestDistSq := math.Inf(1)
		pLen := len(poly)
		for i := range pLen {
			pVert := poly[i]
			P := allPts[pVert]
			dSq := P.Sub(M).LenSq()
			if dSq < 1e-18 || dSq >= bestDistSq {
				continue
			}
			// 1. Bridge M->P must lie strictly inside the interior sector at poly[i].
			prevP := allPts[poly[(i+pLen-1)%pLen]]
			nextP := allPts[poly[(i+1)%pLen]]
			if !inInteriorSector2D(prevP, P, nextP, M) {
				continue
			}
			// 2. Bridge M->P must lie strictly inside the exterior (solid) sector at hole vertex M.
			if !inInteriorSector2D(hPrev, M, hNext, P) {
				continue
			}
			// 3. Bridge M->P must not properly intersect any edge of poly or any hole.
			blocked := false
			for j := range pLen {
				u, v := poly[j], poly[(j+1)%pLen]
				if u == pVert || v == pVert || u == mVert || v == mVert {
					continue
				}
				if segsTouchOrCross2D(M, P, allPts[u], allPts[v]) {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}
			for hj := hi; hj < len(refs); hj++ {
				h2 := refs[hj]
				for k := range h2.length {
					u := h2.start + k
					v := h2.start + (k+1)%h2.length
					if u == mVert || v == mVert || u == pVert || v == pVert {
						continue
					}
					if segsTouchOrCross2D(M, P, allPts[u], allPts[v]) {
						blocked = true
						break
					}
				}
				if blocked {
					break
				}
			}
			if !blocked {
				bestDistSq = dSq
				bestPos = i
			}
		}
		if bestPos < 0 {
			return nil, fmt.Errorf("no visible bridge vertex for hole %d", hi)
		}

		merged := make([]int, 0, len(poly)+hr.length+2)
		merged = append(merged, poly[:bestPos+1]...)
		for k := range hr.length {
			merged = append(merged, hr.start+(hr.maxIdx+k)%hr.length)
		}
		merged = append(merged, mVert)
		merged = append(merged, poly[bestPos:]...)
		poly = merged
	}

	polyPts := make([]Vec2, len(poly))
	for i, vi := range poly {
		polyPts[i] = allPts[vi]
	}
	localTris := earClip2D(polyPts)
	if len(localTris) == 0 {
		return nil, fmt.Errorf("failed to ear-clip merged polygon with holes")
	}
	out := make([][3]int, 0, len(localTris))
	for _, t := range localTris {
		a, b, c := poly[t[0]], poly[t[1]], poly[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		out = append(out, [3]int{a, b, c})
	}
	return out, nil
}

// inInteriorSector2D reports whether ray (curr -> target) lies strictly inside
// the CCW interior wedge of polygon corner (prev -> curr -> next).
func inInteriorSector2D(prev, curr, next, target Vec2) bool {
	const eps = 1e-12
	vPrev := prev.Sub(curr)
	vNext := next.Sub(curr)
	vTgt := target.Sub(curr)
	// For a CCW polygon, the interior is to the LEFT of (prev->curr) and (curr->next).
	// Equivalently, walking CCW from vNext to vPrev sweeps the interior!
	turn := vNext.Cross(vPrev)
	if turn >= 0 {
		// Convex (or straight) corner: target must be CCW of vNext AND CW of vPrev.
		return vNext.Cross(vTgt) > eps && vTgt.Cross(vPrev) > eps
	}
	// Reflex corner: target is inside if it is NOT in the exterior cone (vPrev -> vNext).
	return !(vPrev.Cross(vTgt) >= -eps && vTgt.Cross(vNext) >= -eps)
}

// segsTouchOrCross2D reports whether closed segments [a0, a1] and [b0, b1] intersect or touch.
func segsTouchOrCross2D(a0, a1, b0, b1 Vec2) bool {
	const eps = 1e-9
	// Quick AABB reject.
	if math.Max(a0.X, a1.X) < math.Min(b0.X, b1.X)-eps ||
		math.Max(b0.X, b1.X) < math.Min(a0.X, a1.X)-eps ||
		math.Max(a0.Y, a1.Y) < math.Min(b0.Y, b1.Y)-eps ||
		math.Max(b0.Y, b1.Y) < math.Min(a0.Y, a1.Y)-eps {
		return false
	}
	da := a1.Sub(a0)
	db := b1.Sub(b0)
	denom := da.Cross(db)
	diff := b0.Sub(a0)
	if math.Abs(denom) > 1e-10*da.Len()*db.Len() {
		t := diff.Cross(db) / denom
		u := diff.Cross(da) / denom
		return t >= -1e-7 && t <= 1.0+1e-7 && u >= -1e-7 && u <= 1.0+1e-7
	}
	// Collinear overlap check.
	if math.Abs(diff.Cross(da)) > eps*da.Len() {
		return false
	}
	_, ok1 := pointOnSeg2DParam(b0, a0, a1, eps)
	_, ok2 := pointOnSeg2DParam(b1, a0, a1, eps)
	_, ok3 := pointOnSeg2DParam(a0, b0, b1, eps)
	_, ok4 := pointOnSeg2DParam(a1, b0, b1, eps)
	return ok1 || ok2 || ok3 || ok4
}

// healTJunctions splits any triangle edge that has no twin half-edge at a mesh vertex lying strictly on it, so shared edges remain conformal with zero T-junctions. An edge the mesh already pairs is never split: a sliver can leave a real vertex within tolerance of a paired edge, and splitting there would fold the triangles on both sides into zero-area caps that split each other back and forth.
func healTJunctions(tris []csgTri, w *pointWelder, seam map[EdgeKey]bool) []csgTri {
	if len(tris) == 0 {
		return tris
	}
	const eps = csgWeldEps * 2
	const epsSq = eps * eps

	var usedVerts []int
	for pass := 0; pass < 4; pass++ {
		// Only a triangle with an unpaired edge can split, and a mesh cut along clean seams has none.
		edges, edgesOf := triEdges(tris, len(w.pts))
		// ways counts the triangles that run along each edge from its lower vertex to its higher one less those that run the other way.
		ways := make([]int32, edges.len())
		way := func(ti, e int) int32 {
			if t := &tris[ti]; t.V[e] > t.V[(e+1)%3] {
				return -1
			}
			return 1
		}
		for i := range tris {
			for e, k := range edgesOf[i] {
				ways[k] += way(i, e)
			}
		}
		unpaired := func(ti, e int) bool { return ways[edgesOf[ti][e]]*way(ti, e) > 0 }
		var btris []BVHTri
		for i, t := range tris {
			if !unpaired(i, 0) && !unpaired(i, 1) && !unpaired(i, 2) {
				continue
			}
			p0, p1, p2 := w.pts[t.V[0]], w.pts[t.V[1]], w.pts[t.V[2]]
			bb := EmptyBBox()
			bb.Expand(p0)
			bb.Expand(p1)
			bb.Expand(p2)
			btris = append(btris, BVHTri{V: [3]Vec3{p0, p1, p2}, Normal: t.Normal, Bounds: bb, Index: i})
		}
		if len(btris) == 0 {
			break
		}
		bvh := NewTriBVH(btris)
		if usedVerts == nil {
			// The unique vertices referenced by tris, in order. A split adds none.
			used := make([]bool, len(w.pts))
			for i := range tris {
				for _, vi := range tris[i].V {
					used[vi] = true
				}
			}
			for vi, u := range used {
				if u {
					usedVerts = append(usedVerts, vi)
				}
			}
		}

		// Find one T-junction vertex per triangle edge (if any).
		type edgeSplit struct {
			edge int
			vert int
		}
		splitByTri := make(map[int]edgeSplit)
		var cands []int
		for _, vi := range usedVerts {
			p := w.pts[vi]
			cands = bvh.QueryPoint(p, eps, cands[:0])
			for _, bi := range cands {
				ti := btris[bi].Index
				if _, already := splitByTri[ti]; already {
					continue
				}
				t := tris[ti]
				if vi == t.V[0] || vi == t.V[1] || vi == t.V[2] {
					continue
				}
				for e := range 3 {
					if !unpaired(ti, e) {
						continue
					}
					a := w.pts[t.V[e]]
					b := w.pts[t.V[(e+1)%3]]
					ab := b.Sub(a)
					lSq := ab.LenSq()
					if lSq < 1e-20 {
						continue
					}
					u := p.Sub(a).Dot(ab) / lSq
					if u <= 1e-6 || u >= 1.0-1e-6 {
						continue
					}
					if p.Sub(a.Add(ab.Scale(u))).LenSq() <= epsSq {
						splitByTri[ti] = edgeSplit{edge: e, vert: vi}
						break
					}
				}
			}
		}
		if len(splitByTri) == 0 {
			break
		}
		next := make([]csgTri, 0, len(tris)+len(splitByTri))
		for ti, t := range tris {
			sp, ok := splitByTri[ti]
			if !ok {
				next = append(next, t)
				continue
			}
			v0, v1, v2 := t.V[sp.edge], t.V[(sp.edge+1)%3], t.V[(sp.edge+2)%3]
			if seam[MakeEdgeKey(v0, v1)] {
				seam[MakeEdgeKey(v0, sp.vert)] = true
				seam[MakeEdgeKey(sp.vert, v1)] = true
			}
			s0, s1, s2 := t.SharpEdge[sp.edge], t.SharpEdge[(sp.edge+1)%3], t.SharpEdge[(sp.edge+2)%3]
			t1 := t
			t1.V = [3]int{v0, sp.vert, v2}
			t1.SharpEdge = [3]bool{s0, false, s2}
			t2 := t
			t2.V = [3]int{sp.vert, v1, v2}
			t2.SharpEdge = [3]bool{s0, s1, false}
			next = append(next, t1, t2)
		}
		tris = next
	}
	return tris
}
