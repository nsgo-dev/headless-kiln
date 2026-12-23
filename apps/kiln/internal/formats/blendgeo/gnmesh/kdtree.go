package gnmesh

import (
	"math"
	"slices"
)

// kdTree finds the nearest of a set of points.
type kdTree struct {
	pts   [][3]float64
	nodes []kdNode
	root  int
}

type kdNode struct {
	point       int
	axis        int
	left, right int
}

func newKDTree(pts [][3]float64) *kdTree {
	t := &kdTree{pts: pts}
	idx := make([]int, len(pts))
	for i := range idx {
		idx[i] = i
	}
	t.root = t.build(idx, 0)
	return t
}

func (t *kdTree) build(idx []int, depth int) int {
	if len(idx) == 0 {
		return -1
	}
	axis := depth % 3
	slices.SortFunc(idx, func(a, b int) int {
		switch pa, pb := t.pts[a][axis], t.pts[b][axis]; {
		case pa < pb:
			return -1
		case pa > pb:
			return 1
		}
		return a - b
	})
	m := len(idx) / 2
	n := len(t.nodes)
	t.nodes = append(t.nodes, kdNode{point: idx[m], axis: axis})
	left := t.build(slices.Clone(idx[:m]), depth+1)
	right := t.build(slices.Clone(idx[m+1:]), depth+1)
	t.nodes[n].left, t.nodes[n].right = left, right
	return n
}

// nearest returns the index of the point nearest q other than skip, the lowest index among equally near ones, -1 when there is none.
func (t *kdTree) nearest(q [3]float64, skip int) int {
	best, bestD := -1, math.Inf(1)
	var walk func(n int)
	walk = func(n int) {
		if n < 0 {
			return
		}
		nd := t.nodes[n]
		p := t.pts[nd.point]
		if nd.point != skip {
			d := sqDist(p, q)
			if d < bestD || d == bestD && nd.point < best {
				best, bestD = nd.point, d
			}
		}
		diff := q[nd.axis] - p[nd.axis]
		near, far := nd.left, nd.right
		if diff > 0 {
			near, far = far, near
		}
		walk(near)
		if diff*diff <= bestD {
			walk(far)
		}
	}
	walk(t.root)
	return best
}

func sqDist(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}
