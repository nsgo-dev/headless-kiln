package templatewrap

import (
	"math"
	"slices"
)

// targetSurface is the target's triangles welded by position, with smooth vertex normals and the welded edges that only one triangle uses, which border its holes, behind a bounding volume hierarchy for closest-point queries.
type targetSurface struct {
	pos     []v3
	tris    [][3]int32
	vnorm   []v3
	area    []float64
	edgeUse map[[2]int32]int32
	nodes   []bvhNode
	order   []int32
	// first is the welded vertex of each target vertex counted across parts in drawable then part order, -1 for one that is not finite.
	first []int32
}

type bvhNode struct {
	min, max    v3
	left, right int32 // children, -1 for a leaf
	start, end  int32 // the leaf's range of order
}

// hit is the closest point of the target to a query: the point, its triangle, its barycentric weights over the triangle's corners, its squared distance, the target's smooth normal there and whether it lies on a hole's border.
type hit struct {
	p      v3
	tri    int32
	w      [3]float64
	d2     float64
	n      v3
	border bool
}

func newTargetSurface(pos []v3, tris [][3]int32) *targetSurface {
	t := &targetSurface{pos: pos, tris: tris, vnorm: make([]v3, len(pos)), area: make([]float64, len(tris)), edgeUse: map[[2]int32]int32{}}
	for ti, tr := range tris {
		a, b, c := pos[tr[0]], pos[tr[1]], pos[tr[2]]
		fn := cross(sub(b, a), sub(c, a))
		t.area[ti] = norm(fn) / 2
		for k := range 3 {
			t.vnorm[tr[k]] = add(t.vnorm[tr[k]], fn)
			t.edgeUse[edgeKey(tr[k], tr[(k+1)%3])]++
		}
	}
	for i := range t.vnorm {
		t.vnorm[i] = unit(t.vnorm[i])
	}
	t.order = make([]int32, len(tris))
	for i := range t.order {
		t.order[i] = int32(i)
	}
	cent := make([]v3, len(tris))
	for ti, tr := range tris {
		cent[ti] = scale(add(add(pos[tr[0]], pos[tr[1]]), pos[tr[2]]), 1.0/3)
	}
	if len(tris) > 0 {
		t.build(cent, 0, int32(len(tris)))
	}
	return t
}

func edgeKey(a, b int32) [2]int32 {
	if a > b {
		a, b = b, a
	}
	return [2]int32{a, b}
}

const bvhLeaf = 4

func (t *targetSurface) build(cent []v3, start, end int32) int32 {
	idx := int32(len(t.nodes))
	t.nodes = append(t.nodes, bvhNode{left: -1, right: -1, start: start, end: end})
	lo := v3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := v3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	clo, chi := lo, hi
	for _, ti := range t.order[start:end] {
		for _, vi := range t.tris[ti] {
			p := t.pos[vi]
			for k := range 3 {
				lo[k] = min(lo[k], p[k])
				hi[k] = max(hi[k], p[k])
			}
		}
		for k := range 3 {
			clo[k] = min(clo[k], cent[ti][k])
			chi[k] = max(chi[k], cent[ti][k])
		}
	}
	t.nodes[idx].min, t.nodes[idx].max = lo, hi
	if end-start <= bvhLeaf {
		return idx
	}
	axis := 0
	for k := 1; k < 3; k++ {
		if chi[k]-clo[k] > chi[axis]-clo[axis] {
			axis = k
		}
	}
	seg := t.order[start:end]
	slices.SortFunc(seg, func(a, b int32) int {
		if ca, cb := cent[a][axis], cent[b][axis]; ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		return int(a - b)
	})
	mid := start + (end-start)/2
	l := t.build(cent, start, mid)
	r := t.build(cent, mid, end)
	t.nodes[idx].left, t.nodes[idx].right = l, r
	return idx
}

func boxDist2(lo, hi, p v3) float64 {
	d := 0.0
	for k := range 3 {
		if p[k] < lo[k] {
			d += (lo[k] - p[k]) * (lo[k] - p[k])
		} else if p[k] > hi[k] {
			d += (p[k] - hi[k]) * (p[k] - hi[k])
		}
	}
	return d
}

// closest returns the target point nearest p; ties go to the lower triangle index, so the answer does not depend on the traversal.
func (t *targetSurface) closest(p v3) hit {
	best := hit{d2: math.Inf(1), tri: -1}
	if len(t.nodes) == 0 {
		return best
	}
	var stack [128]int32
	sp := 0
	stack[sp] = 0
	sp++
	for sp > 0 {
		sp--
		ni := stack[sp]
		nd := &t.nodes[ni]
		if boxDist2(nd.min, nd.max, p) > best.d2 {
			continue
		}
		if nd.left < 0 {
			for _, ti := range t.order[nd.start:nd.end] {
				tr := t.tris[ti]
				q, w := closestOnTri(p, t.pos[tr[0]], t.pos[tr[1]], t.pos[tr[2]])
				d2 := dot(sub(q, p), sub(q, p))
				if d2 < best.d2 || (d2 == best.d2 && ti < best.tri) {
					best = hit{p: q, tri: ti, w: w, d2: d2}
				}
			}
			continue
		}
		l, r := nd.left, nd.right
		dl := boxDist2(t.nodes[l].min, t.nodes[l].max, p)
		dr := boxDist2(t.nodes[r].min, t.nodes[r].max, p)
		if dl < dr {
			l, r = r, l
		}
		if sp+2 > len(stack) {
			continue
		}
		stack[sp] = l
		stack[sp+1] = r
		sp += 2
	}
	if best.tri >= 0 {
		tr := t.tris[best.tri]
		best.n = unit(add(add(scale(t.vnorm[tr[0]], best.w[0]), scale(t.vnorm[tr[1]], best.w[1])), scale(t.vnorm[tr[2]], best.w[2])))
		best.border = t.onBorder(tr, best.w)
	}
	return best
}

// onBorder reports whether the point with weights w on triangle tr lies on an edge only one triangle uses, or on a corner such an edge ends at.
func (t *targetSurface) onBorder(tr [3]int32, w [3]float64) bool {
	const eps = 1e-9
	for k := range 3 {
		a, b := tr[k], tr[(k+1)%3]
		opp := (k + 2) % 3
		if w[opp] <= eps && t.edgeUse[edgeKey(a, b)] == 1 {
			return true
		}
	}
	for k := range 3 {
		if w[k] >= 1-eps {
			for j := range 3 {
				if j != k && (t.edgeUse[edgeKey(tr[k], tr[j])] == 1) {
					return true
				}
			}
		}
	}
	return false
}

// closestOnTri is the point of triangle abc nearest p and its barycentric weights over a, b and c (Ericson, Real-Time Collision Detection 5.1.5).
func closestOnTri(p, a, b, c v3) (v3, [3]float64) {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, [3]float64{1, 0, 0}
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, [3]float64{0, 1, 0}
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return add(a, scale(ab, v)), [3]float64{1 - v, v, 0}
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, [3]float64{0, 0, 1}
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return add(a, scale(ac, w)), [3]float64{1 - w, 0, w}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return add(b, scale(sub(c, b), w)), [3]float64{0, 1 - w, w}
	}
	den := va + vb + vc
	if den == 0 {
		return a, [3]float64{1, 0, 0}
	}
	v, w := vb/den, vc/den
	return add(add(a, scale(ab, v)), scale(ac, w)), [3]float64{1 - v - w, v, w}
}
