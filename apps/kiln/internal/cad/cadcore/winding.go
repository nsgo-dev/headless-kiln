package cadcore

import "math"

const (
	// windingUnsure is how near to one half Inside takes the winding number again from every triangle: summing in another order moves it by far less.
	windingUnsure = 1e-6
	// windingLeaf is how many triangles a node holds at most to go without a cap.
	windingLeaf = 16
)

// windingCap closes the triangles below a node of a TriBVH: the fan of triangles from the first of edges' points over all of them, the edges its triangles do not share, turns by the same solid angle as they do at any point outside the node's bounds, since the two together close a surface that lies within them.
type windingCap struct {
	// edges are indices into TriBVH.capPts, in the direction their triangles run.
	edges [][2]int32
	// ok is unset for a node too small for a cap, which has no edges here, or whose triangles share too few for it to be worth it.
	ok bool
}

// Inside reports whether WindingNumber is more than one half at p, and always gives that function's answer. Below a node of the tree that p is outside of it sums the solid angles of the node's cap rather than its triangles', so for a closed mesh of n triangles it takes in the order of √n solid angles instead of n. The cap's sum is the triangles' own and no approximation (Jacobson, Kavan and Sorkine-Hornung, "Robust Inside-Outside Segmentation using Generalized Winding Numbers", 2013), so only rounding differs.
func (b *TriBVH) Inside(p Vec3) bool {
	if len(b.tris) == 0 || !boxContainsPoint(b.nodes[0].bounds, p, 1e-9) {
		return false
	}
	b.capOnce.Do(b.buildCaps)
	// margin keeps p clear of the caps, close to which a solid angle loses its precision.
	sz := b.nodes[0].bounds.Size()
	margin := 1e-6 * max(sz.X, sz.Y, sz.Z)
	var sum float64
	var scratch [64]int
	stack := append(scratch[:0], 0)
	for len(stack) > 0 {
		ni := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &b.nodes[ni]
		switch {
		case b.caps[ni].ok && !boxContainsPoint(nd.bounds, p, margin):
			edges := b.caps[ni].edges
			for _, e := range edges {
				sum += solidAngle(b.capPts[e[0]], b.capPts[e[1]], b.capPts[edges[0][0]], p)
			}
		case nd.left >= 0:
			stack = append(stack, nd.right, nd.left)
		default:
			for _, ti := range b.order[nd.start : nd.start+nd.count] {
				v := &b.tris[ti].V
				sum += solidAngle(v[0], v[1], v[2], p)
			}
		}
	}
	if w := sum / (4.0 * math.Pi); math.Abs(w-0.5) > windingUnsure {
		return w > 0.5
	}
	return b.WindingNumber(p) > 0.5
}

// Deep reports whether p lies inside, as Inside has it, and more than d from every triangle. On the surface, where rounding or the angle of an edge decides what Inside says, it is false.
func (b *TriBVH) Deep(p Vec3, d float64) bool {
	var scratch [32]int
	for _, ti := range b.QueryPoint(p, d, scratch[:0]) {
		if v := &b.tris[ti].V; pointTriDistSq(p, v[0], v[1], v[2]) <= d*d {
			return false
		}
	}
	return b.Inside(p)
}

// closedSurface reports whether each edge of b's triangles is shared by as many running one way along it as the other, so that the winding number is a whole number off the surface. It is false for a surface of too few triangles for a cap, which are soon summed.
func (b *TriBVH) closedSurface() bool {
	if len(b.nodes) == 0 {
		return false
	}
	b.capOnce.Do(b.buildCaps)
	return b.caps[0].ok && len(b.caps[0].edges) == 0
}

// meetsBox reports whether a triangle's bounds come within eps of q.
func (b *TriBVH) meetsBox(q BBox, eps float64) bool {
	var scratch [64]int
	stack := append(scratch[:0], 0)
	for len(stack) > 0 {
		nd := &b.nodes[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		switch {
		case !BoxesOverlap(nd.bounds, q, eps):
		case nd.left >= 0:
			stack = append(stack, nd.right, nd.left)
		default:
			for _, ti := range b.order[nd.start : nd.start+nd.count] {
				if BoxesOverlap(b.tris[ti].Bounds, q, eps) {
					return true
				}
			}
		}
	}
	return false
}

// buildCaps makes the caps of the nodes, each from those of its two halves. Triangles share an edge when its ends are at the same places in both and they run along it in opposite directions.
func (b *TriBVH) buildCaps() {
	b.caps = make([]windingCap, len(b.nodes))
	ids := make(map[Vec3]int32, len(b.tris)/2)
	corners := make([][3]int32, len(b.tris))
	for i := range b.tris {
		for k, p := range b.tris[i].V {
			id, ok := ids[p]
			if !ok {
				id = int32(len(b.capPts))
				ids[p] = id
				b.capPts = append(b.capPts, p)
			}
			corners[i][k] = id
		}
	}
	// A node comes before those below it in nodes, so going backwards meets its halves first. The triangles below a node are consecutive in order.
	type run struct{ start, count int }
	runs := make([]run, len(b.nodes))
	for ni := len(b.nodes) - 1; ni >= 0; ni-- {
		nd := &b.nodes[ni]
		if nd.left < 0 {
			runs[ni] = run{nd.start, nd.count}
			continue
		}
		l, r := runs[nd.left], runs[nd.right]
		runs[ni] = run{l.start, l.count + r.count}
		if runs[ni].count <= windingLeaf {
			continue
		}
		var edges [][2]int32
		for _, h := range [2]int{nd.left, nd.right} {
			if runs[h].count > windingLeaf {
				edges = append(edges, b.caps[h].edges...)
			} else {
				for _, ti := range b.order[runs[h].start : runs[h].start+runs[h].count] {
					c := corners[ti]
					edges = append(edges, [2]int32{c[0], c[1]}, [2]int32{c[1], c[2]}, [2]int32{c[2], c[0]})
				}
			}
		}
		open := make(map[[2]int32]int, len(edges))
		for _, e := range edges {
			if back := [2]int32{e[1], e[0]}; open[back] > 0 {
				open[back]--
			} else {
				open[e]++
			}
		}
		var left [][2]int32
		for _, e := range edges {
			if open[e] > 0 {
				open[e]--
				left = append(left, e)
			}
		}
		b.caps[ni] = windingCap{edges: left, ok: len(left) <= 2*runs[ni].count}
	}
}

// solidAngle is the signed solid angle triangle v0, v1, v2 covers seen from p (Van Oosterom and Strackee, 1983), 0 for a point on one of its corners.
func solidAngle(v0, v1, v2, p Vec3) float64 {
	a, b, c := v0.Sub(p), v1.Sub(p), v2.Sub(p)
	la, lb, lc := a.Len(), b.Len(), c.Len()
	if la < 1e-15 || lb < 1e-15 || lc < 1e-15 {
		return 0
	}
	num := a.Dot(b.Cross(c))
	den := la*lb*lc + a.Dot(b)*lc + b.Dot(c)*la + c.Dot(a)*lb
	return 2.0 * math.Atan2(num, den)
}
