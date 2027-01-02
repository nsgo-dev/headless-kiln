package scenecore7

import (
	"math"
	"math/bits"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// centred is a triangle with its centre, which the build sorts by.
type centred struct {
	at [3]float64
	id int32
}

// apart is how many triangles a node holds at least for its two halves to be built at the same time.
const apart = 8192

// Build sorts the triangles, whose centres are in cent, into nodes: each splits at the median of its widest axis, the order within a leaf being that along its parent's. The tree depends on the triangles alone, however many cores build it.
func (b *SurfaceBVH) Build(cent [][3]float64) {
	v := make([]centred, len(cent))
	for i, c := range cent {
		v[i] = centred{c, int32(i)}
	}
	b.Nodes = b.grow(make([]scenecore3.SurfaceNode, 0, 2*len(v)/scenecore3.SurfaceLeafSize+1), v, 0, -1)
	b.Order = make([]int32, len(v))
	for i := range v {
		b.Order[i] = v[i].id
	}
}

// grow appends the node over v, which starts at start of the whole order and was split off along axis (-1 for the root), and all nodes below it, left before right.
func (b *SurfaceBVH) grow(nodes []scenecore3.SurfaceNode, v []centred, start, axis int) []scenecore3.SurfaceNode {
	at := len(nodes)
	nodes = append(nodes, scenecore3.SurfaceNode{Left: -1, Right: -1, Start: int32(start), Count: int32(len(v))})
	n := &nodes[at]
	wide := -1
	if len(v) > scenecore3.SurfaceLeafSize {
		wide = widest(v)
	}
	if wide < 0 {
		if axis >= 0 {
			slices.SortFunc(v, func(x, y centred) int { return order(&x, &y, axis) })
		}
		n.Lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		n.Hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for i := range v {
			for _, p := range &b.Tris[v[i].id] {
				for a := range 3 {
					n.Lo[a], n.Hi[a] = min(n.Lo[a], p[a]), max(n.Hi[a], p[a])
				}
			}
		}
		return nodes
	}
	mid := len(v) / 2
	halve(v, mid, wide)
	var right int
	if len(v) < apart {
		nodes = b.grow(nodes, v[:mid], start, wide)
		right = len(nodes)
		nodes = b.grow(nodes, v[mid:], start+mid, wide)
	} else {
		var l, r []scenecore3.SurfaceNode
		var wg sync.WaitGroup
		wg.Go(func() { l = b.grow(nil, v[:mid], start, wide) })
		r = b.grow(nil, v[mid:], start+mid, wide)
		wg.Wait()
		nodes = graft(nodes, l)
		right = len(nodes)
		nodes = graft(nodes, r)
	}
	n = &nodes[at]
	n.Left, n.Right, n.Count = int32(at+1), int32(right), 0
	l, r := &nodes[at+1], &nodes[right]
	for a := range 3 {
		n.Lo[a], n.Hi[a] = min(l.Lo[a], r.Lo[a]), max(l.Hi[a], r.Hi[a])
	}
	return nodes
}

// graft appends a tree built by itself to nodes.
func graft(nodes, tree []scenecore3.SurfaceNode) []scenecore3.SurfaceNode {
	by := int32(len(nodes))
	nodes = append(nodes, tree...)
	for i := range nodes[by:] {
		if n := &nodes[int(by)+i]; n.Left >= 0 {
			n.Left, n.Right = n.Left+by, n.Right+by
		}
	}
	return nodes
}

// widest is the axis along which the centres of v lie farthest apart, the first of equals, or -1 when they are all at one place.
func widest(v []centred) int {
	lo, hi := v[0].at, v[0].at
	for i := range v {
		for a, c := range &v[i].at {
			lo[a], hi[a] = min(lo[a], c), max(hi[a], c)
		}
	}
	axis := 0
	for a := 1; a < 3; a++ {
		if hi[a]-lo[a] > hi[axis]-lo[axis] {
			axis = a
		}
	}
	if hi[axis]-lo[axis] <= 0 {
		return -1
	}
	return axis
}

// order compares two triangles by their centres along axis, then by their index.
func order(x, y *centred, axis int) int {
	switch {
	case x.at[axis] < y.at[axis]:
		return -1
	case x.at[axis] > y.at[axis]:
		return 1
	}
	return int(x.id - y.id)
}

// halve moves the mid first triangles of v along axis before all others, without sorting either half.
func halve(v []centred, mid, axis int) {
	for left := 2 * bits.Len(uint(len(v))); len(v) > 12 && left > 0; left-- {
		p := median(v, axis)
		i, j := 0, len(v)-1
		for i <= j {
			for order(&v[i], &p, axis) < 0 {
				i++
			}
			for order(&v[j], &p, axis) > 0 {
				j--
			}
			if i <= j {
				v[i], v[j] = v[j], v[i]
				i, j = i+1, j-1
			}
		}
		switch {
		case mid <= j:
			v = v[:j+1]
		case mid >= i:
			v, mid = v[i:], mid-i
		default:
			return
		}
	}
	slices.SortFunc(v, func(x, y centred) int { return order(&x, &y, axis) })
}

// median is the middle one of the first, the middle and the last of v along axis.
func median(v []centred, axis int) centred {
	a, b, c := &v[0], &v[len(v)/2], &v[len(v)-1]
	if order(a, b, axis) > 0 {
		a, b = b, a
	}
	if order(b, c, axis) > 0 {
		b = c
		if order(a, b, axis) > 0 {
			b = a
		}
	}
	return *b
}
