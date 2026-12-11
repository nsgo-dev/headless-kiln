package scene

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

// uvPackPadding is how many texels the tight packer keeps between two charts and between a chart and the texture's border: twice projectDilation, so neighbouring charts grown by a projection bake never reach each other.
const uvPackPadding = 2 * projectDilation

// uvPackChart is one UV island the tight packer moves as a whole: the part it belongs to, its vertices, and their positions in metres on the island's plane, turned so the island's smallest-area bounding rectangle is axis-aligned with its corner at the origin.
type uvPackChart struct {
	part  int
	verts []int
	pts   [][2]float64
	w, h  float64 // the rectangle's size in metres
	area  float64 // the island's UV triangles' area in metres squared
}

// UVPackReport is what repackUVCharts did: how many charts it packed and the share of the texture their triangles cover.
type UVPackReport struct {
	Charts   int     `json:"charts"`
	Coverage float64 `json:"coverage"`
}

// repackUVCharts packs the UV islands of meshes, positioned in world space by pos (one world position per vertex of each mesh), into one size x size texture, rewriting the meshes' UVs (and UV2s when present) in place, so islands of separate parts share one atlas without overlapping. An island is the triangles linked through a shared vertex or an identical UV: what an unwrap that splits vertices along chart seams writes. Each island keeps its shape but is scaled to one texel density shared by every island, so parts that were packed into textures of their own get texels by world area, times density[mesh] for a mesh that should get more (or fewer) texels per metre than the rest when density is not nil, such as a character's face; it is turned to its smallest-area bounding rectangle (rotating calipers over its convex hull) and packed by a bottom-left skyline that may turn a rectangle by a quarter turn, at the largest density that fits, with uvPackPadding texels between rectangles. Vertex counts never change, so skins, morph targets and colours stay valid. It runs in a fixed order, so the UVs depend only on the inputs.
func repackUVCharts(meshes []*render3d.Mesh, pos [][][3]float64, size int, density []float64) (UVPackReport, error) {
	var charts []uvPackChart
	for mi, m := range meshes {
		cs, err := uvIslands(m, pos[mi], mi)
		if err != nil {
			return UVPackReport{}, err
		}
		if mi < len(density) && density[mi] > 0 && density[mi] != 1 {
			// A denser chart is packed as if it were that much larger in metres.
			d := density[mi]
			for ci := range cs {
				c := &cs[ci]
				for k := range c.pts {
					c.pts[k] = [2]float64{c.pts[k][0] * d, c.pts[k][1] * d}
				}
				c.w, c.h, c.area = c.w*d, c.h*d, c.area*d*d
			}
		}
		charts = append(charts, cs...)
	}
	if len(charts) == 0 {
		return UVPackReport{}, errors.New("uv pack: the meshes have no UV triangles")
	}
	total := 0.0
	for _, c := range charts {
		total += c.area
	}
	if !(total > 0) {
		return UVPackReport{}, errors.New("uv pack: the UV islands have no area")
	}
	// Bisect the density, in texels per metre, between one that surely fits and one no packing can reach.
	hi := float64(size) / math.Sqrt(total)
	lo := hi / 64
	var best []uvPlacement
	for range 64 {
		if pl, ok := skylinePack(charts, lo, size); ok {
			best = pl
			break
		}
		lo /= 2
	}
	if best == nil {
		return UVPackReport{}, errors.New("uv pack: the UV islands do not fit the texture even at a minimal density")
	}
	for range 24 {
		mid := (lo + hi) / 2
		if pl, ok := skylinePack(charts, mid, size); ok {
			lo, best = mid, pl
		} else {
			hi = mid
		}
	}
	fs := float64(size)
	covered := 0.0
	for ci, c := range charts {
		pl := best[ci]
		m := meshes[c.part]
		for k, v := range c.verts {
			x, y := c.pts[k][0]*lo, c.pts[k][1]*lo
			if pl.turned {
				x, y = c.h*lo-y, x
			}
			uv := math3d.Vec2{X: float32((pl.x + x) / fs), Y: float32((pl.y + y) / fs)}
			m.UVs[v] = uv
			if len(m.UV2s) == len(m.UVs) {
				m.UV2s[v] = uv
			}
		}
		covered += c.area * lo * lo
	}
	return UVPackReport{Charts: len(charts), Coverage: round4Topo(covered / (fs * fs))}, nil
}

// uvIslands splits mesh m of part into its UV islands, with each island's vertices placed on its plane in metres: its UVs scaled by the square root of its world area over its UV area.
func uvIslands(m *render3d.Mesh, pos [][3]float64, part int) ([]uvPackChart, error) {
	n := len(m.Positions)
	if len(m.UVs) != n || len(pos) != n {
		return nil, errors.New("uv pack: a mesh has no UV per vertex")
	}
	tri := func(t, k int) int {
		if len(m.Indices) > 0 {
			return int(m.Indices[3*t+k])
		}
		return 3*t + k
	}
	nt := n / 3
	if len(m.Indices) > 0 {
		nt = len(m.Indices) / 3
	}
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int32) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	byUV := make(map[math3d.Vec2]int32, n)
	used := make([]bool, n)
	for t := range nt {
		a, b, c := tri(t, 0), tri(t, 1), tri(t, 2)
		union(int32(a), int32(b))
		union(int32(a), int32(c))
		for _, v := range [3]int{a, b, c} {
			used[v] = true
			if o, ok := byUV[m.UVs[v]]; ok {
				union(o, int32(v))
			} else {
				byUV[m.UVs[v]] = int32(v)
			}
		}
	}
	index := map[int32]int{}
	var charts []uvPackChart
	uvArea, worldArea := []float64{}, []float64{}
	for v := range n {
		if !used[v] {
			continue
		}
		r := find(int32(v))
		ci, ok := index[r]
		if !ok {
			ci = len(charts)
			index[r] = ci
			charts = append(charts, uvPackChart{part: part})
			uvArea, worldArea = append(uvArea, 0), append(worldArea, 0)
		}
		charts[ci].verts = append(charts[ci].verts, v)
	}
	for t := range nt {
		a, b, c := tri(t, 0), tri(t, 1), tri(t, 2)
		ci := index[find(int32(a))]
		ua, ub, uc := m.UVs[a], m.UVs[b], m.UVs[c]
		uvArea[ci] += 0.5 * math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X)))
		worldArea[ci] += 0.5 * norm3(cross3(sub3(pos[b], pos[a]), sub3(pos[c], pos[a])))
	}
	for ci := range charts {
		c := &charts[ci]
		scale := 0.0
		if uvArea[ci] > 1e-18 && worldArea[ci] > 0 {
			scale = math.Sqrt(worldArea[ci] / uvArea[ci])
		}
		c.area = uvArea[ci] * scale * scale
		pts := make([][2]float64, len(c.verts))
		for k, v := range c.verts {
			pts[k] = [2]float64{float64(m.UVs[v].X) * scale, float64(m.UVs[v].Y) * scale}
		}
		c.pts, c.w, c.h = orientMinRect(pts)
	}
	return charts, nil
}

// orientMinRect turns pts so their smallest-area bounding rectangle is axis-aligned with its lower corner at the origin, and returns them with the rectangle's width and height. Of rectangles equally small, the first hull edge's wins.
func orientMinRect(pts [][2]float64) ([][2]float64, float64, float64) {
	hull := convexHull2(pts)
	bestA, bestCos, bestSin := math.Inf(1), 1.0, 0.0
	for i := range hull {
		j := (i + 1) % len(hull)
		dx, dy := hull[j][0]-hull[i][0], hull[j][1]-hull[i][1]
		l := math.Hypot(dx, dy)
		if l < 1e-15 {
			continue
		}
		c, s := dx/l, dy/l
		x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			x, y := c*p[0]+s*p[1], -s*p[0]+c*p[1]
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
		if a := (x1 - x0) * (y1 - y0); a < bestA-1e-15 {
			bestA, bestCos, bestSin = a, c, s
		}
	}
	out := make([][2]float64, len(pts))
	x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for k, p := range pts {
		x, y := bestCos*p[0]+bestSin*p[1], -bestSin*p[0]+bestCos*p[1]
		out[k] = [2]float64{x, y}
		x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
	}
	for k := range out {
		out[k][0] -= x0
		out[k][1] -= y0
	}
	return out, max(x1-x0, 0), max(y1-y0, 0)
}

// convexHull2 is the convex hull of pts, counter-clockwise without collinear points (Andrew's monotone chain).
func convexHull2(pts [][2]float64) [][2]float64 {
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b [2]float64) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	ps = slices.Compact(ps)
	if len(ps) < 3 {
		return ps
	}
	turn := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	hull := make([][2]float64, 0, 2*len(ps))
	for _, p := range ps {
		for len(hull) >= 2 && turn(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	lower := len(hull) + 1
	for i := len(ps) - 2; i >= 0; i-- {
		p := ps[i]
		for len(hull) >= lower && turn(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	return hull[:len(hull)-1]
}

// uvPlacement is where skylinePack put a chart: the texel corner of its content and whether it is turned a quarter turn.
type uvPlacement struct {
	x, y   float64
	turned bool
}

// skylinePack places every chart at density texels per metre in a size x size texture, largest first in the first of three orders that fits them all, each at the bottom-left skyline position that keeps its top lowest, in either orientation, and reports false when one does not fit. A chart's cell is its rectangle rounded up to whole texels plus uvPackPadding, the chart sitting at the cell's far corner, and the cells fill the texture less uvPackPadding at its far edges, so every chart keeps uvPackPadding texels from the border.
func skylinePack(charts []uvPackChart, density float64, size int) ([]uvPlacement, bool) {
	for order := range 3 {
		if pl, ok := skylinePackOrdered(charts, density, size, order); ok {
			return pl, true
		}
	}
	return nil, false
}

// skylinePackOrdered is skylinePack with the cells taken in one order: by longer side (0), shorter side (1) or area (2), largest first, ties by the next key and then input order.
func skylinePackOrdered(charts []uvPackChart, density float64, size, order int) ([]uvPlacement, bool) {
	type cell struct {
		i, w, h int
	}
	cells := make([]cell, len(charts))
	for i, c := range charts {
		cells[i] = cell{i, max(int(math.Ceil(c.w*density)), 1) + uvPackPadding, max(int(math.Ceil(c.h*density)), 1) + uvPackPadding}
	}
	slices.SortStableFunc(cells, func(a, b cell) int {
		ka := [3]int{max(a.w, a.h), min(a.w, a.h), a.w * a.h}
		kb := [3]int{max(b.w, b.h), min(b.w, b.h), b.w * b.h}
		for k := range 3 {
			if c := cmp.Compare(kb[(order+k)%3], ka[(order+k)%3]); c != 0 {
				return c
			}
		}
		return 0
	})
	inner := size - uvPackPadding
	type seg struct{ x, y, w int }
	sky := []seg{{0, 0, inner}}
	// fit is the height a w-wide cell starting at segment i rests at, or -1 when it runs past the right edge.
	fit := func(i, w int) int {
		if sky[i].x+w > inner {
			return -1
		}
		y, left := 0, w
		for j := i; left > 0; j++ {
			y = max(y, sky[j].y)
			left -= sky[j].w
		}
		return y
	}
	out := make([]uvPlacement, len(charts))
	for _, c := range cells {
		bestI, bestY, bestTop, turned := -1, 0, math.MaxInt, false
		for o := range 2 {
			w, h := c.w, c.h
			if o == 1 {
				if w == h {
					break
				}
				w, h = h, w
			}
			for i := range sky {
				y := fit(i, w)
				if y < 0 {
					break
				}
				if top := y + h; top <= inner && top < bestTop {
					bestI, bestY, bestTop, turned = i, y, top, o == 1
				}
			}
		}
		if bestI < 0 {
			return nil, false
		}
		w, h := c.w, c.h
		if turned {
			w, h = h, w
		}
		x := sky[bestI].x
		out[c.i] = uvPlacement{x: float64(x + uvPackPadding), y: float64(bestY + uvPackPadding), turned: turned}
		// The cell's top replaces the skyline over [x, x+w).
		var next []seg
		next = append(next, sky[:bestI]...)
		next = append(next, seg{x, bestY + h, w})
		for j := bestI; j < len(sky); j++ {
			s := sky[j]
			end := s.x + s.w
			if end <= x+w {
				continue
			}
			if s.x < x+w {
				s.w = end - (x + w)
				s.x = x + w
			}
			next = append(next, s)
		}
		// Merge neighbours at one height.
		sky = sky[:0]
		for _, s := range next {
			if n := len(sky); n > 0 && sky[n-1].y == s.y {
				sky[n-1].w += s.w
				continue
			}
			sky = append(sky, s)
		}
	}
	return out, true
}
