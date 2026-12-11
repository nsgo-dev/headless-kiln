package scene

import (
	"container/heap"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// unfoldCreaseCos ends a chart at an edge whose faces turn more than 45.6 degrees, so a box keeps one chart per face while a cylinder of 8 or more segments, a fillet or a revolved profile unfolds whole.
	unfoldCreaseCos = 0.7
	// unfoldTolerance is how far, as a share of the triangle's longest edge, an unfolded corner may land from where the chart already placed that vertex; on a doubly curved surface the gap grows with the chart, which ends it there.
	unfoldTolerance = 0.05
	// unfoldChartGap is how far apart, in triangle sizes, the flattened charts lie, so lightbake.UnwrapMesh never finds an edge they share.
	unfoldChartGap = 16
	// unfoldMaxAspect is how many times longer than wide a chart may be before it is cut into pieces.
	unfoldMaxAspect = 3
)

// unfoldUnwrapper charts a mesh by unfolding: it lays each smooth region flat triangle by triangle across shared edges, keeping every triangle's shape, so a cylinder, cone, fillet or revolved band becomes one undistorted chart instead of the several planar projections lightbake.UnwrapMesh cuts it into, each squeezed toward its rim. The flattened charts, apart and turned to their smallest bounding rectangles, are handed to lightbake.UnwrapMesh, which finds each one a single planar chart and packs them.
type unfoldUnwrapper struct {
	// flat has three vertices per triangle of the source mesh, in its order: the corners of that triangle in its flattened chart.
	flat render3d.Mesh
	// scale is flat's units per world unit: the flattened mesh is scaled so its triangles are about one unit across, above the absolute area and extent floors of lightbake.UnwrapMesh, which would otherwise give each triangle of a millimetre-sized part its own chart (https://github.com/nsgo-dev/nsgo-game/issues/3887).
	scale float64
}

// newUnfoldUnwrapper unfolds m, positioned by world.
func newUnfoldUnwrapper(m render3d.Mesh, world math3d.Mat4) *unfoldUnwrapper {
	if world == (math3d.Mat4{}) {
		world = math3d.Mat4Identity()
	}
	triCount := len(m.Positions) / 3
	if len(m.Indices) > 0 {
		triCount = len(m.Indices) / 3
	}
	vert := func(t, k int) int {
		if len(m.Indices) > 0 {
			return int(m.Indices[t*3+k])
		}
		return t*3 + k
	}
	type v3 = [3]float64
	pos := make([]v3, len(m.Positions))
	lo, hi := v3{math.Inf(1), math.Inf(1), math.Inf(1)}, v3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, p := range m.Positions {
		w := world.TransformPoint(p)
		pos[i] = v3{float64(w.X), float64(w.Y), float64(w.Z)}
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], pos[i][a]), max(hi[a], pos[i][a])
		}
	}
	sub := func(a, b v3) v3 { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	dot := func(a, b v3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	cross := func(a, b v3) v3 {
		return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}

	// Vertices are welded by position, relative to the mesh's size, since a CAD part splits its normals at every crease.
	diag := math.Sqrt(dot(sub(hi, lo), sub(hi, lo)))
	q := max(diag*1e-7, 1e-12)
	type key [3]int64
	ids := map[key]int{}
	weld := make([]int, len(pos))
	for i, p := range pos {
		k := key{int64(math.Round(p[0] / q)), int64(math.Round(p[1] / q)), int64(math.Round(p[2] / q))}
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		weld[i] = id
	}
	wpos := make([]v3, len(ids))
	for i, id := range weld {
		wpos[id] = pos[i]
	}

	tri := make([][3]int, triCount)
	normal := make([]v3, triCount)
	area := make([]float64, triCount)
	total := 0.0
	type edge struct{ a, b int }
	edges := map[edge][]int{}
	for t := range triCount {
		for k := range 3 {
			tri[t][k] = weld[vert(t, k)]
		}
		a, b, c := wpos[tri[t][0]], wpos[tri[t][1]], wpos[tri[t][2]]
		n := cross(sub(b, a), sub(c, a))
		l := math.Sqrt(dot(n, n))
		area[t] = l / 2
		total += area[t]
		if l > 0 {
			normal[t] = v3{n[0] / l, n[1] / l, n[2] / l}
		}
		for k := range 3 {
			i, j := tri[t][k], tri[t][(k+1)%3]
			edges[edge{min(i, j), max(i, j)}] = append(edges[edge{min(i, j), max(i, j)}], t)
		}
	}
	scale := 1.0
	if total > 0 && triCount > 0 {
		scale = 1 / math.Sqrt(total/float64(triCount))
	}

	// A chart's 2D points are kept per welded vertex; a triangle joins across an edge both its faces share with no other face, when it unfolds without folding over, overlapping the chart or landing a vertex the chart already placed somewhere else.
	type pt = [2]float64
	cross2 := func(o, a, b pt) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	chartOf := make([]int, triCount)
	for t := range chartOf {
		chartOf[t] = -1
	}
	corner := make([][3]pt, triCount)
	var charts [][]int
	for seed := range triCount {
		if chartOf[seed] >= 0 {
			continue
		}
		ci := len(charts)
		chartOf[seed] = ci
		chart := []int{seed}
		placed := map[int]pt{}
		var grid unfoldGrid
		s := tri[seed]
		a, b, c := wpos[s[0]], wpos[s[1]], wpos[s[2]]
		ab := math.Sqrt(dot(sub(b, a), sub(b, a)))
		corner[seed] = [3]pt{{0, 0}, {ab * scale, 0}, {0, 0}}
		if ab > 0 && area[seed] > 0 {
			x := dot(sub(c, a), sub(b, a)) / ab
			corner[seed][2] = pt{x * scale, 2 * area[seed] / ab * scale}
		}
		if area[seed] > 0 {
			for k := range 3 {
				placed[s[k]] = corner[seed][k]
			}
			grid.add(corner[seed])
		}
		// The chart grows from the triangles nearest its seed first, so it spreads as a disc; once a corner fails to meet where the chart placed its vertex, the surface curves both ways there and the chart stops at that distance all round, which keeps it compact instead of reaching out in arms that pack badly.
		centre := func(cs [3]pt) float64 {
			x := (cs[0][0]+cs[1][0]+cs[2][0])/3 - (corner[seed][0][0]+corner[seed][1][0]+corner[seed][2][0])/3
			y := (cs[0][1]+cs[1][1]+cs[2][1])/3 - (corner[seed][0][1]+corner[seed][1][1]+corner[seed][2][1])/3
			return math.Hypot(x, y)
		}
		reach := math.Inf(1)
		front := &unfoldFront{{0, seed}}
		for front.Len() > 0 && area[seed] > 0 {
			cur := heap.Pop(front).(unfoldStep).t
			for k := range 3 {
				i, j := tri[cur][k], tri[cur][(k+1)%3]
				on := edges[edge{min(i, j), max(i, j)}]
				if len(on) != 2 {
					continue
				}
				nb := on[0]
				if nb == cur {
					nb = on[1]
				}
				if chartOf[nb] >= 0 || area[nb] == 0 || dot(normal[cur], normal[nb]) < unfoldCreaseCos {
					continue
				}
				// Place the neighbour's third vertex from its edge lengths, on the far side of the shared edge.
				var ki int
				for m := range 3 {
					if v := tri[nb][m]; v != i && v != j {
						ki = m
					}
				}
				kv := tri[nb][ki]
				pi, pj := placed[i], placed[j]
				e := pt{pj[0] - pi[0], pj[1] - pi[1]}
				el := math.Hypot(e[0], e[1])
				if el == 0 {
					continue
				}
				ux, uy := e[0]/el, e[1]/el
				dij := math.Sqrt(dot(sub(wpos[j], wpos[i]), sub(wpos[j], wpos[i]))) * scale
				dik := math.Sqrt(dot(sub(wpos[kv], wpos[i]), sub(wpos[kv], wpos[i]))) * scale
				djk := math.Sqrt(dot(sub(wpos[kv], wpos[j]), sub(wpos[kv], wpos[j]))) * scale
				if dij == 0 {
					continue
				}
				along := (dik*dik - djk*djk + dij*dij) / (2 * dij)
				h := math.Sqrt(max(0, dik*dik-along*along))
				along *= el / dij
				far := corner[cur][(k+2)%3]
				side := -1.0
				if cross2(pi, pj, far) < 0 {
					side = 1
				}
				pk := pt{pi[0] + along*ux - side*h*uy, pi[1] + along*uy + side*h*ux}
				if old, ok := placed[kv]; ok {
					longest := max(dij, dik, djk)
					if math.Hypot(old[0]-pk[0], old[1]-pk[1]) > unfoldTolerance*longest {
						var cs [3]pt
						cs[0], cs[1], cs[2] = pi, pj, pk
						reach = min(reach, centre(cs))
						continue
					}
					pk = old
				}
				var cs [3]pt
				for m := range 3 {
					switch tri[nb][m] {
					case i:
						cs[m] = pi
					case j:
						cs[m] = pj
					default:
						cs[m] = pk
					}
				}
				d := centre(cs)
				if d >= reach || cross2(cs[0], cs[1], cs[2]) <= 0 || grid.overlaps(cs) {
					continue
				}
				corner[nb] = cs
				placed[kv] = pk
				grid.add(cs)
				chartOf[nb] = ci
				chart = append(chart, nb)
				heap.Push(front, unfoldStep{d, nb})
			}
		}
		charts = append(charts, chart)
	}

	// Each chart is turned to its smallest bounding rectangle, cut across into pieces no more than unfoldMaxAspect times as long as they are wide, since a long strip such as a fillet running round a box packs poorly, and each piece laid in its own plane, unfoldChartGap triangle sizes above the last, with its corners on the plane x, z.
	flat := render3d.Mesh{Positions: make([]math3d.Vec3, triCount*3), Normals: make([]math3d.Vec3, triCount*3)}
	planes := 0
	for _, chart := range charts {
		var pts []pt
		for _, t := range chart {
			pts = append(pts, corner[t][:]...)
		}
		cos, sin := minAreaRectAngle(pts)
		minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, t := range chart {
			for k, p := range corner[t] {
				x, z := p[0]*cos+p[1]*sin, -p[0]*sin+p[1]*cos
				corner[t][k] = pt{x, z}
				minX, maxX, minZ, maxZ = min(minX, x), max(maxX, x), min(minZ, z), max(maxZ, z)
			}
		}
		long, along := maxX-minX, 0
		if w := maxZ - minZ; w > long {
			long, along = w, 1
		}
		lo := minX
		if along == 1 {
			lo = minZ
		}
		pieces := 1
		if short := maxX - minX + maxZ - minZ - long; short > 0 {
			pieces = max(1, int(math.Ceil(long/short/unfoldMaxAspect)))
		}
		for _, t := range chart {
			piece := 0
			if pieces > 1 {
				c := (corner[t][0][along] + corner[t][1][along] + corner[t][2][along]) / 3
				piece = min(pieces-1, int((c-lo)/long*float64(pieces)))
			}
			y := float32((planes + piece) * unfoldChartGap)
			for k, p := range corner[t] {
				// The triangles, counter-clockwise in x, z, face down.
				flat.Positions[t*3+k] = math3d.Vec3{X: float32(p[0]), Y: y, Z: float32(p[1])}
				flat.Normals[t*3+k] = math3d.Vec3{Y: -1}
			}
		}
		planes += pieces
	}
	return &unfoldUnwrapper{flat: flat, scale: scale}
}

// unwrap packs the unfolded charts as lightbake.UnwrapMesh packs its own, texelsPerUnit, padding and maxSize meaning what they do there, and returns UVs per corner of the source mesh.
func (u *unfoldUnwrapper) unwrap(texelsPerUnit float32, padding, maxSize int) (lightbake.UnwrapResult, error) {
	res, err := lightbake.UnwrapMesh(u.flat, math3d.Mat4Identity(), float32(float64(texelsPerUnit)/u.scale), padding, maxSize)
	if err != nil {
		return res, err
	}
	res.PerCorner = true
	return res, nil
}

// unfoldStep is a triangle of a growing chart and the distance of its centre from the seed's.
type unfoldStep struct {
	d float64
	t int
}

// unfoldFront is a min-heap of the chart's triangles yet to grow from, nearest first, the lower triangle index first at equal distance.
type unfoldFront []unfoldStep

func (f unfoldFront) Len() int { return len(f) }
func (f unfoldFront) Less(i, j int) bool {
	if f[i].d != f[j].d {
		return f[i].d < f[j].d
	}
	return f[i].t < f[j].t
}
func (f unfoldFront) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *unfoldFront) Push(x any)   { *f = append(*f, x.(unfoldStep)) }
func (f *unfoldFront) Pop() any {
	old := *f
	x := old[len(old)-1]
	*f = old[:len(old)-1]
	return x
}

// minAreaRectAngle returns the cosine and sine of the rotation that turns pts' smallest-area bounding rectangle square to the axes, found on the edges of their convex hull, one of which that rectangle lies along.
func minAreaRectAngle(pts [][2]float64) (float64, float64) {
	hull := convexHull2D(pts)
	bestCos, bestSin, best := 1.0, 0.0, math.Inf(1)
	for i := range hull {
		a, b := hull[i], hull[(i+1)%len(hull)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		c, s := dx/l, dy/l
		minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range hull {
			x, y := p[0]*c+p[1]*s, -p[0]*s+p[1]*c
			minX, maxX, minY, maxY = min(minX, x), max(maxX, x), min(minY, y), max(maxY, y)
		}
		if area := (maxX - minX) * (maxY - minY); area < best*(1-1e-9) {
			best, bestCos, bestSin = area, c, s
		}
	}
	return bestCos, bestSin
}

// convexHull2D returns the convex hull of pts counter-clockwise by Andrew's monotone chain.
func convexHull2D(pts [][2]float64) [][2]float64 {
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b [2]float64) int {
		switch {
		case a[0] != b[0]:
			if a[0] < b[0] {
				return -1
			}
			return 1
		case a[1] < b[1]:
			return -1
		case a[1] > b[1]:
			return 1
		}
		return 0
	})
	ps = slices.Compact(ps)
	if len(ps) < 3 {
		return ps
	}
	cross := func(o, a, b [2]float64) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	hull := make([][2]float64, 0, 2*len(ps))
	for _, p := range ps {
		for len(hull) >= 2 && cross(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	lower := len(hull) + 1
	for i := len(ps) - 2; i >= 0; i-- {
		for len(hull) >= lower && cross(hull[len(hull)-2], hull[len(hull)-1], ps[i]) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, ps[i])
	}
	return hull[:len(hull)-1]
}

// unfoldGrid finds the triangles of one chart near a point, so a new triangle is tested for overlap only against those, in a uniform grid of one-unit cells (about one triangle across).
type unfoldGrid struct {
	cells map[[2]int][]int
	tris  [][3][2]float64
	// seen marks the triangles one overlaps call has tested with its call number.
	seen  []int
	calls int
}

func (g *unfoldGrid) span(t [3][2]float64) (x0, y0, x1, y1 int) {
	minX, minY := min(t[0][0], t[1][0], t[2][0]), min(t[0][1], t[1][1], t[2][1])
	maxX, maxY := max(t[0][0], t[1][0], t[2][0]), max(t[0][1], t[1][1], t[2][1])
	return int(math.Floor(minX)), int(math.Floor(minY)), int(math.Floor(maxX)), int(math.Floor(maxY))
}

func (g *unfoldGrid) add(t [3][2]float64) {
	if g.cells == nil {
		g.cells = map[[2]int][]int{}
	}
	id := len(g.tris)
	g.tris = append(g.tris, t)
	g.seen = append(g.seen, 0)
	x0, y0, x1, y1 := g.span(t)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			g.cells[[2]int{x, y}] = append(g.cells[[2]int{x, y}], id)
		}
	}
}

// overlaps reports whether t overlaps the inside of a triangle already added; triangles that only touch along an edge or at a corner, as neighbours in a chart do, do not overlap.
func (g *unfoldGrid) overlaps(t [3][2]float64) bool {
	x0, y0, x1, y1 := g.span(t)
	g.calls++
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for _, id := range g.cells[[2]int{x, y}] {
				if g.seen[id] == g.calls {
					continue
				}
				g.seen[id] = g.calls
				if trianglesOverlap(t, g.tris[id]) {
					return true
				}
			}
		}
	}
	return false
}

// trianglesOverlap reports whether two counter-clockwise triangles share inside area, by the separating axis test on their edges with a tolerance that lets shared edges and corners touch.
func trianglesOverlap(a, b [3][2]float64) bool {
	const eps = 1e-6
	separated := func(p, q [3][2]float64) bool {
		for i := range 3 {
			o, e := p[i], p[(i+1)%3]
			nx, ny := e[1]-o[1], o[0]-e[0]
			l := math.Hypot(nx, ny)
			if l == 0 {
				continue
			}
			// p lies to the left of its edges, so q is outside when all of it is at least eps to the right.
			out := true
			for _, v := range q {
				if ((v[0]-o[0])*nx+(v[1]-o[1])*ny)/l < -eps {
					out = false
					break
				}
			}
			if out {
				return true
			}
		}
		return false
	}
	return !separated(a, b) && !separated(b, a)
}

const (
	// DefaultUVSize is the texture size, in texels per side, an unwrap packs its charts for unless told otherwise.
	DefaultUVSize = 1024
	// MaxCADUVSize is the texture size CAD UV charts may grow to when no size is asked for, so a model with many small charts still gets UVs rather than failing its export.
	MaxCADUVSize = 4096
)

// UnwrapCADUVs gives every part of b, a built CAD model, packed, non-overlapping UV charts for a texture of DefaultUVSize texels, growing it up to MaxCADUVSize while they do not fit, unfolding curved faces where that serves them better than planar charts, as kiln cad gives its .glb output. CAD materials sample no textures, so the UVs change nothing the model draws.
func UnwrapCADUVs(b *scenemodel.Built) (MeshProcessReport, error) {
	return ApplyMeshModifiers(b, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: DefaultUVSize, UnwrapAtlasMax: MaxCADUVSize, UnwrapUnfold: true})
}
