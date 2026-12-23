package cadcore

import (
	"errors"
	"math"
)

// errFlatHull reports points that are all on one plane, line or point, which bound no volume.
var ErrFlatHull = errors.New("the points span no volume")

// quickHullTol is the distance, relative to the points' bounding-box diagonal, within which a point counts as on a hull face rather than outside it.
const quickHullTol = 1e-10

// qhFace is one triangle of the hull being built, wound counterclockwise seen from outside.
type qhFace struct {
	v       [3]int
	n       Vec3
	off     float64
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

	var faces []qhFace
	// half maps each directed edge of a live face to that face.
	half := make(map[[2]int]int)
	addFace := func(v0, v1, v2 int) int {
		n := pts[v1].Sub(pts[v0]).Cross(pts[v2].Sub(pts[v0])).Norm()
		fi := len(faces)
		faces = append(faces, qhFace{v: [3]int{v0, v1, v2}, n: n, off: n.Dot(pts[v0])})
		for e := range 3 {
			half[[2]int{faces[fi].v[e], faces[fi].v[(e+1)%3]}] = fi
		}
		return fi
	}
	tet := [4]int{a, b, c, d}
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
			if dd := faces[fi].dist(pts[i]); dd > bestD {
				bestF, bestD = fi, dd
			}
		}
		if bestF >= 0 {
			faces[bestF].outside = append(faces[bestF].outside, i)
		}
	}
	onHull := map[int]bool{a: true, b: true, c: true, d: true}
	initial := []int{0, 1, 2, 3}
	for _, i := range idx {
		if !onHull[i] {
			assign(i, initial)
		}
	}

	for {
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
			p := pts[eye]
			// The faces the eye sees, grown across edges from the face that holds it.
			visible := map[int]bool{next: true}
			queue := []int{next}
			for len(queue) > 0 {
				fi := queue[0]
				queue = queue[1:]
				for e := range 3 {
					u, v := faces[fi].v[e], faces[fi].v[(e+1)%3]
					nb := half[[2]int{v, u}]
					if !visible[nb] && faces[nb].dist(p) > tol {
						visible[nb] = true
						queue = append(queue, nb)
					}
				}
			}
			// Each edge from a visible face to a hidden one is on the horizon; joining it to the eye keeps its winding.
			var orphans, horizon [][2]int
			var order []int
			for fi := range faces {
				if visible[fi] {
					order = append(order, fi)
				}
			}
			for _, fi := range order {
				for e := range 3 {
					u, v := faces[fi].v[e], faces[fi].v[(e+1)%3]
					if !visible[half[[2]int{v, u}]] {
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
			next = -1
		}
		// A point dropped when its face was replaced may still lie above an old face; queue any such point again, and stop when none does.
		var live []int
		for fi := range faces {
			if !faces[fi].dead {
				live = append(live, fi)
			}
		}
		requeued := false
		for _, i := range idx {
			if onHull[i] {
				continue
			}
			for _, fi := range live {
				if faces[fi].dist(pts[i]) > tol {
					assign(i, live)
					requeued = true
					break
				}
			}
		}
		if !requeued {
			out := make([][3]int, 0, len(live))
			for _, fi := range live {
				out = append(out, faces[fi].v)
			}
			return out, nil
		}
	}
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
