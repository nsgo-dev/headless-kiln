package cadcore

import (
	"cmp"
	"math"
	"slices"
)

// BVHTri is a double-precision triangle stored in a TriBVH.
type BVHTri struct {
	V      [3]Vec3
	Normal Vec3
	Bounds BBox
	Index  int // caller-defined index
}

type bvhNode struct {
	bounds BBox
	left   int // -1 for leaf
	right  int // -1 for leaf
	start  int // slice start in TriBVH.order (for leaf)
	count  int // number of tris in leaf
}

// TriBVH is a deterministic, median-split double-precision AABB bounding volume
// hierarchy over triangles, used by CSG booleans, clearance queries, and ray casts.
type TriBVH struct {
	tris  []BVHTri
	order []int
	nodes []bvhNode
	// closed is set by buildMeshBVH when every edge of the mesh joins exactly two faces, so the mesh has an inside.
	closed bool
}

// NewTriBVH builds a deterministic BVH over tris.
func NewTriBVH(tris []BVHTri) *TriBVH {
	b := &TriBVH{
		tris:  tris,
		order: make([]int, len(tris)),
	}
	for i := range tris {
		b.order[i] = i
	}
	if len(tris) > 0 {
		b.nodes = make([]bvhNode, 0, len(tris)*2)
		b.buildNode(0, len(tris))
	}
	return b
}

func (b *TriBVH) buildNode(start, end int) int {
	idx := len(b.nodes)
	b.nodes = append(b.nodes, bvhNode{left: -1, right: -1})

	bb := EmptyBBox()
	centBB := EmptyBBox()
	for i := start; i < end; i++ {
		t := &b.tris[b.order[i]]
		bb.ExpandBox(t.Bounds)
		c := t.V[0].Add(t.V[1]).Add(t.V[2]).Scale(1.0 / 3.0)
		centBB.Expand(c)
	}
	b.nodes[idx].bounds = bb

	count := end - start
	if count <= 4 {
		b.nodes[idx].start = start
		b.nodes[idx].count = count
		return idx
	}

	// Split along longest centroid extent deterministically.
	sz := centBB.Size()
	axis := 0
	if sz.Y > sz.X && sz.Y >= sz.Z {
		axis = 1
	} else if sz.Z > sz.X && sz.Z > sz.Y {
		axis = 2
	}

	sub := b.order[start:end]
	slices.SortFunc(sub, func(i, j int) int {
		ti, tj := &b.tris[i], &b.tris[j]
		ci := (ti.V[0].Axis(axis) + ti.V[1].Axis(axis) + ti.V[2].Axis(axis)) / 3.0
		cj := (tj.V[0].Axis(axis) + tj.V[1].Axis(axis) + tj.V[2].Axis(axis)) / 3.0
		return cmp.Or(cmp.Compare(ci, cj), cmp.Compare(i, j))
	})

	mid := start + count/2
	left := b.buildNode(start, mid)
	right := b.buildNode(mid, end)
	b.nodes[idx].left = left
	b.nodes[idx].right = right
	return idx
}

func BoxesOverlap(a, b BBox, eps float64) bool {
	return a.Min.X <= b.Max.X+eps && a.Max.X >= b.Min.X-eps &&
		a.Min.Y <= b.Max.Y+eps && a.Max.Y >= b.Min.Y-eps &&
		a.Min.Z <= b.Max.Z+eps && a.Max.Z >= b.Min.Z-eps
}

func boxContainsPoint(b BBox, p Vec3, eps float64) bool {
	return p.X >= b.Min.X-eps && p.X <= b.Max.X+eps &&
		p.Y >= b.Min.Y-eps && p.Y <= b.Max.Y+eps &&
		p.Z >= b.Min.Z-eps && p.Z <= b.Max.Z+eps
}

// QueryBox appends the indices of all triangles whose AABB overlaps q (expanded by eps).
func (b *TriBVH) QueryBox(q BBox, eps float64, out []int) []int {
	if len(b.nodes) == 0 {
		return out
	}
	stack := []int{0}
	for len(stack) > 0 {
		ni := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &b.nodes[ni]
		if !BoxesOverlap(nd.bounds, q, eps) {
			continue
		}
		if nd.left < 0 {
			for i := nd.start; i < nd.start+nd.count; i++ {
				ti := b.order[i]
				if BoxesOverlap(b.tris[ti].Bounds, q, eps) {
					out = append(out, ti)
				}
			}
		} else {
			stack = append(stack, nd.right, nd.left)
		}
	}
	return out
}

// QueryPoint appends the indices of all triangles whose AABB contains p (within eps).
func (b *TriBVH) QueryPoint(p Vec3, eps float64, out []int) []int {
	return b.QueryBox(BBox{Min: p, Max: p}, eps, out)
}

// OverlapPairs returns all deterministically sorted triangle index pairs (iA, iB)
// whose AABBs overlap within eps.
func (b *TriBVH) OverlapPairs(other *TriBVH, eps float64) [][2]int {
	if len(b.nodes) == 0 || len(other.nodes) == 0 {
		return nil
	}
	var pairs [][2]int
	type nodePair struct{ a, b int }
	stack := []nodePair{{0, 0}}
	for len(stack) > 0 {
		np := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		na, nb := &b.nodes[np.a], &other.nodes[np.b]
		if !BoxesOverlap(na.bounds, nb.bounds, eps) {
			continue
		}
		if na.left < 0 && nb.left < 0 {
			for ia := na.start; ia < na.start+na.count; ia++ {
				tiA := b.order[ia]
				bbA := b.tris[tiA].Bounds
				for ib := nb.start; ib < nb.start+nb.count; ib++ {
					tiB := other.order[ib]
					if BoxesOverlap(bbA, other.tris[tiB].Bounds, eps) {
						pairs = append(pairs, [2]int{tiA, tiB})
					}
				}
			}
		} else if na.left < 0 {
			stack = append(stack, nodePair{np.a, nb.right}, nodePair{np.a, nb.left})
		} else if nb.left < 0 {
			stack = append(stack, nodePair{na.right, np.b}, nodePair{na.left, np.b})
		} else {
			stack = append(stack,
				nodePair{na.right, nb.right},
				nodePair{na.right, nb.left},
				nodePair{na.left, nb.right},
				nodePair{na.left, nb.left},
			)
		}
	}
	slices.SortFunc(pairs, func(x, y [2]int) int {
		return cmp.Or(cmp.Compare(x[0], y[0]), cmp.Compare(x[1], y[1]))
	})
	return pairs
}

// RayHit holds the nearest ray-triangle intersection result.
type RayHit struct {
	Hit      bool
	Dist     float64
	TriIndex int
	Point    Vec3
	Normal   Vec3
}

// Raycast returns the nearest intersection of ray (origin + t*dir, t in [tMin, tMax])
// with triangles in b.
func (b *TriBVH) Raycast(origin, dir Vec3, tMin, tMax float64) RayHit {
	best := RayHit{Dist: tMax}
	if len(b.nodes) == 0 {
		return best
	}
	invDir := Vec3{
		X: safeInv(dir.X),
		Y: safeInv(dir.Y),
		Z: safeInv(dir.Z),
	}
	// Keep the common median-split traversal on the stack. Append can still grow for deeper trees.
	var scratch [16]int
	stack := scratch[:1]
	for len(stack) > 0 {
		ni := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &b.nodes[ni]
		if !rayHitsBox(origin, invDir, nd.bounds, tMin, best.Dist) {
			continue
		}
		if nd.left < 0 {
			for i := nd.start; i < nd.start+nd.count; i++ {
				ti := b.order[i]
				tr := &b.tris[ti]
				if t, ok := rayIntersectsTri(origin, dir, tr.V[0], tr.V[1], tr.V[2], tMin, best.Dist); ok {
					best.Hit = true
					best.Dist = t
					best.TriIndex = ti
					best.Point = origin.Add(dir.Scale(t))
					best.Normal = tr.Normal
				}
			}
		} else {
			stack = append(stack, nd.right, nd.left)
		}
	}
	return best
}

// safeInv returns 1/x, infinite where the ray runs parallel to an axis, which rayHitsBox tests apart.
func safeInv(x float64) float64 {
	if math.Abs(x) < 1e-18 {
		return math.Inf(1)
	}
	return 1.0 / x
}

// rayHitsBox reports whether the ray orig + t*dir, with invDir from safeInv, meets bb for some t in [tMin, tMax], touching included. An axis the ray runs parallel to (an infinite invDir) bounds no t when orig lies in its slab, faces included, and misses otherwise: the slab formula there would keep only one side of an origin on a face.
func rayHitsBox(orig, invDir Vec3, bb BBox, tMin, tMax float64) bool {
	ok := true
	tMin, tMax, ok = boxSlab(orig.X, invDir.X, bb.Min.X, bb.Max.X, tMin, tMax, ok)
	tMin, tMax, ok = boxSlab(orig.Y, invDir.Y, bb.Min.Y, bb.Max.Y, tMin, tMax, ok)
	tMin, tMax, ok = boxSlab(orig.Z, invDir.Z, bb.Min.Z, bb.Max.Z, tMin, tMax, ok)
	return ok && tMax >= tMin-1e-12
}

// boxSlab narrows [tMin, tMax] to where the ray, at o with reciprocal direction inv on one axis, lies within [lo, hi] on it; ok turns false when it never does.
func boxSlab(o, inv, lo, hi, tMin, tMax float64, ok bool) (float64, float64, bool) {
	if math.IsInf(inv, 0) {
		return tMin, tMax, ok && o >= lo && o <= hi
	}
	t1, t2 := (lo-o)*inv, (hi-o)*inv
	return math.Max(tMin, math.Min(t1, t2)), math.Min(tMax, math.Max(t1, t2)), ok
}

// Möller-Trumbore ray-triangle intersection (double-sided).
func rayIntersectsTri(orig, dir, v0, v1, v2 Vec3, tMin, tMax float64) (float64, bool) {
	e1 := v1.Sub(v0)
	e2 := v2.Sub(v0)
	p := dir.Cross(e2)
	det := e1.Dot(p)
	if math.Abs(det) < 1e-12 {
		return 0, false
	}
	invDet := 1.0 / det
	tvec := orig.Sub(v0)
	u := tvec.Dot(p) * invDet
	if u < -1e-9 || u > 1.0+1e-9 {
		return 0, false
	}
	q := tvec.Cross(e1)
	v := dir.Dot(q) * invDet
	if v < -1e-9 || u+v > 1.0+1e-9 {
		return 0, false
	}
	t := e2.Dot(q) * invDet
	if t < tMin || t > tMax {
		return 0, false
	}
	return t, true
}

// WindingNumber computes the exact generalized winding number of point p
// with respect to the closed oriented triangle surface in b using the
// Van Oosterom & Strackee (1983) solid-angle formula.
// For a closed outward-wound mesh, w ~= 1 inside and w ~= 0 outside.
func (b *TriBVH) WindingNumber(p Vec3) float64 {
	if len(b.tris) == 0 {
		return 0
	}
	if !boxContainsPoint(b.nodes[0].bounds, p, 1e-9) {
		return 0
	}
	var sum float64
	for i := range b.tris {
		tr := &b.tris[i]
		a := tr.V[0].Sub(p)
		bv := tr.V[1].Sub(p)
		c := tr.V[2].Sub(p)
		la, lb, lc := a.Len(), bv.Len(), c.Len()
		if la < 1e-15 || lb < 1e-15 || lc < 1e-15 {
			continue
		}
		num := a.Dot(bv.Cross(c))
		den := la*lb*lc + a.Dot(bv)*lc + bv.Dot(c)*la + c.Dot(a)*lb
		sum += 2.0 * math.Atan2(num, den)
	}
	return sum / (4.0 * math.Pi)
}

// BoxDistSq returns the squared minimum Euclidean distance between two AABBs (0 if overlapping).
func boxDistSq(a, b BBox) float64 {
	var dx, dy, dz float64
	if a.Max.X < b.Min.X {
		dx = b.Min.X - a.Max.X
	} else if b.Max.X < a.Min.X {
		dx = a.Min.X - b.Max.X
	}
	if a.Max.Y < b.Min.Y {
		dy = b.Min.Y - a.Max.Y
	} else if b.Max.Y < a.Min.Y {
		dy = a.Min.Y - b.Max.Y
	}
	if a.Max.Z < b.Min.Z {
		dz = b.Min.Z - a.Max.Z
	} else if b.Max.Z < a.Min.Z {
		dz = a.Min.Z - b.Max.Z
	}
	return dx*dx + dy*dy + dz*dz
}

// MinDistance returns the exact minimum 3D Euclidean distance between the triangle surfaces of b and other, accelerated by BVH branch-and-bound.
func (b *TriBVH) MinDistance(other *TriBVH) float64 {
	d, _, _ := b.ClosestPoints(other)
	return d
}

// ClosestPoints returns the exact minimum distance between the triangle surfaces of b and other and a point on each surface that realises it; where the surfaces cross, both points are one point of the crossing. The distance is +Inf when either is empty.
func (b *TriBVH) ClosestPoints(other *TriBVH) (float64, Vec3, Vec3) {
	if len(b.nodes) == 0 || len(other.nodes) == 0 {
		return math.Inf(1), Vec3{}, Vec3{}
	}
	bestSq := math.Inf(1)
	var bestA, bestB Vec3
	type pair struct {
		a, b int
		lb   float64
	}
	stack := []pair{{0, 0, boxDistSq(b.nodes[0].bounds, other.nodes[0].bounds)}}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.lb >= bestSq {
			continue
		}
		na, nb := &b.nodes[top.a], &other.nodes[top.b]
		if na.left < 0 && nb.left < 0 {
			for ia := na.start; ia < na.start+na.count; ia++ {
				tA := &b.tris[b.order[ia]]
				for ib := nb.start; ib < nb.start+nb.count; ib++ {
					tB := &other.tris[other.order[ib]]
					if boxDistSq(tA.Bounds, tB.Bounds) >= bestSq {
						continue
					}
					dSq, pa, pb := triTriClosest(tA.V, tB.V)
					if dSq < bestSq {
						bestSq, bestA, bestB = dSq, pa, pb
						if bestSq == 0 {
							return 0, bestA, bestB
						}
					}
				}
			}
			continue
		}
		var children []pair
		if na.left < 0 {
			children = []pair{
				{top.a, nb.left, boxDistSq(na.bounds, other.nodes[nb.left].bounds)},
				{top.a, nb.right, boxDistSq(na.bounds, other.nodes[nb.right].bounds)},
			}
		} else if nb.left < 0 {
			children = []pair{
				{na.left, top.b, boxDistSq(b.nodes[na.left].bounds, nb.bounds)},
				{na.right, top.b, boxDistSq(b.nodes[na.right].bounds, nb.bounds)},
			}
		} else {
			children = []pair{
				{na.left, nb.left, boxDistSq(b.nodes[na.left].bounds, other.nodes[nb.left].bounds)},
				{na.left, nb.right, boxDistSq(b.nodes[na.left].bounds, other.nodes[nb.right].bounds)},
				{na.right, nb.left, boxDistSq(b.nodes[na.right].bounds, other.nodes[nb.left].bounds)},
				{na.right, nb.right, boxDistSq(b.nodes[na.right].bounds, other.nodes[nb.right].bounds)},
			}
		}
		// Push farthest first so nearest is popped first (faster pruning).
		slices.SortFunc(children, func(x, y pair) int {
			return cmp.Compare(y.lb, x.lb)
		})
		for _, ch := range children {
			if ch.lb < bestSq {
				stack = append(stack, ch)
			}
		}
	}
	return math.Sqrt(bestSq), bestA, bestB
}

// pointTriDistSq returns the squared minimum distance from point p to triangle (a, b, c).
func pointTriDistSq(p, a, b, c Vec3) float64 {
	return p.Sub(closestOnTri(p, a, b, c)).LenSq()
}

// closestOnTri returns the point of triangle (a, b, c) nearest p (Ericson, Real-Time Collision Detection 5.1.5).
func closestOnTri(p, a, b, c Vec3) Vec3 {
	ab := b.Sub(a)
	ac := c.Sub(a)
	ap := p.Sub(a)
	d1 := ab.Dot(ap)
	d2 := ac.Dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}

	bp := p.Sub(b)
	d3 := ab.Dot(bp)
	d4 := ac.Dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return a.Add(ab.Scale(v))
	}

	cp := p.Sub(c)
	d5 := ab.Dot(cp)
	d6 := ac.Dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return a.Add(ac.Scale(w))
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return b.Add(c.Sub(b).Scale(w))
	}

	denom := 1.0 / (va + vb + vc)
	v := vb * denom
	w := vc * denom
	return a.Add(ab.Scale(v)).Add(ac.Scale(w))
}

// segSegClosest returns the squared minimum distance between segments [p1,q1] and [p2,q2] and the nearest point on each.
func segSegClosest(p1, q1, p2, q2 Vec3) (float64, Vec3, Vec3) {
	d1 := q1.Sub(p1)
	d2 := q2.Sub(p2)
	r := p1.Sub(p2)
	a := d1.Dot(d1)
	e := d2.Dot(d2)
	f := d2.Dot(r)

	var s, t float64
	if a <= 1e-18 && e <= 1e-18 {
		return r.LenSq(), p1, p2
	}
	if a <= 1e-18 {
		s = 0
		t = math.Max(0, math.Min(1, f/e))
	} else {
		c := d1.Dot(r)
		if e <= 1e-18 {
			t = 0
			s = math.Max(0, math.Min(1, -c/a))
		} else {
			b := d1.Dot(d2)
			denom := a*e - b*b
			if denom != 0 {
				s = math.Max(0, math.Min(1, (b*f-c*e)/denom))
			} else {
				s = 0
			}
			t = (b*s + f) / e
			if t < 0 {
				t = 0
				s = math.Max(0, math.Min(1, -c/a))
			} else if t > 1 {
				t = 1
				s = math.Max(0, math.Min(1, (b-c)/a))
			}
		}
	}
	c1 := p1.Add(d1.Scale(s))
	c2 := p2.Add(d2.Scale(t))
	return c1.Sub(c2).LenSq(), c1, c2
}

// triTriClosest returns the exact squared minimum distance between two 3D triangles and the nearest point on each; for intersecting triangles both points are one point they share.
func triTriClosest(t1, t2 [3]Vec3) (float64, Vec3, Vec3) {
	if p, ok := trisIntersectPoint(t1, t2); ok {
		return 0, p, p
	}
	best := math.Inf(1)
	var bestA, bestB Vec3
	// Vertex-to-triangle distances (6 pairs).
	for i := range 3 {
		if q := closestOnTri(t1[i], t2[0], t2[1], t2[2]); t1[i].Sub(q).LenSq() < best {
			best, bestA, bestB = t1[i].Sub(q).LenSq(), t1[i], q
		}
		if q := closestOnTri(t2[i], t1[0], t1[1], t1[2]); t2[i].Sub(q).LenSq() < best {
			best, bestA, bestB = t2[i].Sub(q).LenSq(), q, t2[i]
		}
	}
	// Edge-to-edge distances (9 pairs).
	for i := range 3 {
		a0, a1 := t1[i], t1[(i+1)%3]
		for j := range 3 {
			b0, b1 := t2[j], t2[(j+1)%3]
			if d, ca, cb := segSegClosest(a0, a1, b0, b1); d < best {
				best, bestA, bestB = d, ca, cb
			}
		}
	}
	return best, bestA, bestB
}

// trisIntersect3D reports whether two 3D triangles intersect (including touching).
func trisIntersect3D(t1, t2 [3]Vec3) bool {
	_, ok := trisIntersectPoint(t1, t2)
	return ok
}

// TrisIntersect returns a point two 3D triangles share when they intersect, touching included.
func TrisIntersect(t1, t2 [3]Vec3) (Vec3, bool) { return trisIntersectPoint(t1, t2) }

// trisIntersectPoint returns a point two 3D triangles share when they intersect (including touching).
func trisIntersectPoint(t1, t2 [3]Vec3) (Vec3, bool) {
	// Check if any edge of t1 intersects t2 or vice versa.
	for i := range 3 {
		if p, ok := segTriPoint(t1[i], t1[(i+1)%3], t2[0], t2[1], t2[2]); ok {
			return p, true
		}
		if p, ok := segTriPoint(t2[i], t2[(i+1)%3], t1[0], t1[1], t1[2]); ok {
			return p, true
		}
	}
	// Check coplanar overlap (vertex of t1 inside t2 or vice versa).
	for i := range 3 {
		if pointTriDistSq(t1[i], t2[0], t2[1], t2[2]) < 1e-16 {
			return t1[i], true
		}
		if pointTriDistSq(t2[i], t1[0], t1[1], t1[2]) < 1e-16 {
			return t2[i], true
		}
	}
	return Vec3{}, false
}

func segIntersectsTri(p0, p1, v0, v1, v2 Vec3) bool {
	_, ok := segTriPoint(p0, p1, v0, v1, v2)
	return ok
}

// segTriPoint returns where segment [p0,p1] meets triangle (v0, v1, v2).
func segTriPoint(p0, p1, v0, v1, v2 Vec3) (Vec3, bool) {
	dir := p1.Sub(p0)
	l := dir.Len()
	if l < 1e-15 {
		return p0, pointTriDistSq(p0, v0, v1, v2) < 1e-16
	}
	u := dir.Scale(1.0 / l)
	t, ok := rayIntersectsTri(p0, u, v0, v1, v2, -1e-9, l+1e-9)
	return p0.Add(u.Scale(t)), ok
}

// buildMeshBVH triangulates m into a TriBVH for fast geometric queries.
func BuildMeshBVH(m *PolyMesh) *TriBVH {
	var tris []BVHTri
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			p0, p1, p2 := m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]
			n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
			bb := EmptyBBox()
			bb.Expand(p0)
			bb.Expand(p1)
			bb.Expand(p2)
			tris = append(tris, BVHTri{
				V:      [3]Vec3{p0, p1, p2},
				Normal: n,
				Bounds: bb,
				Index:  len(tris),
			})
		}
	}
	b := NewTriBVH(tris)
	b.closed = len(tris) >= 4 && m.edgesClosed()
	return b
}

// edgesClosed reports whether every edge of m's faces is shared by exactly two faces.
func (m *PolyMesh) edgesClosed() bool {
	edges := make(map[[2]int]int, len(m.Faces)*3)
	for _, f := range m.Faces {
		for i, a := range f.Verts {
			b := f.Verts[(i+1)%len(f.Verts)]
			if a > b {
				a, b = b, a
			}
			edges[[2]int{a, b}]++
		}
	}
	for _, n := range edges {
		if n != 2 {
			return false
		}
	}
	return len(edges) > 0
}
