package autorig

import (
	"cmp"
	"maps"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// grid is a voxelisation of a mesh in the canonical frame. Voxel (i, j, k) spans [org + (i, j, k)h, org + (i+1, j+1, k+1)h), with x along i, y (up) along j and z (front) along k; index j*nx*nz + k*nx + i keeps each horizontal layer contiguous.
type grid struct {
	nx, ny, nz int
	h          float64
	org        [3]float64
	// surf marks the voxels a triangle overlaps; solid adds every voxel the outside cannot reach without crossing surf.
	surf, solid []bool
}

func (g *grid) idx(i, j, k int) int { return (j*g.nz+k)*g.nx + i }

func (g *grid) coords(v int) (i, j, k int) {
	i = v % g.nx
	r := v / g.nx
	return i, r / g.nz, r % g.nz
}

// center is the canonical-frame position of voxel v's centre.
func (g *grid) center(v int) [3]float64 {
	i, j, k := g.coords(v)
	return [3]float64{g.org[0] + float64(float64(i)+0.5)*g.h, g.org[1] + float64(float64(j)+0.5)*g.h, g.org[2] + float64(float64(k)+0.5)*g.h}
}

// cell returns the voxel holding p, clamped to the grid.
func (g *grid) cell(p [3]float64) (int, int, int) {
	c := func(x, o float64, n int) int {
		return min(max(int(math.Floor((x-o)/g.h)), 0), n-1)
	}
	return c(p[0], g.org[0], g.nx), c(p[1], g.org[1], g.ny), c(p[2], g.org[2], g.nz)
}

// maxVoxels bounds the grid, so a mesh far wider than it is tall coarsens the voxels rather than exhausting memory.
const maxVoxels = 24 << 20

// newGrid voxelises m with about res voxels along its height (Y), padded by two voxels on every side, and fills its inside: every voxel the outside cannot reach without crossing the surface. When that encloses too little, the surface has a hole the outside leaks through, and open reports that the inside was taken instead as every voxel the surface hides from at least four of the six axis directions, which a hole only uncovers along the few directions that look through it.
func newGrid(m Mesh, res int) (g *grid, open bool) { return newGridAlong(m, res, false) }

// newGridAlong is newGrid with about res voxels along the mesh's longest extent instead of its height when longest is set.
func newGridAlong(m Mesh, res int, longest bool) (g *grid, open bool) {
	lo, hi := bounds(m)
	height := hi[1] - lo[1]
	if longest {
		height = math.Max(height, math.Max(hi[0]-lo[0], hi[2]-lo[2]))
	}
	g = &grid{h: height / float64(res)}
	if !(g.h > 0) {
		g.h = math.Max(math.Max(hi[0]-lo[0], hi[2]-lo[2]), 1e-3) / float64(res)
	}
	for {
		for a := range 3 {
			g.org[a] = lo[a] - 2*g.h
		}
		g.nx = int(math.Ceil((hi[0]-lo[0])/g.h)) + 5
		g.ny = int(math.Ceil((hi[1]-lo[1])/g.h)) + 5
		g.nz = int(math.Ceil((hi[2]-lo[2])/g.h)) + 5
		if g.nx*g.ny*g.nz <= maxVoxels {
			break
		}
		g.h *= 1.25
	}
	g.surf = make([]bool, g.nx*g.ny*g.nz)
	g.rasterize(m)
	g.solid = g.fillInside(g.surf)
	inside, shell := 0, 0
	for v, s := range g.solid {
		switch {
		case g.surf[v]:
			shell++
		case s:
			inside++
		}
	}
	// A closed body a few voxels thick holds more inside voxels than a quarter of its shell.
	open = 4*inside < shell
	if open {
		g.solid = g.hidden()
	}
	g.bridgeGaps()
	return g, open
}

// bridgeGap is the widest gap, in voxels, that bridgeGaps closes between two parts of the solid: 1.25% of the height at DefaultResolution, 2.2 cm on a 1.77 m figure.
const bridgeGap = 2

// bridgeGaps joins the parts of the solid that a gap of at most bridgeGap empty voxels parts, nearest pairs first, each with a run of face-adjacent voxels from one part's voxel nearest the other to the other's nearest it. A lay figure's segments stand a few millimetres off the ball joints between them, and a figure in parts is fitted and weighted as one body only through the solid: unjoined, the fit took the largest segment for the whole body and left the rest to straight-line weights. Parts farther apart, such as a hat floating above a head or a prop in a hand's grip, stay apart.
func (g *grid) bridgeGaps() {
	lab, sizes := g.components(g.solid)
	if len(sizes) <= 2 {
		return
	}
	// Grow every part into the empty voxels around it, bridgeGap steps deep: own is the part each reached voxel is nearest, src the solid voxel it grew from and depth its step.
	n := len(g.solid)
	own := make([]int32, n)
	src := make([]int32, n)
	depth := make([]int8, n)
	var front []int32
	for v, on := range g.solid {
		if on {
			own[v], src[v] = lab[v], int32(v)
			front = append(front, int32(v))
		}
	}
	for d := int8(1); d <= bridgeGap; d++ {
		var next []int32
		for _, v := range front {
			g.neighbours26(int(v), func(u int, _ float64) {
				if own[u] == 0 {
					own[u], src[u], depth[u] = own[v], src[v], d
					next = append(next, int32(u))
				}
			})
		}
		front = next
	}
	// A pair of parts meets where voxels of each touch; the gap between them there is the sum of their depths.
	type meet struct {
		gap  int8
		a, b int32
	}
	best := map[[2]int32]meet{}
	for v := range n {
		if own[v] == 0 || depth[v] == 0 {
			continue
		}
		g.neighbours26(v, func(u int, _ float64) {
			if own[u] == 0 || own[u] == own[v] {
				return
			}
			gap := depth[v] + depth[u]
			if gap > bridgeGap {
				return
			}
			key := [2]int32{min(own[v], own[u]), max(own[v], own[u])}
			m := meet{gap, src[v], src[u]}
			if own[v] > own[u] {
				m.a, m.b = m.b, m.a
			}
			if old, ok := best[key]; !ok || m.gap < old.gap || m.gap == old.gap && (m.a < old.a || m.a == old.a && m.b < old.b) {
				best[key] = m
			}
		})
	}
	keys := slices.SortedFunc(maps.Keys(best), func(x, y [2]int32) int {
		if c := cmp.Compare(best[x].gap, best[y].gap); c != 0 {
			return c
		}
		if c := cmp.Compare(x[0], y[0]); c != 0 {
			return c
		}
		return cmp.Compare(x[1], y[1])
	})
	parts := newUnionFind(len(sizes))
	for _, k := range keys {
		if parts.find(k[0]) == parts.find(k[1]) {
			continue
		}
		parts.join(k[0], k[1])
		m := best[k]
		g.fillRun(int(m.a), int(m.b))
	}
}

// fillRun sets solid every voxel of a run from voxel a to voxel b that steps along one axis at a time, so each layer's voxels lie over the layer's below and a fit that follows the body up layer by layer crosses it.
func (g *grid) fillRun(a, b int) {
	i, j, k := g.coords(a)
	bi, bj, bk := g.coords(b)
	g.solid[a] = true
	for i != bi || j != bj || k != bk {
		// Step along the axis with the most left to go.
		di, dj, dk := bi-i, bj-j, bk-k
		switch {
		case abs(dj) >= abs(di) && abs(dj) >= abs(dk):
			j += sgn(dj)
		case abs(di) >= abs(dk):
			i += sgn(di)
		default:
			k += sgn(dk)
		}
		g.solid[g.idx(i, j, k)] = true
	}
}

func sgn(x int) int {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

// hidden returns the surface voxels and every voxel the surface hides from at least four of the six axis directions: the run of voxels from a grid edge to the first surface voxel along a line is seen from that direction.
func (g *grid) hidden() []bool {
	seen := make([]uint8, len(g.surf))
	look := func(lines, length int, at func(line, q int) int) {
		for line := range lines {
			for q := 0; q < length && !g.surf[at(line, q)]; q++ {
				seen[at(line, q)]++
			}
			for q := length - 1; q >= 0 && !g.surf[at(line, q)]; q-- {
				seen[at(line, q)]++
			}
		}
	}
	look(g.ny*g.nz, g.nx, func(line, q int) int { return line*g.nx + q })
	look(g.ny*g.nx, g.nz, func(line, q int) int { j, i := line/g.nx, line%g.nx; return g.idx(i, j, q) })
	look(g.nz*g.nx, g.ny, func(line, q int) int { k, i := line/g.nx, line%g.nx; return g.idx(i, q, k) })
	out := make([]bool, len(g.surf))
	for v, n := range seen {
		out[v] = g.surf[v] || n <= 2
	}
	return out
}

func bounds(m Mesh) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.Positions {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	return lo, hi
}

// rasterize marks every voxel a triangle of m overlaps, by the separating axis test.
func (g *grid) rasterize(m Mesh) { g.mark(m, m.Triangles, g.surf) }

// mark sets every voxel of out that one of tris, triangles of m, overlaps, by the separating axis test.
func (g *grid) mark(m Mesh, tris [][3]int32, out []bool) {
	hs := g.h * (0.5 + 1e-9)
	for _, t := range tris {
		a, b, c := m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]]
		var lo, hi [3]int
		for ax := range 3 {
			mn := math.Min(a[ax], math.Min(b[ax], c[ax]))
			mx := math.Max(a[ax], math.Max(b[ax], c[ax]))
			n := [3]int{g.nx, g.ny, g.nz}[ax]
			lo[ax] = min(max(int(math.Floor((mn-g.org[ax])/g.h)), 0), n-1)
			hi[ax] = min(max(int(math.Floor((mx-g.org[ax])/g.h)), 0), n-1)
		}
		for j := lo[1]; j <= hi[1]; j++ {
			for k := lo[2]; k <= hi[2]; k++ {
				for i := lo[0]; i <= hi[0]; i++ {
					v := g.idx(i, j, k)
					if out[v] {
						continue
					}
					if triBoxOverlap(g.center(v), hs, a, b, c) {
						out[v] = true
					}
				}
			}
		}
	}
}

// fillInside returns the voxels the outside cannot reach through 6-connected voxels not in wall, starting from the padding corner.
func (g *grid) fillInside(wall []bool) []bool {
	n := len(wall)
	out := make([]bool, n)
	queue := []int32{0}
	out[0] = true
	for len(queue) > 0 {
		v := int(queue[len(queue)-1])
		queue = queue[:len(queue)-1]
		i, j, k := g.coords(v)
		for _, d := range [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
			a, b, c := i+d[0], j+d[1], k+d[2]
			if a < 0 || b < 0 || c < 0 || a >= g.nx || b >= g.ny || c >= g.nz {
				continue
			}
			u := g.idx(a, b, c)
			if out[u] || wall[u] {
				continue
			}
			out[u] = true
			queue = append(queue, int32(u))
		}
	}
	for v := range out {
		out[v] = !out[v]
	}
	return out
}

// steps26 are the 26 neighbour offsets and their lengths in voxels.
var steps26 = func() (s [26]struct {
	d   [3]int
	len float64
}) {
	n := 0
	for dj := -1; dj <= 1; dj++ {
		for dk := -1; dk <= 1; dk++ {
			for di := -1; di <= 1; di++ {
				if di == 0 && dj == 0 && dk == 0 {
					continue
				}
				s[n].d = [3]int{di, dj, dk}
				s[n].len = math.Sqrt(float64(di*di + dj*dj + dk*dk))
				n++
			}
		}
	}
	return s
}()

// offsets26 are steps26 as offsets of a voxel's index, for a voxel inner says has every neighbour.
func (g *grid) offsets26() (o [26]int) {
	for n, s := range steps26 {
		o[n] = g.idx(s.d[0], s.d[1], s.d[2])
	}
	return o
}

// inner reports whether all 26 neighbours of voxel (i, j, k) are in the grid, and holds whether the one step d away is.
func (g *grid) inner(i, j, k int) bool {
	return i > 0 && j > 0 && k > 0 && i < g.nx-1 && j < g.ny-1 && k < g.nz-1
}

func (g *grid) holds(i, j, k int, d [3]int) bool {
	a, b, c := i+d[0], j+d[1], k+d[2]
	return a >= 0 && b >= 0 && c >= 0 && a < g.nx && b < g.ny && c < g.nz
}

// neighbours26 calls f with each in-grid 26-neighbour of v and the step's length in voxels.
func (g *grid) neighbours26(v int, f func(u int, l float64)) {
	i, j, k := g.coords(v)
	for _, s := range steps26 {
		a, b, c := i+s.d[0], j+s.d[1], k+s.d[2]
		if a < 0 || b < 0 || c < 0 || a >= g.nx || b >= g.ny || c >= g.nz {
			continue
		}
		f(g.idx(a, b, c), s.len)
	}
}

// components labels the 26-connected components of set from 1 and returns the labels and each component's voxel count (index 0 unused).
func (g *grid) components(set []bool) ([]int32, []int) {
	lab := make([]int32, len(set))
	sizes := []int{0}
	var stack []int32
	off := g.offsets26()
	for v, on := range set {
		if !on || lab[v] != 0 {
			continue
		}
		id := int32(len(sizes))
		sizes = append(sizes, 0)
		lab[v] = id
		stack = append(stack[:0], int32(v))
		for len(stack) > 0 {
			u := int(stack[len(stack)-1])
			stack = stack[:len(stack)-1]
			sizes[id]++
			i, j, k := g.coords(u)
			inner := g.inner(i, j, k)
			for n, o := range off {
				if !inner && !g.holds(i, j, k, steps26[n].d) {
					continue
				}
				if w := u + o; set[w] && lab[w] == 0 {
					lab[w] = id
					stack = append(stack, int32(w))
				}
			}
		}
	}
	return lab, sizes
}

// distanceTransform returns, for every voxel of set, the Euclidean distance in voxels from its centre to the nearest voxel centre outside set (Felzenszwalb and Huttenlocher's separable transform), and 0 outside set.
func (g *grid) distanceTransform(set []bool) []float64 { return g.transform(set, false) }

// planeDistance is distanceTransform within each horizontal layer: every voxel's distance to the nearest voxel of its own layer outside set.
func (g *grid) planeDistance(set []bool) []float64 { return g.transform(set, true) }

func (g *grid) transform(set []bool, planes bool) []float64 {
	d := make([]float64, len(set))
	layer := g.nx * g.nz
	// Each layer is done along x and z by one worker, and then each slice across the layers along y.
	g.each(g.ny, func(e *envelope, j int) {
		for k := range g.nz {
			at := j*layer + k*g.nx
			edtRow(set[at:at+g.nx], d[at:at+g.nx])
		}
		e.columns(d[j*layer:], g.nx, g.nx, g.nz)
	})
	if !planes {
		g.each(g.nz, func(e *envelope, k int) { e.columns(d[k*g.nx:], g.nx, layer, g.ny) })
	}
	g.each(g.ny, func(_ *envelope, j int) {
		row := d[j*layer : (j+1)*layer]
		for v := range row {
			row[v] = math.Sqrt(row[v])
		}
	})
	return d
}

// each runs work for every i below n on every core, each worker with an envelope of its own.
func (g *grid) each(n int, work func(e *envelope, i int)) {
	var wg sync.WaitGroup
	var next atomic.Int64
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			long := max(g.ny, g.nz)
			e := &envelope{p: make([]int, long), h: make([]float64, long), g: make([]float64, long), z: make([]float64, long), lines: make([]float64, g.nx*long)}
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				work(e, i)
			}
		})
	}
	wg.Wait()
}

// edtFar is the squared distance of a voxel no voxel outside the set is known for yet.
const edtFar = 1e20

// edtRow sets d, along one row of the grid, to the squared distance of each voxel of set to the nearest voxel of the row outside it, edtFar when the row has none, and to 0 outside set.
func edtRow(set []bool, d []float64) {
	last := -1
	for q, on := range set {
		switch {
		case !on:
			last = q
			d[q] = 0
		case last < 0:
			d[q] = edtFar
		default:
			d[q] = float64((q - last) * (q - last))
		}
	}
	last = -1
	for q := len(set) - 1; q >= 0; q-- {
		if !set[q] {
			last = q
		} else if last >= 0 {
			d[q] = min(d[q], float64((last-q)*(last-q)))
		}
	}
}

// envelope holds the lower envelope of the parabolas (q - p)² + h of a line's voxels p: their places, their heights, h + p², and where each takes over from the one before it; lines is scratch space for the lines of a slice.
type envelope struct {
	p       []int
	h, g, z []float64
	lines   []float64
}

// columns transforms the n lines that start at the first n values of d, each of length values stride apart, side by side through a copy that holds each in one piece.
func (e *envelope) columns(d []float64, n, stride, length int) {
	for q := range length {
		for i, v := range d[q*stride:][:n] {
			e.lines[i*length+q] = v
		}
	}
	for i := range n {
		e.line(e.lines[i*length:][:length])
	}
	for q := range length {
		row := d[q*stride:][:n]
		for i := range row {
			row[i] = e.lines[i*length+q]
		}
	}
}

// line is the one-dimensional squared distance transform of f in place. A voxel of 0 keeps it, and none beyond it can be the nearest of the voxels before it, so each run between two of them is worked out alone. Every value is an integer or edtFar, so the result does not depend on rounding.
func (e *envelope) line(f []float64) {
	for q := 0; q < len(f); q++ {
		if f[q] == 0 {
			continue
		}
		from := q
		for q < len(f) && f[q] != 0 {
			q++
		}
		e.run(f, from, q)
	}
}

// run transforms the run of f from from up to to, which a 0 or the line's end bounds on either side.
func (e *envelope) run(f []float64, from, to int) {
	k := -1
	for p := max(from-1, 0); p < min(to+1, len(f)); p++ {
		h := f[p]
		if h >= edtFar {
			continue
		}
		g, s := h+float64(p*p), math.Inf(-1)
		for k >= 0 {
			if s = (g - e.g[k]) / float64(2*(p-e.p[k])); s > e.z[k] {
				break
			}
			k--
		}
		if k < 0 {
			s = math.Inf(-1)
		}
		k++
		e.p[k], e.h[k], e.g[k], e.z[k] = p, h, g, s
	}
	if k < 0 {
		return
	}
	last := k
	k = 0
	for q := from; q < to; q++ {
		for k < last && e.z[k+1] < float64(q) {
			k++
		}
		p := e.p[k]
		f[q] = float64((q-p)*(q-p)) + e.h[k]
	}
}

// triBoxOverlap reports whether triangle abc overlaps the axis-aligned cube centred at c0 with half-size hs (Akenine-Möller's separating axis test). Products are rounded on their own so the result does not depend on whether the compiler fuses multiply-adds.
func triBoxOverlap(c0 [3]float64, hs float64, a, b, c [3]float64) bool {
	v0, v1, v2 := sub(a, c0), sub(b, c0), sub(c, c0)
	for ax := range 3 {
		if math.Min(v0[ax], math.Min(v1[ax], v2[ax])) > hs || math.Max(v0[ax], math.Max(v1[ax], v2[ax])) < -hs {
			return false
		}
	}
	e := [3][3]float64{sub(v1, v0), sub(v2, v1), sub(v0, v2)}
	for _, ed := range e {
		for _, axis := range [3][3]float64{{0, -ed[2], ed[1]}, {ed[2], 0, -ed[0]}, {-ed[1], ed[0], 0}} {
			if separated(axis, v0, v1, v2, hs) {
				return false
			}
		}
	}
	return !separated(cross(e[0], e[1]), v0, v1, v2, hs)
}

// separated reports whether axis separates the triangle v0v1v2 from the cube of half-size hs at the origin.
func separated(axis, v0, v1, v2 [3]float64, hs float64) bool {
	p0, p1, p2 := dot(axis, v0), dot(axis, v1), dot(axis, v2)
	r := float64(hs * (math.Abs(axis[0]) + math.Abs(axis[1]) + math.Abs(axis[2])))
	return math.Min(p0, math.Min(p1, p2)) > r || math.Max(p0, math.Max(p1, p2)) < -r
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{float64(a[0] * s), float64(a[1] * s), float64(a[2] * s)}
}
func dot(a, b [3]float64) float64 {
	return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2])
}
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}
func length(a [3]float64) float64                { return math.Sqrt(dot(a, a)) }
func lerp(a, b [3]float64, t float64) [3]float64 { return add(a, scale(sub(b, a), t)) }

// segmentDist is the distance from p to the segment ab.
func segmentDist(p, a, b [3]float64) float64 {
	ab, ap := sub(b, a), sub(p, a)
	t := 0.0
	if l2 := dot(ab, ab); l2 > 1e-24 {
		t = math.Min(math.Max(dot(ap, ab)/l2, 0), 1)
	}
	return length(sub(ap, scale(ab, t)))
}

// opening returns set opened by a ball of radius r voxels: every voxel of set within r of a voxel at least r deep in it (depth dt), which keeps the thick parts of set whole and drops the parts thinner than the ball.
func (g *grid) opening(set []bool, dt []float64, r float64) []bool {
	notSeed := make([]bool, len(set))
	for v, on := range set {
		notSeed[v] = !on || dt[v] < r
	}
	d := g.distanceTransform(notSeed)
	out := make([]bool, len(set))
	for v, on := range set {
		out[v] = on && (!notSeed[v] || d[v] <= r)
	}
	return out
}
