package spritestack

import (
	"cmp"
	"container/heap"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// triangle is a world-space triangle of a part with its vertices' linear colours (material base colour times vertex colour) and, with a base colour texture, its UVs.
type triangle struct {
	v    [3][3]float64
	col  [3][3]float64
	uv   [3][2]float64
	tex  image.Image
	part int32
}

// extractTriangles returns the visible triangles of the drawables sel accepts (all when nil), numbering each drawable's parts in order, with the number of parts and the triangles' bounds.
func extractTriangles(b *scenemodel.Built, sel func(*scenemodel.Drawable) bool) ([]triangle, int, [3]float64, [3]float64) {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var tris []triangle
	parts := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !chainVisible(d.Node) || (sel != nil && !sel(d)) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n == 0 {
				continue
			}
			part := int32(parts)
			parts++
			bc := p.Material.BaseColor
			base := [3]float64{float64(bc.X), float64(bc.Y), float64(bc.Z)}
			var tex image.Image
			uvs := sceneuvsets.Of(m, &p.Material, sceneuvsets.BaseColor)
			if len(uvs) == n && p.Material.BaseColorTexture != nil {
				tex = p.Material.BaseColorTexture.Image
			}
			pos := make([][3]float64, n)
			col := make([][3]float64, n)
			for i := range n {
				w := wm.TransformPoint(m.Positions[i])
				pos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				for a := range 3 {
					lo[a], hi[a] = min(lo[a], pos[i][a]), max(hi[a], pos[i][a])
				}
				vc := [3]float64{1, 1, 1}
				switch {
				case len(p.VertexColors) == n:
					c := p.VertexColors[i]
					vc = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
				case len(m.LinearColors) == n:
					c := m.LinearColors[i]
					vc = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
				case len(m.Colors) == n:
					c := uint32(m.Colors[i])
					vc = [3]float64{float64(uint8(c>>24)) / 255, float64(uint8(c>>16)) / 255, float64(uint8(c>>8)) / 255}
				}
				col[i] = [3]float64{base[0] * vc[0], base[1] * vc[1], base[2] * vc[2]}
			}
			add := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
					return
				}
				t := triangle{v: [3][3]float64{pos[i0], pos[i1], pos[i2]}, col: [3][3]float64{col[i0], col[i1], col[i2]}, tex: tex, part: part}
				if tex != nil {
					for c, i := range [3]int{i0, i1, i2} {
						t.uv[c] = [2]float64{float64(uvs[i].X), float64(uvs[i].Y)}
					}
				}
				tris = append(tris, t)
			}
			if len(m.Indices) > 0 {
				for i := 0; i+2 < len(m.Indices); i += 3 {
					add(int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2]))
				}
			} else {
				for i := 0; i+2 < n; i += 3 {
					add(i, i+1, i+2)
				}
			}
		}
	}
	return tris, parts, lo, hi
}

func chainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// crossing is where a column's vertical line meets a face of a part: dir is +1 where the face looks down (the line enters the model going up) and -1 where it looks up.
type crossing struct {
	col  int
	y    float64
	dir  int
	part int32
}

// ownerAmbiguous marks a cell inside several closed parts until colorCells picks one.
const ownerAmbiguous = -2

// ambCell is a cell inside the closed parts listed, in ascending order.
type ambCell struct {
	v     int
	parts []int32
}

// fill is fillColumns' result: the solid cells; each cell's owner, the closed part its centre lies inside (-1 for none); the cells inside several, in cell order; for each cell a crossing filled, the part of the first such crossing; and which parts are closed.
type fill struct {
	solid   []bool
	owner   []int32
	amb     []ambCell
	crossed map[int]int32
	closed  []bool
}

// edgeIncludes is the top-left rule: a column centre exactly on an edge belongs to one of the two triangles sharing it, never both or neither.
func edgeIncludes(dx, dz float64) bool { return dz < 0 || (dz == 0 && dx > 0) }

// fillColumns marks the solid cells and their owners: see FromBuilt.
func fillColumns(g *grid, tris []triangle, nparts int) *fill {
	var hits []crossing
	for ti := range tris {
		a, b, c := tris[ti].v[0], tris[ti].v[1], tris[ti].v[2]
		area := (b[0]-a[0])*(c[2]-a[2]) - (b[2]-a[2])*(c[0]-a[0])
		if area == 0 {
			continue
		}
		// The face normal's Y is -area: a positive area looks down.
		dir := 1
		if area < 0 {
			dir = -1
			b, c, area = c, b, -area
		}
		minX, maxX := min(a[0], b[0], c[0]), max(a[0], b[0], c[0])
		minZ, maxZ := min(a[2], b[2], c[2]), max(a[2], b[2], c[2])
		i0 := max(0, int(math.Ceil((minX-g.origin[0])/g.px-0.5)))
		i1 := min(g.w-1, int(math.Floor((maxX-g.origin[0])/g.px-0.5)))
		k0 := max(0, int(math.Ceil((minZ-g.origin[2])/g.px-0.5)))
		k1 := min(g.h-1, int(math.Floor((maxZ-g.origin[2])/g.px-0.5)))
		verts := [3][3]float64{a, b, c}
		for k := k0; k <= k1; k++ {
			z := g.origin[2] + (float64(k)+0.5)*g.px
			for i := i0; i <= i1; i++ {
				x := g.origin[0] + (float64(i)+0.5)*g.px
				var w [3]float64
				inside := true
				for e := range 3 {
					p, q := verts[(e+1)%3], verts[(e+2)%3]
					dx, dz := q[0]-p[0], q[2]-p[2]
					w[e] = dx*(z-p[2]) - dz*(x-p[0])
					if w[e] < 0 || (w[e] == 0 && !edgeIncludes(dx, dz)) {
						inside = false
						break
					}
				}
				if !inside {
					continue
				}
				y := (w[0]*a[1] + w[1]*b[1] + w[2]*c[1]) / area
				hits = append(hits, crossing{col: k*g.w + i, y: y, dir: dir, part: tris[ti].part})
			}
		}
	}
	slices.SortFunc(hits, func(p, q crossing) int {
		if c := cmp.Compare(p.col, q.col); c != 0 {
			return c
		}
		if c := cmp.Compare(p.y, q.y); c != 0 {
			return c
		}
		if c := cmp.Compare(p.dir, q.dir); c != 0 {
			return c
		}
		return cmp.Compare(p.part, q.part)
	})
	var runs [][2]int
	for s := 0; s < len(hits); {
		e := s
		for e < len(hits) && hits[e].col == hits[s].col {
			e++
		}
		runs = append(runs, [2]int{s, e})
		s = e
	}

	// A part is closed when its crossings close in every column it crosses.
	f := &fill{closed: make([]bool, nparts), crossed: map[int]int32{}}
	open := make([]bool, nparts)
	wind := make([]int, nparts)
	for _, r := range runs {
		run := hits[r[0]:r[1]]
		for _, h := range run {
			wind[h.part] += h.dir
		}
		for _, h := range run {
			f.closed[h.part] = true
			if wind[h.part] != 0 {
				open[h.part] = true
			}
		}
		for _, h := range run {
			wind[h.part] = 0
		}
	}
	for p := range f.closed {
		f.closed[p] = f.closed[p] && !open[p]
	}

	total := g.w * g.h * g.n
	f.solid, f.owner = make([]bool, total), make([]int32, total)
	for v := range f.owner {
		f.owner[v] = -1
	}
	layerOf := func(y float64) int {
		return min(g.n-1, max(0, int(math.Floor((y-g.origin[1])/g.lh))))
	}
	eps := g.lh * 1e-7
	var closedIn []int32
	for _, r := range runs {
		run := hits[r[0]:r[1]]
		col := run[0].col
		i, k := col%g.w, col/g.w
		sum := 0
		closedIn = closedIn[:0]
		for _, h := range run {
			sum += h.dir
			// The cell on the model's side of the face.
			v := g.index(i, layerOf(h.y+float64(h.dir)*eps), k)
			f.solid[v] = true
			if _, ok := f.crossed[v]; !ok {
				f.crossed[v] = h.part
			}
			if f.closed[h.part] && !slices.Contains(closedIn, h.part) {
				closedIn = append(closedIn, h.part)
			}
		}
		slices.Sort(closedIn)
		if sum != 0 && len(closedIn) == 0 {
			continue
		}
		all, next := 0, 0
		for j := range g.n {
			yc := g.origin[1] + (float64(j)+0.5)*g.lh
			for next < len(run) && run[next].y < yc {
				all += run[next].dir
				wind[run[next].part] += run[next].dir
				next++
			}
			v := g.index(i, j, k)
			n := 0
			for _, p := range closedIn {
				if wind[p] != 0 {
					n++
					f.owner[v] = p
				}
			}
			if n > 0 || (sum == 0 && all != 0) {
				f.solid[v] = true
			}
			if n > 1 {
				a := ambCell{v: v}
				for _, p := range closedIn {
					if wind[p] != 0 {
						a.parts = append(a.parts, p)
					}
				}
				f.owner[v] = ownerAmbiguous
				f.amb = append(f.amb, a)
			}
		}
		for _, h := range run {
			wind[h.part] = 0
		}
	}
	return f
}

// triBins buckets triangles by the cells of a coarse lattice their bounds touch, for nearest-surface queries.
type triBins struct {
	n      [3]int
	origin [3]float64
	size   [3]float64
	bins   [][]int32
	stamp  []int32
	query  int32
}

func newTriBins(g *grid, tris []triangle) *triBins {
	ext := [3]float64{float64(g.w) * g.px, float64(g.n) * g.lh, float64(g.h) * g.px}
	cell := [3]float64{g.px, g.lh, g.px}
	tb := &triBins{origin: g.origin, stamp: make([]int32, len(tris))}
	for a := range 3 {
		tb.n[a] = min(64, max(1, int(math.Ceil(ext[a]/(4*cell[a])))))
		tb.size[a] = ext[a] / float64(tb.n[a])
	}
	tb.bins = make([][]int32, tb.n[0]*tb.n[1]*tb.n[2])
	for ti := range tris {
		var b0, b1 [3]int
		for a := range 3 {
			v := tris[ti].v
			b0[a] = tb.bin(a, min(v[0][a], v[1][a], v[2][a]))
			b1[a] = tb.bin(a, max(v[0][a], v[1][a], v[2][a]))
		}
		for z := b0[2]; z <= b1[2]; z++ {
			for y := b0[1]; y <= b1[1]; y++ {
				for x := b0[0]; x <= b1[0]; x++ {
					id := (z*tb.n[1]+y)*tb.n[0] + x
					tb.bins[id] = append(tb.bins[id], int32(ti))
				}
			}
		}
	}
	return tb
}

func (tb *triBins) bin(a int, v float64) int {
	return min(tb.n[a]-1, max(0, int(math.Floor((v-tb.origin[a])/tb.size[a]))))
}

// nearest returns the triangle nearest p among those whose part accept takes (all when nil), and the barycentric weights of its closest point, or -1 when it takes none; at equal distance (within tol) it prefers a triangle of part prefer, then one p lies behind.
func (tb *triBins) nearest(p [3]float64, tris []triangle, tol float64, accept func(int32) bool, prefer int32) (int, [3]float64) {
	tb.query++
	c := [3]int{tb.bin(0, p[0]), tb.bin(1, p[1]), tb.bin(2, p[2])}
	best, bestD, bestRank := -1, math.Inf(1), 0
	var bestW [3]float64
	minSize := min(tb.size[0], tb.size[1], tb.size[2])
	maxR := max(tb.n[0], tb.n[1], tb.n[2])
	for r := 0; r <= maxR; r++ {
		for z := c[2] - r; z <= c[2]+r; z++ {
			for y := c[1] - r; y <= c[1]+r; y++ {
				for x := c[0] - r; x <= c[0]+r; x++ {
					if x < 0 || y < 0 || z < 0 || x >= tb.n[0] || y >= tb.n[1] || z >= tb.n[2] {
						continue
					}
					if max(abs(x-c[0]), abs(y-c[1]), abs(z-c[2])) != r {
						continue
					}
					for _, ti := range tb.bins[(z*tb.n[1]+y)*tb.n[0]+x] {
						if tb.stamp[ti] == tb.query {
							continue
						}
						tb.stamp[ti] = tb.query
						t := &tris[ti]
						if accept != nil && !accept(t.part) {
							continue
						}
						q, w := closestOnTriangle(p, t.v[0], t.v[1], t.v[2])
						d := math.Sqrt(dist2(p, q))
						rank := 0
						if t.part == prefer {
							rank = 2
						}
						if behind(p, q, t) {
							rank++
						}
						if d < bestD-tol || (d <= bestD+tol && rank > bestRank) {
							best, bestD, bestRank, bestW = int(ti), d, rank, w
						}
					}
				}
			}
		}
		// Every bin outside ring r lies at least r bins from p.
		if best >= 0 && bestD <= float64(r)*minSize {
			break
		}
	}
	return best, bestW
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func dist2(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// behind reports that p lies on the inner side of t's face, against its winding's normal, at its closest point q.
func behind(p, q [3]float64, t *triangle) bool {
	e1, e2 := sub(t.v[1], t.v[0]), sub(t.v[2], t.v[0])
	n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
	return dot(n, sub(p, q)) < 0
}

// closestOnTriangle is Ericson's closest point on triangle abc to p (Real-Time Collision Detection, 5.1.5), with its barycentric weights.
func closestOnTriangle(p, a, b, c [3]float64) ([3]float64, [3]float64) {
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
		return [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}, [3]float64{1 - v, v, 0}
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, [3]float64{0, 0, 1}
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}, [3]float64{1 - w, 0, w}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		bc := sub(c, b)
		return [3]float64{b[0] + w*bc[0], b[1] + w*bc[1], b[2] + w*bc[2]}, [3]float64{0, 1 - w, w}
	}
	denom := 1 / (va + vb + vc)
	v, w := vb*denom, vc*denom
	return [3]float64{a[0] + ab[0]*v + ac[0]*w, a[1] + ab[1]*v + ac[1]*w, a[2] + ab[2]*v + ac[2]*w}, [3]float64{1 - v - w, v, w}
}

// surfaceColor is t's sRGB colour at barycentric weights w: the interpolated linear colour times the texture's, nearest-sampled.
func surfaceColor(t *triangle, w [3]float64) color.NRGBA {
	var c [3]float64
	for a := range 3 {
		c[a] = w[0]*t.col[0][a] + w[1]*t.col[1][a] + w[2]*t.col[2][a]
	}
	if t.tex != nil {
		u := w[0]*t.uv[0][0] + w[1]*t.uv[1][0] + w[2]*t.uv[2][0]
		v := w[0]*t.uv[0][1] + w[1]*t.uv[1][1] + w[2]*t.uv[2][1]
		bb := t.tex.Bounds()
		if bb.Dx() > 0 && bb.Dy() > 0 {
			u, v = u-math.Floor(u), v-math.Floor(v)
			x := bb.Min.X + min(bb.Dx()-1, int(u*float64(bb.Dx())))
			y := bb.Min.Y + min(bb.Dy()-1, int(v*float64(bb.Dy())))
			tc := color.NRGBAModel.Convert(t.tex.At(x, y)).(color.NRGBA)
			c[0] *= srgbToLinear(float64(tc.R) / 255)
			c[1] *= srgbToLinear(float64(tc.G) / 255)
			c[2] *= srgbToLinear(float64(tc.B) / 255)
		}
	}
	return color.NRGBA{R: linearToSRGB8(c[0]), G: linearToSRGB8(c[1]), B: linearToSRGB8(c[2]), A: 255}
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB8(c float64) uint8 {
	c = min(1, max(0, c))
	if c <= 0.0031308 {
		c *= 12.92
	} else {
		c = 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return uint8(math.Round(c * 255))
}

// colorCells colours the solid cells: see FromBuilt.
func colorCells(g *grid, tris []triangle, f *fill) []color.NRGBA {
	solid, owner := f.solid, f.owner
	total := len(solid)
	colors := make([]color.NRGBA, total)
	seed := make([]int32, total)
	dist := make([]float64, total)
	for v := range seed {
		seed[v], dist[v] = -1, math.Inf(1)
	}
	tb := newTriBins(g, tris)
	tol := 1e-6 * min(g.px, g.lh)
	// A cell inside several closed parts belongs to the one whose surface is nearest.
	for _, a := range f.amb {
		ti, _ := tb.nearest(g.center(a.v), tris, tol, func(p int32) bool { return slices.Contains(a.parts, p) }, -1)
		owner[a.v] = tris[ti].part
	}
	// A cell is a seed where it meets empty space or a cell of another owner.
	open := func(v, i, j, k int) bool {
		if i < 0 || j < 0 || k < 0 || i >= g.w || j >= g.n || k >= g.h {
			return true
		}
		n := g.index(i, j, k)
		return !solid[n] || owner[n] != owner[v]
	}
	q := &cellHeap{}
	for j := range g.n {
		for k := range g.h {
			for i := range g.w {
				v := g.index(i, j, k)
				if !solid[v] {
					continue
				}
				if !open(v, i-1, j, k) && !open(v, i+1, j, k) && !open(v, i, j-1, k) && !open(v, i, j+1, k) && !open(v, i, j, k-1) && !open(v, i, j, k+1) {
					continue
				}
				own := owner[v]
				var accept func(int32) bool
				prefer := own
				if own >= 0 {
					accept = func(p int32) bool { return p == own || !f.closed[p] }
				} else if p, ok := f.crossed[v]; ok {
					prefer = p
				}
				ti, w := tb.nearest(g.center(v), tris, tol, accept, prefer)
				colors[v] = surfaceColor(&tris[ti], w)
				seed[v], dist[v] = int32(v), 0
				heap.Push(q, cellItem{0, int32(v)})
			}
		}
	}
	// Grow the seeds' colours inward through cells of the same owner, each cell taking the seed nearest it among its neighbours' (Dijkstra over the 26-neighbourhood).
	for q.Len() > 0 {
		it := heap.Pop(q).(cellItem)
		v := int(it.v)
		if it.d > dist[v] {
			continue
		}
		s := seed[v]
		sc := g.center(int(s))
		i, k, j := v%g.w, (v/g.w)%g.h, v/(g.w*g.h)
		for dj := -1; dj <= 1; dj++ {
			for dk := -1; dk <= 1; dk++ {
				for di := -1; di <= 1; di++ {
					if (di == 0 && dj == 0 && dk == 0) || open(v, i+di, j+dj, k+dk) {
						continue
					}
					n := g.index(i+di, j+dj, k+dk)
					d := dist2(g.center(n), sc)
					if d < dist[n] || (d == dist[n] && s < seed[n]) {
						dist[n], seed[n] = d, s
						colors[n] = colors[s]
						heap.Push(q, cellItem{d, int32(n)})
					}
				}
			}
		}
	}
	return colors
}

type cellItem struct {
	d float64
	v int32
}

type cellHeap []cellItem

func (h cellHeap) Len() int { return len(h) }
func (h cellHeap) Less(a, b int) bool {
	if h[a].d != h[b].d {
		return h[a].d < h[b].d
	}
	return h[a].v < h[b].v
}
func (h cellHeap) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *cellHeap) Push(x any)   { *h = append(*h, x.(cellItem)) }
func (h *cellHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}
