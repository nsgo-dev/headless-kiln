// Package raytree traces float64 rays against a fixed set of triangles on the CPU through a compact bounding volume hierarchy.
//
// The answers do not depend on the shape of the tree: its boxes are padded past what the triangle test accepts, the closest hit breaks a tie by the lower triangle id, and the builder runs in a fixed order, so the same triangles give the same bits however many cores build or trace them.
package raytree

import (
	"math"
	"slices"
	"sync"
)

const (
	// leafSize is the most triangles a leaf holds; a leaf reference has three bits for the count.
	leafSize = 4
	// bins is how many slabs of the widest centroid axis the builder weighs a split between.
	bins = 16
	// medianDepth is the depth past which the builder splits at the median, so a tree over 2^28 triangles stays within stackSize.
	medianDepth = 48
	stackSize   = 96
	// forkSize is the fewest triangles a subtree is built on a goroutine of its own for.
	forkSize = 16384
	// boxPad widens every box by this share of the tree's diagonal. It covers the float32 rounding of the box and the 1e-7 a hit may lie outside its triangle in barycentric coordinates.
	boxPad = 1e-6
)

// Tri is a triangle as the tests read it: a corner and the edges to the other two.
type Tri struct {
	V0, E1, E2 [3]float64
}

// Ref names a part of a Tree: a node with two children, or a leaf.
type Ref int32

// Leaf reports whether r is a leaf.
func (r Ref) Leaf() bool { return r < 0 }

func leafRef(start, count int) Ref { return ^Ref(start<<3 | (count - 1)) }

func (r Ref) span() (start, end uint32) {
	v := uint32(^r)
	return v >> 3, v>>3 + v&7 + 1
}

// node holds the boxes of its two children side by side, so one cache line decides both. box[c][0] is child c's low corner and box[c][1] its high one, relative to the tree's centre.
type node struct {
	box   [2][2][3]float32
	child [2]Ref
	_     [2]int32
}

// Tree is a bounding volume hierarchy over triangles the caller numbers. The zero Tree holds none and every query on it misses.
type Tree struct {
	nodes  []node
	tris   []Tri
	ids    []int32
	root   Ref
	lo, hi [3]float64
	// centre is what the boxes are relative to, so their float32 error scales with the size of the tree wherever it sits.
	centre [3]float64
}

// prim is a triangle while the tree is built: its box relative to the centre and its id.
type prim struct {
	lo, hi [3]float32
	id     int32
}

// Build builds the tree over the triangles ids names, whose corners tri returns. tri must be safe to call from several goroutines.
func Build(ids []int, tri func(id int) (a, b, c [3]float64)) *Tree {
	t := &Tree{}
	n := len(ids)
	if n == 0 {
		return t
	}
	inf := math.Inf(1)
	t.lo, t.hi = [3]float64{inf, inf, inf}, [3]float64{-inf, -inf, -inf}
	finite := func(id int) bool {
		a, b, c := tri(id)
		sum := 0.0
		for k := range 3 {
			sum += 0 * (a[k] + b[k] + c[k])
		}
		return sum == 0
	}
	if slices.ContainsFunc(ids, func(id int) bool { return !finite(id) }) {
		// No ray can meet a triangle with a NaN or infinite corner, which would spoil every box around it.
		ids = slices.DeleteFunc(slices.Clone(ids), func(id int) bool { return !finite(id) })
		if n = len(ids); n == 0 {
			return t
		}
	}
	for _, id := range ids {
		a, b, c := tri(id)
		for k := range 3 {
			t.lo[k] = min(t.lo[k], a[k], b[k], c[k])
			t.hi[k] = max(t.hi[k], a[k], b[k], c[k])
		}
	}
	diag := 0.0
	for k := range 3 {
		t.centre[k] = (t.lo[k] + t.hi[k]) / 2
		diag += (t.hi[k] - t.lo[k]) * (t.hi[k] - t.lo[k])
	}
	pad := boxPad * math.Sqrt(diag)
	prims := make([]prim, n)
	parallel(n, func(from, to int) {
		for i := from; i < to; i++ {
			a, b, c := tri(ids[i])
			p := &prims[i]
			p.id = int32(ids[i])
			for k := range 3 {
				p.lo[k] = float32(min(a[k], b[k], c[k]) - t.centre[k] - pad)
				p.hi[k] = float32(max(a[k], b[k], c[k]) - t.centre[k] + pad)
			}
		}
	})
	if n <= leafSize {
		t.root = leafRef(0, n)
	} else {
		// A subtree over m triangles has at most m-1 nodes, so each takes its own stretch of sparse whatever order they are built in; the nodes used are then laid out in depth-first order.
		sparse := make([]node, n-1)
		used := buildNode(sparse, prims, 0, 0)
		t.nodes = make([]node, 0, used)
		t.pack(sparse, 0)
	}
	t.ids = make([]int32, n)
	t.tris = make([]Tri, n)
	parallel(n, func(from, to int) {
		for i := from; i < to; i++ {
			id := prims[i].id
			a, b, c := tri(int(id))
			t.ids[i] = id
			t.tris[i] = Tri{V0: a, E1: sub(b, a), E2: sub(c, a)}
		}
	})
	return t
}

// buildNode builds the subtree over prims, which start at index first of all of them, into sparse[0] and the nodes after it, and returns how many nodes it used.
func buildNode(sparse []node, prims []prim, first, depth int) int {
	mid := split(prims, depth)
	n := &sparse[0]
	halves := [2][]prim{prims[:mid], prims[mid:]}
	// The left subtree takes at most mid-1 nodes, so the right one starts at mid.
	at := [2]int{1, max(mid, 1)}
	from := [2]int{first, first + mid}
	var used [2]int
	var wg sync.WaitGroup
	for c, half := range halves {
		n.box[c][0], n.box[c][1] = bounds(half)
		if len(half) <= leafSize {
			n.child[c] = leafRef(from[c], len(half))
			continue
		}
		n.child[c] = Ref(at[c])
		build := func() { used[c] = buildNode(sparse[at[c]:], half, from[c], depth+1) }
		if c == 0 && len(prims) >= forkSize {
			wg.Go(build)
		} else {
			build()
		}
	}
	wg.Wait()
	return 1 + used[0] + used[1]
}

// pack copies the subtree at sparse[0], whose inner references are relative to it, to the end of t.nodes depth first and returns its index there.
func (t *Tree) pack(sparse []node, at int) Ref {
	i := len(t.nodes)
	t.nodes = append(t.nodes, sparse[at])
	for c := range 2 {
		if r := sparse[at].child[c]; !r.Leaf() {
			t.nodes[i].child[c] = t.pack(sparse, at+int(r))
		}
	}
	return Ref(i)
}

func bounds(prims []prim) (lo, hi [3]float32) {
	inf := float32(math.Inf(1))
	lo, hi = [3]float32{inf, inf, inf}, [3]float32{-inf, -inf, -inf}
	for i := range prims {
		p := &prims[i]
		for k := range 3 {
			lo[k] = min(lo[k], p.lo[k])
			hi[k] = max(hi[k], p.hi[k])
		}
	}
	return lo, hi
}

// split orders prims into two non-empty halves and returns where the second starts: at the cheapest of the bins' borders by the surface area heuristic (MacDonald and Booth 1990, binned as in Wald 2007), or at the middle when every centroid coincides or the tree is already deep.
func split(prims []prim, depth int) int {
	inf := float32(math.Inf(1))
	lo, hi := [3]float32{inf, inf, inf}, [3]float32{-inf, -inf, -inf}
	for i := range prims {
		p := &prims[i]
		for k := range 3 {
			c := p.lo[k] + p.hi[k]
			lo[k] = min(lo[k], c)
			hi[k] = max(hi[k], c)
		}
	}
	axis := 0
	for k := 1; k < 3; k++ {
		if hi[k]-lo[k] > hi[axis]-lo[axis] {
			axis = k
		}
	}
	ext := hi[axis] - lo[axis]
	if !(ext > 0) || depth >= medianDepth {
		return len(prims) / 2
	}
	scale := float32(bins) / ext
	base := lo[axis]
	binOf := func(p *prim) int {
		return min(max(int((p.lo[axis]+p.hi[axis]-base)*scale), 0), bins-1)
	}
	var (
		count  [bins]int
		binLo  [bins][3]float32
		binHi  [bins][3]float32
		rightA [bins]float32
	)
	for b := range bins {
		binLo[b], binHi[b] = [3]float32{inf, inf, inf}, [3]float32{-inf, -inf, -inf}
	}
	for i := range prims {
		p := &prims[i]
		b := binOf(p)
		count[b]++
		l, h := &binLo[b], &binHi[b]
		for k := range 3 {
			l[k] = min(l[k], p.lo[k])
			h[k] = max(h[k], p.hi[k])
		}
	}
	accLo, accHi := [3]float32{inf, inf, inf}, [3]float32{-inf, -inf, -inf}
	grow := func(b int) {
		for k := range 3 {
			accLo[k] = min(accLo[k], binLo[b][k])
			accHi[k] = max(accHi[k], binHi[b][k])
		}
	}
	for b := bins - 1; b > 0; b-- {
		grow(b)
		rightA[b] = halfArea(accLo, accHi)
	}
	accLo, accHi = [3]float32{inf, inf, inf}, [3]float32{-inf, -inf, -inf}
	best, bestCost, left := -1, inf, 0
	for b := 1; b < bins; b++ {
		grow(b - 1)
		left += count[b-1]
		if left == 0 || left == len(prims) {
			continue
		}
		if cost := halfArea(accLo, accHi)*float32(left) + rightA[b]*float32(len(prims)-left); cost < bestCost {
			best, bestCost = b, cost
		}
	}
	if best < 0 {
		return len(prims) / 2
	}
	i, j := 0, len(prims)-1
	for {
		for i <= j && binOf(&prims[i]) < best {
			i++
		}
		for i <= j && binOf(&prims[j]) >= best {
			j--
		}
		if i >= j {
			return i
		}
		prims[i], prims[j] = prims[j], prims[i]
	}
}

func halfArea(lo, hi [3]float32) float32 {
	x, y, z := hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]
	if x < 0 {
		return 0
	}
	return x*y + y*z + z*x
}

// Empty reports whether the tree holds no triangle.
func (t *Tree) Empty() bool { return t == nil || len(t.ids) == 0 }

// Bounds are the corners of the box around every triangle.
func (t *Tree) Bounds() (lo, hi [3]float64) { return t.lo, t.hi }

// Root is the whole tree, for a caller that lays it out itself. The tree must not be empty.
func (t *Tree) Root() Ref { return t.root }

// Children returns the two parts below r, which is no leaf, and their boxes.
func (t *Tree) Children(r Ref) (c [2]Ref, lo, hi [2][3]float64) {
	n := &t.nodes[r]
	for i := range 2 {
		for k := range 3 {
			lo[i][k] = float64(n.box[i][0][k]) + t.centre[k]
			hi[i][k] = float64(n.box[i][1][k]) + t.centre[k]
		}
	}
	return n.child, lo, hi
}

// Triangles returns the ids of the triangles in the leaf r.
func (t *Tree) Triangles(r Ref) []int32 {
	from, to := r.span()
	return t.ids[from:to]
}

// Intersect returns where the ray o + t*d meets tri within [tMin, tMax], the barycentric coordinates of its second and third corners there, and whether it does. It takes hits up to 1e-7 outside the triangle, so a ray along a shared edge meets one of its two triangles, and clamps them to it.
func Intersect(o, d *[3]float64, tri *Tri, tMin, tMax float64) (t, u, v float64, ok bool) {
	const slop = 1e-7
	e1, e2 := &tri.E1, &tri.E2
	px := d[1]*e2[2] - d[2]*e2[1]
	py := d[2]*e2[0] - d[0]*e2[2]
	pz := d[0]*e2[1] - d[1]*e2[0]
	det := e1[0]*px + e1[1]*py + e1[2]*pz
	sx, sy, sz := o[0]-tri.V0[0], o[1]-tri.V0[1], o[2]-tri.V0[2]
	u = sx*px + sy*py + sz*pz
	if det < 0 {
		det, u = -det, -u
		sx, sy, sz = -sx, -sy, -sz
	}
	if det < 1e-12 || u < -slop*det || u > (1+slop)*det {
		return 0, 0, 0, false
	}
	qx := sy*e1[2] - sz*e1[1]
	qy := sz*e1[0] - sx*e1[2]
	qz := sx*e1[1] - sy*e1[0]
	v = d[0]*qx + d[1]*qy + d[2]*qz
	if v < -slop*det || u+v > (1+slop)*det {
		return 0, 0, 0, false
	}
	inv := 1 / det
	t = (e2[0]*qx + e2[1]*qy + e2[2]*qz) * inv
	if !(t >= tMin && t <= tMax) {
		return 0, 0, 0, false
	}
	u = min(max(u*inv, 0), 1)
	v = min(max(v*inv, 0), 1-u)
	return t, u, v, true
}

// ray is a ray as the box tests read it: relative to the tree's centre, with the inverse of its direction and, per axis, which corner of a box it meets first. An axis it runs parallel to gets a huge inverse, which bounds nothing between the slabs and misses beside them.
type ray struct {
	o, inv [3]float64
	sign   [3]uint8
}

func (t *Tree) ray(o, d *[3]float64) (r ray) {
	for k := range 3 {
		r.o[k] = o[k] - t.centre[k]
		if math.Abs(d[k]) < 1e-30 {
			r.inv[k] = 1e30
		} else {
			r.inv[k] = 1 / d[k]
		}
		if r.inv[k] < 0 {
			r.sign[k] = 1
		}
	}
	return r
}

// meet returns where r enters and leaves the box b.
func (r *ray) meet(b *[2][3]float32, tMin, tMax float64) (in, out float64) {
	sx, sy, sz := r.sign[0]&1, r.sign[1]&1, r.sign[2]&1
	in = max((float64(b[sx][0])-r.o[0])*r.inv[0], (float64(b[sy][1])-r.o[1])*r.inv[1], (float64(b[sz][2])-r.o[2])*r.inv[2], tMin)
	out = min((float64(b[sx^1][0])-r.o[0])*r.inv[0], (float64(b[sy^1][1])-r.o[1])*r.inv[1], (float64(b[sz^1][2])-r.o[2])*r.inv[2], tMax)
	return in, out
}

// Any reports whether the ray o + t*d meets any triangle within [tMin, tMax].
func (t *Tree) Any(o, d [3]float64, tMin, tMax float64) bool {
	if t.Empty() {
		return false
	}
	r := t.ray(&o, &d)
	var stack [stackSize]Ref
	sp, at := 0, t.root
	for {
		if at.Leaf() {
			from, to := at.span()
			for i := range t.tris[from:to] {
				if _, _, _, ok := Intersect(&o, &d, &t.tris[int(from)+i], tMin, tMax); ok {
					return true
				}
			}
		} else {
			n := &t.nodes[at]
			in0, out0 := r.meet(&n.box[0], tMin, tMax)
			in1, out1 := r.meet(&n.box[1], tMin, tMax)
			if in0 <= out0 {
				at = n.child[0]
				if in1 <= out1 {
					far := n.child[1]
					if in1 < in0 {
						at, far = far, at
					}
					stack[sp] = far
					sp++
				}
				continue
			}
			if in1 <= out1 {
				at = n.child[1]
				continue
			}
		}
		if sp == 0 {
			return false
		}
		sp--
		at = stack[sp]
	}
}

// Hit is where a ray meets a triangle: its id, the ray parameter and the barycentric coordinates of its second and third corners.
type Hit struct {
	ID      int
	T, U, V float64
}

// Closest returns the nearest triangle the ray o + t*d meets within [tMin, tMax], the one with the lowest id of those at the same distance. With facing set it leaves out the triangles whose unit normal has a dot product below -0.05 with it.
func (t *Tree) Closest(o, d [3]float64, tMin, tMax float64, facing *[3]float64) (Hit, bool) {
	return t.closest(o, d, tMin, tMax, facing, nil)
}

// ClosestOf is Closest among the triangles whose ids keep accepts.
func (t *Tree) ClosestOf(o, d [3]float64, tMin, tMax float64, keep func(id int) bool) (Hit, bool) {
	return t.closest(o, d, tMin, tMax, nil, keep)
}

func (t *Tree) closest(o, d [3]float64, tMin, tMax float64, facing *[3]float64, keep func(id int) bool) (Hit, bool) {
	best, found := Hit{T: tMax}, false
	if t.Empty() {
		return Hit{}, false
	}
	r := t.ray(&o, &d)
	var stack [stackSize]struct {
		in float64
		at Ref
	}
	sp, at := 0, t.root
	for {
		if at.Leaf() {
			from, to := at.span()
			for i := from; i < to; i++ {
				tri := &t.tris[i]
				dist, u, v, ok := Intersect(&o, &d, tri, tMin, best.T)
				if !ok {
					continue
				}
				id := int(t.ids[i])
				if found && dist == best.T && id > best.ID || keep != nil && !keep(id) {
					continue
				}
				if facing != nil {
					n := cross(tri.E1, tri.E2)
					if dot(n, *facing) < -0.05*math.Sqrt(dot(n, n)) {
						continue
					}
				}
				best, found = Hit{ID: id, T: dist, U: u, V: v}, true
			}
		} else {
			n := &t.nodes[at]
			in0, out0 := r.meet(&n.box[0], tMin, best.T)
			in1, out1 := r.meet(&n.box[1], tMin, best.T)
			if in0 <= out0 {
				at = n.child[0]
				if in1 <= out1 {
					far, in := n.child[1], in1
					if in1 < in0 {
						at, far, in = far, at, in0
					}
					stack[sp].in, stack[sp].at = in, far
					sp++
				}
				continue
			}
			if in1 <= out1 {
				at = n.child[1]
				continue
			}
		}
		for {
			if sp == 0 {
				if !found {
					return Hit{}, false
				}
				return best, true
			}
			sp--
			if stack[sp].in <= best.T {
				at = stack[sp].at
				break
			}
		}
	}
}

// Each calls fn with the id and distance of every triangle the ray o + t*d meets within [tMin, tMax], in an order that depends only on the triangles.
func (t *Tree) Each(o, d [3]float64, tMin, tMax float64, fn func(id int, dist float64)) {
	if t.Empty() {
		return
	}
	r := t.ray(&o, &d)
	var stack [stackSize]Ref
	sp, at := 0, t.root
	for {
		if at.Leaf() {
			from, to := at.span()
			for i := from; i < to; i++ {
				if dist, _, _, ok := Intersect(&o, &d, &t.tris[i], tMin, tMax); ok {
					fn(int(t.ids[i]), dist)
				}
			}
		} else {
			n := &t.nodes[at]
			if in, out := r.meet(&n.box[1], tMin, tMax); in <= out {
				stack[sp] = n.child[1]
				sp++
			}
			if in, out := r.meet(&n.box[0], tMin, tMax); in <= out {
				stack[sp] = n.child[0]
				sp++
			}
		}
		if sp == 0 {
			return
		}
		sp--
		at = stack[sp]
	}
}

// Nearest walks the triangles nearest p first: visit gets a triangle's id and returns the squared distance past which the walk may leave triangles out, which starts infinite.
func (t *Tree) Nearest(p [3]float64, visit func(id int) float64) {
	if t.Empty() {
		return
	}
	q := sub(p, t.centre)
	best := math.Inf(1)
	var stack [stackSize]struct {
		d2 float64
		at Ref
	}
	sp, at := 0, t.root
	for {
		if at.Leaf() {
			from, to := at.span()
			for _, id := range t.ids[from:to] {
				best = visit(int(id))
			}
		} else {
			n := &t.nodes[at]
			near, far := n.child[0], n.child[1]
			dn, df := boxDist2(&n.box[0], &q), boxDist2(&n.box[1], &q)
			if df < dn {
				near, far, dn, df = far, near, df, dn
			}
			if df <= best {
				stack[sp].d2, stack[sp].at = df, far
				sp++
			}
			if dn <= best {
				at = near
				continue
			}
		}
		for {
			if sp == 0 {
				return
			}
			sp--
			if stack[sp].d2 <= best {
				at = stack[sp].at
				break
			}
		}
	}
}

func boxDist2(b *[2][3]float32, p *[3]float64) float64 {
	d2 := 0.0
	for k := range 3 {
		d := max(float64(b[0][k])-p[k], p[k]-float64(b[1][k]), 0)
		d2 += d * d
	}
	return d2
}

// parallel splits [0, n) into chunks and runs fn on each on a goroutine of its own, a short range on the caller's.
func parallel(n int, fn func(from, to int)) {
	if n < forkSize {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	for from := 0; from < n; from += forkSize {
		wg.Go(func() { fn(from, min(from+forkSize, n)) })
	}
	wg.Wait()
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
