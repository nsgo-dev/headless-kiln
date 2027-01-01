// Package hairguide makes a character's long hair move: it finds the hair of a rigged figure whose locks are solids of their own or whose parts are named, lays guides down it that become chains of joints, and simulates the guides as strands that keep their length and stay out of the body.
package hairguide

import (
	"math"
	"slices"
)

// Mesh is a figure's mesh at rest, standing along +Y and facing +Z, in metres.
type Mesh struct {
	Pos  []Vec
	Tris [][3]int32
	// Named marks the vertices of the parts called hair, nil when the model names none: then only those are hair.
	Named []bool
}

// Skull is where the head is: the joint it turns about, its top, the height of the hips and of the soles.
type Skull struct {
	Pivot             Vec
	Top, Hips, Ground float64
}

func (s Skull) length() float64 { return max(s.Top-s.Pivot[1], 1e-3) }

// scale is the figure's size beside the 1.6 m one the lengths here are set for.
func (s Skull) scale() float64 { return max(s.Top-s.Ground, 1e-3) / 1.6 }

// Hair is the hair of a mesh that hangs off the head.
type Hair struct {
	// Verts are the vertices of the locks that hang below the head's joint, in rising order.
	Verts []int32
	// Long is whether the hair reaches the shoulders, where it has to move for the figure to look alive.
	Long bool
	// down is how far each vertex of Verts lies down its lock from where the lock leaves the skull, 0 on the skull itself.
	down []float64
}

const (
	// weld is how far apart, on a 1.6 m figure, vertices still count as one.
	weld = 2e-5
	// hang is how far under the head's joint a lock must reach to hang, and longHang how far for the hair to be long, in lengths of the head.
	hang     = 0.15
	longHang = 0.2
	// rootUp is how far up the head the hair lies still on the skull, in lengths of the head over its joint.
	rootUp = 0.35
	// throat is the angle either side of the front within which nothing named otherwise that reaches round the neck is hair but a collar, a hood or the neck itself.
	throat = math.Pi / 9
)

// Find finds the hair of m that hangs off the head, nil when there is none it can tell from the rest. Parts named hair are hair; without any, each solid of the mesh is hair that starts on the upper head, lies on it there and hangs beside or behind the neck down to the hips at most. A hood, a helmet, a beard, a scarf or a sword on the back is none of that, and neither is hair moulded in one piece with the body.
func Find(m Mesh, sk Skull) *Hair {
	w := weldMesh(m, weld*sk.scale())
	hl, r, at := sk.length(), sk.length()/2, sk.Pivot
	shells := make([][]int32, w.shells)
	for v, c := range w.shell {
		shells[c] = append(shells[c], int32(v))
	}
	hair := make([]bool, len(shells))
	type span struct{ top, low float64 }
	spans := make([]span, len(shells))
	any := false
	for c, vs := range shells {
		s := span{math.Inf(-1), math.Inf(1)}
		named := 0
		for _, v := range vs {
			s.top, s.low = max(s.top, m.Pos[v][1]), min(s.low, m.Pos[v][1])
			if m.Named != nil && m.Named[v] {
				named++
			}
		}
		spans[c] = s
		if len(vs) < 4 || s.low > at[1]-hang*hl || s.top < at[1]+0.1*hl {
			continue
		}
		if m.Named != nil {
			hair[c] = 2*named > len(vs) && !facial(m, vs, sk, s.top, s.low)
		} else {
			hair[c] = s.low > sk.Hips-0.03*sk.scale() && loose(m, vs, sk, s.top, s.low)
		}
		any = any || hair[c]
	}
	if !any {
		return nil
	}
	// The head under the hair: what of the mesh above the joint hangs nowhere.
	head := newNear(0.25 * r)
	lo, hi := math.Inf(1), math.Inf(-1)
	for v, p := range m.Pos {
		if !hair[w.shell[v]] && p[1] > at[1] && math.Hypot(p[0]-at[0], p[2]-at[2]) < 2*r {
			head.add(p)
			lo, hi = min(lo, p[2]), max(hi, p[2])
		}
	}
	centre := Vec{at[0], at[1] + r, at[2]}
	if lo < hi {
		centre[2] = (lo + hi) / 2
	}
	if m.Named == nil {
		// A staff held beside the head or a sword behind it starts as high as hair does but nowhere near it.
		for c, vs := range shells {
			if !hair[c] {
				continue
			}
			near := math.Inf(1)
			for _, v := range vs {
				if m.Pos[v][1] > spans[c].top-0.25*(spans[c].top-spans[c].low) {
					near = min(near, head.dist(m.Pos[v]))
				}
			}
			hair[c] = near < 0.2*r
		}
	}
	h := &Hair{}
	low := 0
	for v, c := range w.shell {
		if hair[c] {
			h.Verts = append(h.Verts, int32(v))
			if m.Pos[v][1] < at[1]-longHang*hl {
				low++
			}
		}
	}
	if len(h.Verts) < 12 {
		return nil
	}
	h.Long = low >= 12 && 40*low >= len(h.Verts)
	// The roots lie on the skull; the way down a lock is measured from them along its surface.
	rooted := make([]bool, len(shells))
	var roots []int32
	up := at[1] + rootUp*hl
	for _, v := range h.Verts {
		p := m.Pos[v]
		if p[1] > up && (p.sub(centre).len() < 1.45*r || head.dist(p) < 0.25*r) {
			roots = append(roots, v)
			rooted[w.shell[v]] = true
		}
	}
	for c, vs := range shells {
		if !hair[c] || rooted[c] {
			continue
		}
		for _, v := range vs {
			if m.Pos[v][1] > spans[c].top-0.08*(spans[c].top-spans[c].low) {
				roots = append(roots, v)
			}
		}
	}
	h.down = w.along(m, roots, h.Verts)
	return h
}

// loose reports whether the solid vs, from low up to top, hangs off the head as a lock of hair does.
func loose(m Mesh, vs []int32, sk Skull, top, low float64) bool {
	hl, at := sk.length(), sk.Pivot
	for _, v := range vs {
		p := m.Pos[v]
		if math.Abs(p[1]-(at[1]-0.15*hl)) < 0.1*hl && math.Abs(math.Atan2(p[0]-at[0], p[2]-at[2])) < throat {
			return false
		}
	}
	x, z := upper(m, vs, at, top, low)
	return math.Hypot(x, z) <= 0.8*hl && !facial(m, vs, sk, top, low)
}

// facial reports whether the solid vs hangs from the lower face, as a beard, its whiskers or a mask does.
func facial(m Mesh, vs []int32, sk Skull, top, low float64) bool {
	x, z := upper(m, vs, sk.Pivot, top, low)
	return top <= sk.Pivot[1]+0.5*sk.length() && math.Abs(math.Atan2(x, z)) <= math.Pi/2
}

// upper is where the top end of the solid vs is, to the left and to the front of at.
func upper(m Mesh, vs []int32, at Vec, top, low float64) (x, z float64) {
	n := 0.0
	for _, v := range vs {
		if p := m.Pos[v]; p[1] >= top-0.15*(top-low) {
			x, z, n = x+p[0], z+p[2], n+1
		}
	}
	return x/n - at[0], z/n - at[2]
}

// welded is a mesh's solids, with vertices in one place taken for one.
type welded struct {
	// of is each vertex's welded one, shell each vertex's solid; next, to and far are the welded vertices' neighbours and how far away they are, next[v] up to next[v+1] being v's.
	of, shell []int32
	shells    int
	next      []int32
	to        []int32
	far       []float64
}

func weldMesh(m Mesh, eps float64) *welded {
	w := &welded{of: make([]int32, len(m.Pos)), shell: make([]int32, len(m.Pos))}
	ids := make(map[[3]int64]int32, len(m.Pos))
	for v, p := range m.Pos {
		k := [3]int64{int64(math.Round(p[0] / eps)), int64(math.Round(p[1] / eps)), int64(math.Round(p[2] / eps))}
		id, ok := ids[k]
		if !ok {
			id = int32(len(ids))
			ids[k] = id
		}
		w.of[v] = id
	}
	n := len(ids)
	root := make([]int32, n)
	for i := range root {
		root[i] = int32(i)
	}
	find := func(a int32) int32 {
		for root[a] != a {
			root[a] = root[root[a]]
			a = root[a]
		}
		return a
	}
	count := make([]int32, n+1)
	edges := func(fn func(a, b int32, d float64)) {
		for _, t := range m.Tris {
			for e := range 3 {
				a, b := t[e], t[(e+1)%3]
				if i, j := w.of[a], w.of[b]; i != j {
					fn(i, j, m.Pos[a].sub(m.Pos[b]).len())
				}
			}
		}
	}
	edges(func(a, b int32, _ float64) {
		count[a+1]++
		count[b+1]++
		if a, b = find(a), find(b); a != b {
			root[max(a, b)] = min(a, b)
		}
	})
	for i := range n {
		count[i+1] += count[i]
	}
	w.next = slices.Clone(count)
	w.to, w.far = make([]int32, count[n]), make([]float64, count[n])
	edges(func(a, b int32, d float64) {
		w.to[count[a]], w.far[count[a]] = b, d
		count[a]++
		w.to[count[b]], w.far[count[b]] = a, d
		count[b]++
	})
	number := make(map[int32]int32)
	for v, id := range w.of {
		r := find(id)
		c, ok := number[r]
		if !ok {
			c = int32(len(number))
			number[r] = c
		}
		w.shell[v] = c
	}
	w.shells = len(number)
	return w
}

// along returns how far each of verts lies from the nearest of roots along the mesh's edges, 0 where no way leads there.
func (w *welded) along(m Mesh, roots, verts []int32) []float64 {
	dist := make([]float64, len(w.next)-1)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	type item struct {
		d float64
		v int32
	}
	var heap []item
	less := func(a, b item) bool { return a.d < b.d || a.d == b.d && a.v < b.v }
	push := func(x item) {
		heap = append(heap, x)
		for i := len(heap) - 1; i > 0; {
			p := (i - 1) / 2
			if !less(heap[i], heap[p]) {
				break
			}
			heap[i], heap[p] = heap[p], heap[i]
			i = p
		}
	}
	for _, v := range roots {
		if id := w.of[v]; dist[id] > 0 {
			dist[id] = 0
			push(item{0, id})
		}
	}
	for len(heap) > 0 {
		x := heap[0]
		last := len(heap) - 1
		heap[0] = heap[last]
		heap = heap[:last]
		for i := 0; ; {
			c := 2*i + 1
			if c >= last {
				break
			}
			if c+1 < last && less(heap[c+1], heap[c]) {
				c++
			}
			if !less(heap[c], heap[i]) {
				break
			}
			heap[i], heap[c] = heap[c], heap[i]
			i = c
		}
		if x.d > dist[x.v] {
			continue
		}
		for k := w.next[x.v]; k < w.next[x.v+1]; k++ {
			if d := x.d + w.far[k]; d < dist[w.to[k]] {
				dist[w.to[k]] = d
				push(item{d, w.to[k]})
			}
		}
	}
	out := make([]float64, len(verts))
	for i, v := range verts {
		if d := dist[w.of[v]]; !math.IsInf(d, 1) {
			out[i] = d
		}
	}
	return out
}

// near finds the nearest of a set of points within a reach.
type near struct {
	reach float64
	cells map[[3]int32][]Vec
}

func newNear(reach float64) *near { return &near{reach, map[[3]int32][]Vec{}} }

func (n *near) cell(p Vec) [3]int32 {
	return [3]int32{int32(math.Floor(p[0] / n.reach)), int32(math.Floor(p[1] / n.reach)), int32(math.Floor(p[2] / n.reach))}
}

func (n *near) add(p Vec) {
	c := n.cell(p)
	n.cells[c] = append(n.cells[c], p)
}

// dist is how far p is from the nearest point, or +Inf past the reach.
func (n *near) dist(p Vec) float64 {
	c := n.cell(p)
	best := float64(n.reach * n.reach)
	found := false
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				for _, q := range n.cells[[3]int32{c[0] + dx, c[1] + dy, c[2] + dz}] {
					d := q.sub(p)
					if l := d.dot(d); l <= best {
						best, found = l, true
					}
				}
			}
		}
	}
	if !found {
		return math.Inf(1)
	}
	return math.Sqrt(best)
}
