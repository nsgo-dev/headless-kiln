package sceneuvabf

import (
	"math"
	"slices"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvslim"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// lscmProjectCharts cuts m along seams according to seamMode and angleLimitDeg, and along the welded edges in extra, solves Least Squares Conformal Maps (Levy et al. 2002) per disk chart, and returns per-corner UVs scaled to world metres alongside per-triangle chart IDs.
func lscmProjectCharts(m render3d.Mesh, world math3d.Mat4, angleLimitDeg float64, seamMode scenecore.UVSeamMode, extra map[[2]int]bool) ([][2]float64, []int) {
	cornerUV, triChart, _ := UnwrapProjectChartsSeams(m, world, angleLimitDeg, seamMode, extra, false)
	return cornerUV, triChart
}

// UnwrapProjectCharts is lscmProjectCharts that, with abf set, first solves each chart's angles with ABF++ and lays it out from them, falling back to plain LSCM for the charts ABF cannot solve, whose number it returns. An empty seamMode is auto.
func UnwrapProjectCharts(m render3d.Mesh, world math3d.Mat4, angleLimitDeg float64, seamMode scenecore.UVSeamMode, abf bool) ([][2]float64, []int, int) {
	if seamMode == "" {
		seamMode = sceneuvlscm.UVSeamAuto
	}
	return UnwrapProjectChartsSeams(m, world, angleLimitDeg, seamMode, nil, abf)
}

// UnwrapProjectChartsSeams is UnwrapProjectCharts that also cuts the welded edges in extra, as sceneuvlscm.MarkUVSeams returns them; an empty seamMode cuts nothing by angle.
func UnwrapProjectChartsSeams(m render3d.Mesh, world math3d.Mat4, angleLimitDeg float64, seamMode scenecore.UVSeamMode, extra map[[2]int]bool, abf bool) ([][2]float64, []int, int) {
	pos, tri, normals, areas, edges := sceneuvproject.ExtractWeldedMesh(m, world)
	triCount := len(tri)
	if triCount == 0 {
		return nil, nil, 0
	}
	wpos := sceneuvlscm.BuildWeldedPositions(m, pos, tri)
	charts := sceneuvlscm.CutMeshAlongSeamSet(wpos, tri, normals, areas, edges, angleLimitDeg, seamMode, extra)

	cornerUV := make([][2]float64, triCount*3)
	triChart := make([]int, triCount)
	var fallbacks atomic.Int64
	sceneuvslim.Parallel(len(charts), func(ci int) {
		ch := charts[ci]
		var uvs [][2]float64
		if abf {
			uvs = solveABFLayout(ch, normals, areas)
			if uvs == nil {
				fallbacks.Add(1)
			}
		}
		if uvs == nil {
			uvs = solveLSCMChart(ch, normals, areas, nil)
		}
		for lt, gt := range ch.Tris {
			triChart[gt] = ci
			for k := range 3 {
				uv := uvs[ch.LocalTri[lt][k]]
				cornerUV[gt*3+k] = [2]float64{uv[0], -uv[1]} // glTF's V points down
			}
		}
	})
	return cornerUV, triChart, int(fallbacks.Load())
}

// UnwrapDisk lays out one chart given as vertex positions and triangles indexing them, which should form a topological disk: from its ABF++ angles when abf is set, falling back to plain LSCM, reported by fellBack, when ABF does not converge or flips more triangles, and by LSCM otherwise. The UVs are per vertex, in metres; a vertex no triangle uses keeps (0, 0).
func UnwrapDisk(pos [][3]float64, tris [][3]int, abf bool) (uvs [][2]float64, fellBack bool) {
	ch := sceneuvlscm.LscmChart{VertPos: pos, LocalTri: tris, Tris: make([]int, len(tris)), SplitEdges: make(map[[2]int]int, 3*len(tris))}
	normals := make([][3]float64, len(tris))
	areas := make([]float64, len(tris))
	for t, tri := range tris {
		ch.Tris[t] = t
		for k := range 3 {
			a, b := tri[k], tri[(k+1)%3]
			ch.SplitEdges[[2]int{min(a, b), max(a, b)}]++
		}
		n := scenecore3.Cross3(scenecore3.Sub3(pos[tri[1]], pos[tri[0]]), scenecore3.Sub3(pos[tri[2]], pos[tri[0]]))
		if l := scenesculpt.Norm3(n); l > 1e-18 {
			areas[t] = 0.5 * l
			normals[t] = sceneuvproject.UvScale3(n, 1/l)
		}
	}
	if abf {
		if uvs = solveABFLayout(ch, normals, areas); uvs != nil {
			return uvs, false
		}
		fellBack = true
	}
	return solveLSCMChart(ch, normals, areas, nil), fellBack
}

// solveLSCMChart computes conformal UV coordinates (scaled to world metres) for one disk chart: the least squares solution of Lévy et al. (2002) with the two boundary vertices farthest apart held, from the normal equations. The shape of each triangle is the 3D one, or the one its angles describe when angles is not nil.
func solveLSCMChart(ch sceneuvlscm.LscmChart, normals [][3]float64, areas []float64, angles [][3]float64) [][2]float64 {
	n := len(ch.VertPos)
	uvs := make([][2]float64, n)
	if n < 3 || len(ch.Tris) == 0 {
		return uvs
	}

	// Collect boundary vertices (or all vertices as fallback if somehow closed).
	bSet := make(map[int]bool)
	for lt := range len(ch.LocalTri) {
		for k := range 3 {
			a, b := ch.LocalTri[lt][k], ch.LocalTri[lt][(k+1)%3]
			if ch.SplitEdges[[2]int{min(a, b), max(a, b)}] == 1 {
				bSet[a] = true
				bSet[b] = true
			}
		}
	}
	candidates := make([]int, 0, max(len(bSet), 2))
	if len(bSet) >= 2 {
		for v := range bSet {
			candidates = append(candidates, v)
		}
		slices.Sort(candidates)
	} else {
		for v := range n {
			candidates = append(candidates, v)
		}
	}

	// Pick the two farthest candidate vertices in 3D as pins (0,0) and (1,0).
	pinA, pinB := sceneuvlscm.PickFarthestPair(ch.VertPos, candidates)
	if pinA == pinB {
		return sceneuvlscm.FallbackPlanarChartUV(ch, normals, areas)
	}

	tris := make([][3]int32, len(ch.LocalTri))
	rests := make([]sceneuvslim.Rest, len(ch.LocalTri))
	for lt, tri := range ch.LocalTri {
		tris[lt] = [3]int32{int32(tri[0]), int32(tri[1]), int32(tri[2])}
		p0, p1, p2 := ch.VertPos[tri[0]], ch.VertPos[tri[1]], ch.VertPos[tri[2]]
		if angles != nil {
			if l1, x2, y2, _, ok := abfTriangleShape(p0, p1, angles[lt]); ok {
				rests[lt] = sceneuvslim.Rest{L: l1, X: x2, Y: y2}
			}
			continue
		}
		e1, e2 := scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0)
		l1, area2 := scenesculpt.Norm3(e1), scenesculpt.Norm3(scenecore3.Cross3(e1, e2))
		if l1 >= 1e-15 && area2 >= 1e-18 {
			rests[lt] = sceneuvslim.Rest{L: l1, X: sceneuvproject.UvDot3(e2, e1) / l1, Y: area2 / l1}
		}
	}
	uvs = sceneuvslim.Conformal(n, tris, rests, int32(pinA), int32(pinB))

	// Ensure positive orientation and scale chart to world metres for uniform texel density packing.
	var signedUVArea, absUVArea, worldArea float64
	for lt, gt := range ch.Tris {
		u0, u1, u2 := uvs[ch.LocalTri[lt][0]], uvs[ch.LocalTri[lt][1]], uvs[ch.LocalTri[lt][2]]
		sa := 0.5 * ((u1[0]-u0[0])*(u2[1]-u0[1]) - (u1[1]-u0[1])*(u2[0]-u0[0]))
		signedUVArea += sa
		absUVArea += math.Abs(sa)
		worldArea += areas[gt]
	}
	if math.IsNaN(absUVArea) || math.IsInf(absUVArea, 0) || absUVArea <= 1e-18 {
		return sceneuvlscm.FallbackPlanarChartUV(ch, normals, areas)
	}
	if signedUVArea < 0 {
		for i := range uvs {
			uvs[i][1] = -uvs[i][1]
		}
	}
	if worldArea > 0 {
		scale := math.Sqrt(worldArea / absUVArea)
		for i := range uvs {
			uvs[i][0] *= scale
			uvs[i][1] *= scale
		}
	}
	return uvs
}
