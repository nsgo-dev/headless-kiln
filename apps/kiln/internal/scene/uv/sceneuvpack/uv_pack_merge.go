package sceneuvpack

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// uvMergeGridCells is how many grid cells mergeOverlappingCharts lays across the longer side of all islands' UV bounds to find overlapping triangles.
const uvMergeGridCells = 256

// mergeOverlappingCharts joins islands whose UV triangles share inside area, across parts too, into one chart each, as Blender's Pack Islands does with Merge Overlapping: islands an artist stacked on purpose, such as mirrored halves or repeated bolts, then move as one and keep sharing their texels. A merged chart takes one scale for all its islands, the square root of their summed world area over their summed UV area, so they stay stacked, and its area is its largest island's, as the rest reuse those texels. Islands that only touch along an edge or at a corner stay apart. It reads the meshes' current UVs, so it must run before anything rewrites them, and returns the charts unchanged with 0 when no islands overlap; otherwise it returns the new charts and how many islands were merged into others. Its order depends only on the inputs.
func mergeOverlappingCharts(meshes []*render3d.Mesh, pos [][][3]float64, charts []UvPackChart, allowRotate bool) ([]UvPackChart, int) {
	if len(charts) < 2 {
		return charts, 0
	}
	// owner[part][vertex] is the chart a vertex belongs to, or -1.
	owner := make([][]int32, len(meshes))
	for pi, m := range meshes {
		owner[pi] = make([]int32, len(m.Positions))
		for i := range owner[pi] {
			owner[pi][i] = -1
		}
	}
	for ci, c := range charts {
		for k, v := range c.Verts {
			owner[c.partOf(k)][v] = int32(ci)
		}
	}

	type uvTri struct {
		chart int32
		part  int
		v     [3]int
		uv    [3][2]float64
	}
	var tris []uvTri
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for pi, m := range meshes {
		nt := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			nt = len(m.Indices) / 3
		}
		for t := range nt {
			var vs [3]int
			for k := range 3 {
				if len(m.Indices) > 0 {
					vs[k] = int(m.Indices[3*t+k])
				} else {
					vs[k] = 3*t + k
				}
			}
			ci := owner[pi][vs[0]]
			if ci < 0 {
				continue
			}
			var uv [3][2]float64
			for k, v := range vs {
				uv[k] = [2]float64{float64(m.UVs[v].X), float64(m.UVs[v].Y)}
				x0, y0 = min(x0, uv[k][0]), min(y0, uv[k][1])
				x1, y1 = max(x1, uv[k][0]), max(y1, uv[k][1])
			}
			tris = append(tris, uvTri{chart: ci, part: pi, v: vs, uv: uv})
		}
	}
	extent := max(x1-x0, y1-y0)
	if len(tris) == 0 || !(extent > 0) {
		return charts, 0
	}

	parent := make([]int32, len(charts))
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
	scale := uvMergeGridCells / extent
	var grid scenemesh.UnfoldGrid
	gridChart := []int32{}
	for _, t := range tris {
		var p [3][2]float64
		for k := range 3 {
			p[k] = [2]float64{(t.uv[k][0] - x0) * scale, (t.uv[k][1] - y0) * scale}
		}
		a := (p[1][0]-p[0][0])*(p[2][1]-p[0][1]) - (p[1][1]-p[0][1])*(p[2][0]-p[0][0])
		if math.Abs(a) < 1e-9 {
			continue
		}
		if a < 0 {
			p[1], p[2] = p[2], p[1]
		}
		gx0, gy0, gx1, gy1 := grid.Span(p)
		grid.Calls++
		for gx := gx0; gx <= gx1; gx++ {
			for gy := gy0; gy <= gy1; gy++ {
				for _, id := range grid.Cells[[2]int{gx, gy}] {
					if grid.Seen[id] == grid.Calls {
						continue
					}
					grid.Seen[id] = grid.Calls
					ra, rb := find(t.chart), find(gridChart[id])
					if ra == rb || !scenemesh.TrianglesOverlap(p, grid.Tris[id]) {
						continue
					}
					parent[max(ra, rb)] = min(ra, rb)
				}
			}
		}
		grid.Add(p)
		gridChart = append(gridChart, t.chart)
	}

	group := make([]int, len(charts))
	var roots []int32
	rootIndex := map[int32]int{}
	for ci := range charts {
		r := find(int32(ci))
		gi, ok := rootIndex[r]
		if !ok {
			gi = len(roots)
			rootIndex[r] = gi
			roots = append(roots, r)
		}
		group[ci] = gi
	}
	merged := len(charts) - len(roots)
	if merged == 0 {
		return charts, 0
	}

	uvArea := make([]float64, len(charts))
	worldArea := make([]float64, len(charts))
	for _, t := range tris {
		a, b, c := t.uv[0], t.uv[1], t.uv[2]
		uvArea[t.chart] += 0.5 * math.Abs((b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]))
		pp := pos[t.part]
		worldArea[t.chart] += 0.5 * scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(pp[t.v[1]], pp[t.v[0]]), scenecore3.Sub3(pp[t.v[2]], pp[t.v[0]])))
	}

	out := make([]UvPackChart, len(roots))
	members := make([][]int, len(roots))
	for ci := range charts {
		members[group[ci]] = append(members[group[ci]], ci)
	}
	for gi, ms := range members {
		if len(ms) == 1 {
			out[gi] = charts[ms[0]]
			continue
		}
		sumUV, sumWorld, maxUV := 0.0, 0.0, 0.0
		for _, ci := range ms {
			sumUV += uvArea[ci]
			sumWorld += worldArea[ci]
			maxUV = max(maxUV, uvArea[ci])
		}
		s := 0.0
		if sumUV > 1e-18 && sumWorld > 0 {
			s = math.Sqrt(sumWorld / sumUV)
		}
		g := UvPackChart{Part: charts[ms[0]].Part}
		var pts [][2]float64
		for _, ci := range ms {
			c := charts[ci]
			for k, v := range c.Verts {
				p := c.partOf(k)
				g.Verts = append(g.Verts, v)
				g.vparts = append(g.vparts, p)
				uv := meshes[p].UVs[v]
				pts = append(pts, [2]float64{float64(uv.X) * s, float64(uv.Y) * s})
			}
		}
		g.Area = maxUV * s * s
		if allowRotate {
			g.Pts, g.W, g.H = OrientMinRect(pts)
		} else {
			g.Pts, g.W, g.H = TranslateToOrigin(pts)
		}
		out[gi] = g
	}
	return out, merged
}

// JoinPartCharts joins the charts of one island that spans several parts into one chart, keeping each vertex's part, with Part the first chart's; their points must share one frame.
func JoinPartCharts(charts []UvPackChart) UvPackChart {
	if len(charts) == 1 {
		return charts[0]
	}
	g := UvPackChart{Part: charts[0].Part}
	for _, c := range charts {
		for k, v := range c.Verts {
			g.Verts = append(g.Verts, v)
			g.vparts = append(g.vparts, c.partOf(k))
			g.Pts = append(g.Pts, c.Pts[k])
		}
		g.Area += c.Area
	}
	return g
}
