package cadcore

import (
	"errors"
	"math"
	"math/big"
	"slices"
)

// errFlatHull reports points that are all on one plane, line or point, which bound no volume.
var ErrFlatHull = errors.New("the points span no volume")

// quickHullTol is the distance, relative to the points' bounding-box diagonal, within which a point counts as on a hull face rather than outside it.
const quickHullTol = 1e-10

// quickHullFold is the distance, relative to the points' bounding-box diagonal, by which a corner of a finished hull may lie above one of its faces before the hull counts as folded.
const quickHullFold = 1e-7

// qhFace is one triangle of the hull being built, wound counterclockwise seen from outside.
type qhFace struct {
	v   [3]int
	n   Vec3
	off float64
	// tilt is how far off dist may be anywhere on the hull because of the rounding of the face's corners, which is far for a sliver.
	tilt    float64
	outside []int
	dead    bool
}

func (f *qhFace) dist(p Vec3) float64 { return f.n.Dot(p) - f.off }

// quickHull returns the convex hull of pts as triangles of indices into pts, wound counterclockwise seen from outside, in double precision and with no limit on the number of corners. Points within quickHullTol of the hull count as on it, so a corner on a face or edge is left out. The result is deterministic for a given input.
func QuickHull(pts []Vec3) ([][3]int, error) { return QuickHullTol(pts, quickHullTol) }

// QuickHullTol is QuickHull with points within rel times the points' bounding-box diagonal of the hull counting as on it.
func QuickHullTol(pts []Vec3, rel float64) ([][3]int, error) {
	// Duplicates add nothing; keep the first index of each point.
	seen := make(map[Vec3]bool, len(pts))
	var idx []int
	bb := EmptyBBox()
	for i, p := range pts {
		if !seen[p] {
			seen[p] = true
			idx = append(idx, i)
			bb.Expand(p)
		}
	}
	if len(idx) < 4 {
		return nil, ErrFlatHull
	}
	diag := bb.Max.Sub(bb.Min).Len()
	if !(diag > 0) || math.IsInf(diag, 0) {
		return nil, ErrFlatHull
	}
	tol := rel * diag

	// Initial tetrahedron: the farthest pair of axis extremes, the point farthest from their line and the point farthest from that plane.
	var ext []int
	for axis := range 3 {
		lo, hi := idx[0], idx[0]
		for _, i := range idx {
			c, l, h := axisOf(pts[i], axis), axisOf(pts[lo], axis), axisOf(pts[hi], axis)
			if c < l {
				lo = i
			}
			if c > h {
				hi = i
			}
		}
		ext = append(ext, lo, hi)
	}
	a, b, best := -1, -1, -1.0
	for i := range ext {
		for j := i + 1; j < len(ext); j++ {
			if d := pts[ext[i]].Sub(pts[ext[j]]).LenSq(); d > best {
				a, b, best = ext[i], ext[j], d
			}
		}
	}
	if math.Sqrt(best) <= tol {
		return nil, ErrFlatHull
	}
	ab := pts[b].Sub(pts[a]).Norm()
	c, best := -1, -1.0
	for _, i := range idx {
		r := pts[i].Sub(pts[a])
		if d := r.Sub(ab.Scale(r.Dot(ab))).LenSq(); d > best {
			c, best = i, d
		}
	}
	if math.Sqrt(best) <= tol {
		return nil, ErrFlatHull
	}
	pn := pts[b].Sub(pts[a]).Cross(pts[c].Sub(pts[a])).Norm()
	d, best := -1, -1.0
	for _, i := range idx {
		if dd := math.Abs(pts[i].Sub(pts[a]).Dot(pn)); dd > best {
			d, best = i, dd
		}
	}
	if best <= tol {
		return nil, ErrFlatHull
	}

	tet := [4]int{a, b, c, d}
	if tris, ok := growHull(pts, idx, tet, bb, tol, false); ok {
		return tris, nil
	}
	tris, _ := growHull(pts, idx, tet, bb, tol, true)
	return tris, nil
}

// growHull grows the tetrahedron tet of pts to the hull of the points idx. Which faces a new corner sees is told from its distance to them, which rounding can get wrong where many points are almost on one plane, as on the rim of a cut: the hull then folds over itself, and growHull reports false. With exact set the side of a face a point is on is worked out without rounding, so the hull cannot fold, at some cost in time.
func growHull(pts []Vec3, idx []int, tet [4]int, bb BBox, tol float64, exact bool) ([][3]int, bool) {
	diag := bb.Max.Sub(bb.Min).Len()
	size := max(bb.Max.X, -bb.Min.X, bb.Max.Y, -bb.Min.Y, bb.Max.Z, -bb.Min.Z)
	var faces []qhFace
	// above reports whether point i, at distance d from face fi, is outside it.
	above := func(fi, i int, d float64) bool {
		v := &faces[fi].v
		return d > tol && (!exact || planeSide(pts[v[0]], pts[v[1]], pts[v[2]], pts[i]) > 0)
	}
	// sees reports whether an eye at point i sees face fi. Exactly, a face the eye is level with counts as seen, so that no new face is flat.
	sees := func(fi, i int) bool {
		if !exact {
			return faces[fi].dist(pts[i]) > tol
		}
		v := &faces[fi].v
		return planeSide(pts[v[0]], pts[v[1]], pts[v[2]], pts[i]) >= 0
	}
	// seenBy holds, for each face, the last eye it was found visible from, or -1.
	var seenBy []int
	// half maps each directed edge of a live face to that face.
	half := make(map[[2]int]int)
	addFace := func(v0, v1, v2 int) int {
		e1, e2 := pts[v1].Sub(pts[v0]), pts[v2].Sub(pts[v0])
		cross := e1.Cross(e2)
		n := cross.Norm()
		// Each corner is off by about a rounding of its coordinates, which tilts the face by that over its height, the cross product over its longest side.
		tilt := 1e-15 * size * max(e1.Len(), e2.Len(), e1.Sub(e2).Len()) / cross.Len()
		fi := len(faces)
		faces = append(faces, qhFace{v: [3]int{v0, v1, v2}, n: n, off: n.Dot(pts[v0]), tilt: tilt * diag})
		seenBy = append(seenBy, -1)
		for e := range 3 {
			half[[2]int{faces[fi].v[e], faces[fi].v[(e+1)%3]}] = fi
		}
		return fi
	}
	for _, tri := range [4][4]int{{0, 1, 2, 3}, {0, 3, 1, 2}, {0, 2, 3, 1}, {1, 3, 2, 0}} {
		v0, v1, v2, opp := tet[tri[0]], tet[tri[1]], tet[tri[2]], tet[tri[3]]
		n := pts[v1].Sub(pts[v0]).Cross(pts[v2].Sub(pts[v0]))
		if n.Dot(pts[opp].Sub(pts[v0])) > 0 {
			v1, v2 = v2, v1
		}
		addFace(v0, v1, v2)
	}

	// assign puts point i in the outside set of the face among cands it lies farthest above, if any.
	assign := func(i int, cands []int) {
		bestF, bestD := -1, tol
		for _, fi := range cands {
			if dd := faces[fi].dist(pts[i]); dd > bestD && above(fi, i, dd) {
				bestF, bestD = fi, dd
			}
		}
		if bestF >= 0 {
			faces[bestF].outside = append(faces[bestF].outside, i)
		}
	}
	onHull := make([]bool, len(pts))
	for _, i := range tet {
		onHull[i] = true
	}
	initial := []int{0, 1, 2, 3}
	for _, i := range idx {
		if !onHull[i] {
			assign(i, initial)
		}
	}

	for {
		// Points only ever move to faces added at the end, so one pass over the growing list leaves no outside point behind.
		for next := 0; next < len(faces); next++ {
			f := &faces[next]
			if f.dead || len(f.outside) == 0 {
				continue
			}
			eye, eyeD := -1, -1.0
			for _, i := range f.outside {
				if dd := f.dist(pts[i]); dd > eyeD {
					eye, eyeD = i, dd
				}
			}
			// The faces the eye sees, grown across edges from the face that holds it.
			seenBy[next] = eye
			order := []int{next}
			for k := 0; k < len(order); k++ {
				fi := order[k]
				for e := range 3 {
					u, v := faces[fi].v[e], faces[fi].v[(e+1)%3]
					nb := half[[2]int{v, u}]
					if seenBy[nb] != eye && sees(nb, eye) {
						seenBy[nb] = eye
						order = append(order, nb)
					}
				}
			}
			slices.Sort(order)
			// Each edge from a visible face to a hidden one is on the horizon; joining it to the eye keeps its winding.
			var orphans, horizon [][2]int
			for _, fi := range order {
				for e := range 3 {
					u, v := faces[fi].v[e], faces[fi].v[(e+1)%3]
					if seenBy[half[[2]int{v, u}]] != eye {
						horizon = append(horizon, [2]int{u, v})
					}
				}
			}
			for _, fi := range order {
				for e := range 3 {
					delete(half, [2]int{faces[fi].v[e], faces[fi].v[(e+1)%3]})
				}
				faces[fi].dead = true
				for _, i := range faces[fi].outside {
					if i != eye {
						orphans = append(orphans, [2]int{i, fi})
					}
				}
				faces[fi].outside = nil
			}
			var added []int
			for _, h := range horizon {
				added = append(added, addFace(h[0], h[1], eye))
			}
			onHull[eye] = true
			for _, o := range orphans {
				assign(o[0], added)
			}
		}
		// A point dropped when its face was replaced may still lie above an old face; queue any such point again, and stop when none does.
		var live []int
		for fi := range faces {
			if !faces[fi].dead {
				live = append(live, fi)
			}
		}
		requeued := false
		planes := newQHPlanes(faces, live, bb, size)
		if !exact {
			for _, i := range idx {
				if onHull[i] && planes.highest(pts[i], quickHullFold*diag, func(fi int, d float64) bool { return d > faces[fi].tilt }) >= 0 {
					return nil, false
				}
			}
		}
		for _, i := range idx {
			if onHull[i] {
				continue
			}
			if fi := planes.highest(pts[i], tol, func(fi int, d float64) bool { return above(fi, i, d) }); fi >= 0 {
				faces[fi].outside = append(faces[fi].outside, i)
				requeued = true
			}
		}
		if !requeued {
			out := make([][3]int, 0, len(live))
			for _, fi := range live {
				out = append(out, faces[fi].v)
			}
			return out, true
		}
	}
}

// qhPlanes finds the face of a hull a point lies farthest above without looking at every face: a binary tree over the faces, split by their normals, whose nodes bound the distance of a point above all faces in them.
type qhPlanes struct {
	faces  []qhFace
	order  []int
	nodes  []qhPlaneNode
	centre Vec3
	// slack is the rounding error the bounds may have, so a subtree is skipped only when none of its faces can win.
	slack float64
}

// qhPlaneNode covers faces order[first:last]; its children, when it has any, are the next node and node right.
type qhPlaneNode struct {
	lo, hi             Vec3
	off                float64
	first, last, right int
}

// qhPlaneLeaf is the most faces of a leaf of qhPlanes.
const qhPlaneLeaf = 8

func newQHPlanes(faces []qhFace, live []int, bb BBox, size float64) *qhPlanes {
	t := &qhPlanes{faces: faces, order: slices.Clone(live), centre: bb.Min.Add(bb.Max).Scale(0.5)}
	t.slack = 1e-14 * size
	t.build(0, len(live))
	return t
}

func (t *qhPlanes) build(first, last int) {
	at := len(t.nodes)
	inf := math.Inf(1)
	n := qhPlaneNode{lo: Vec3{X: inf, Y: inf, Z: inf}, hi: Vec3{X: -inf, Y: -inf, Z: -inf}, off: inf, first: first, last: last}
	for _, fi := range t.order[first:last] {
		f := &t.faces[fi]
		n.lo = Vec3{X: min(n.lo.X, f.n.X), Y: min(n.lo.Y, f.n.Y), Z: min(n.lo.Z, f.n.Z)}
		n.hi = Vec3{X: max(n.hi.X, f.n.X), Y: max(n.hi.Y, f.n.Y), Z: max(n.hi.Z, f.n.Z)}
		n.off = min(n.off, f.off-f.n.Dot(t.centre))
	}
	t.nodes = append(t.nodes, n)
	if last-first <= qhPlaneLeaf {
		return
	}
	size := n.hi.Sub(n.lo)
	axis := 0
	for a := 1; a < 3; a++ {
		if axisOf(size, a) > axisOf(size, axis) {
			axis = a
		}
	}
	// Faces go to the half of the box their normal is in, or, where normals hardly differ, to halves of the list.
	mid, cut := first, (axisOf(n.lo, axis)+axisOf(n.hi, axis))/2
	for k := first; k < last; k++ {
		if axisOf(t.faces[t.order[k]].n, axis) < cut {
			t.order[mid], t.order[k] = t.order[k], t.order[mid]
			mid++
		}
	}
	if mid == first || mid == last || axisOf(size, axis) < 1e-12 {
		mid = (first + last) / 2
	}
	t.build(first, mid)
	t.nodes[at].right = len(t.nodes)
	t.build(mid, last)
}

// highest returns the face p lies farthest above, the first of equals, among those it lies more than tol above and counts accepts, or -1 when there is none.
func (t *qhPlanes) highest(p Vec3, tol float64, counts func(fi int, d float64) bool) int {
	r := p.Sub(t.centre)
	bound := func(at int) float64 {
		n := &t.nodes[at]
		return max(n.lo.X*r.X, n.hi.X*r.X) + max(n.lo.Y*r.Y, n.hi.Y*r.Y) + max(n.lo.Z*r.Z, n.hi.Z*r.Z) - n.off + t.slack
	}
	best, bestD := -1, tol
	type visit struct {
		at    int
		bound float64
	}
	stack := append(make([]visit, 0, 64), visit{0, bound(0)})
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if v.bound < bestD {
			continue
		}
		n := &t.nodes[v.at]
		if n.right > 0 {
			// The child with the higher bound goes on top, so the other is more likely to be skipped.
			a, b := visit{v.at + 1, bound(v.at + 1)}, visit{n.right, bound(n.right)}
			if a.bound > b.bound {
				a, b = b, a
			}
			stack = append(stack, a, b)
			continue
		}
		for _, fi := range t.order[n.first:n.last] {
			if d := t.faces[fi].dist(p); (d > bestD || (d == bestD && fi < best)) && counts(fi, d) {
				best, bestD = fi, d
			}
		}
	}
	return best
}

// planeSide returns 1 when p is on the side of the plane through a, b and c from which they run counterclockwise, -1 when it is on the other side and 0 when it is on the plane, without rounding.
func planeSide(a, b, c, p Vec3) int {
	u, v, w := b.Sub(a), c.Sub(a), p.Sub(a)
	x, y, z := w.X*(u.Y*v.Z-u.Z*v.Y), w.Y*(u.Z*v.X-u.X*v.Z), w.Z*(u.X*v.Y-u.Y*v.X)
	most := math.Abs(w.X)*(math.Abs(u.Y*v.Z)+math.Abs(u.Z*v.Y)) + math.Abs(w.Y)*(math.Abs(u.Z*v.X)+math.Abs(u.X*v.Z)) + math.Abs(w.Z)*(math.Abs(u.X*v.Y)+math.Abs(u.Y*v.X))
	switch det, off := x+y+z, 1e-15*most; {
	case det > off:
		return 1
	case det < -off:
		return -1
	}
	diff := func(p, q float64) *big.Rat {
		return new(big.Rat).Sub(new(big.Rat).SetFloat64(p), new(big.Rat).SetFloat64(q))
	}
	minor := func(p, q, r, s *big.Rat) *big.Rat {
		return new(big.Rat).Sub(new(big.Rat).Mul(p, q), new(big.Rat).Mul(r, s))
	}
	ux, uy, uz := diff(b.X, a.X), diff(b.Y, a.Y), diff(b.Z, a.Z)
	vx, vy, vz := diff(c.X, a.X), diff(c.Y, a.Y), diff(c.Z, a.Z)
	det := new(big.Rat).Mul(diff(p.X, a.X), minor(uy, vz, uz, vy))
	det.Add(det, new(big.Rat).Mul(diff(p.Y, a.Y), minor(uz, vx, ux, vz)))
	det.Add(det, new(big.Rat).Mul(diff(p.Z, a.Z), minor(ux, vy, uy, vx)))
	return det.Sign()
}

func axisOf(p Vec3, axis int) float64 {
	switch axis {
	case 0:
		return p.X
	case 1:
		return p.Y
	}
	return p.Z
}

// ConvexHullTriangles returns the convex hull of pts as triangles of indices into pts, wound counterclockwise seen from outside, by the same double-precision quickhull as Hull. It fails when the points span no volume.
func ConvexHullTriangles(pts []Vec3) ([][3]int, error) { return QuickHull(pts) }
