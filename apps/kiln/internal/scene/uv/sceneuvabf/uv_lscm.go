package sceneuvabf

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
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
	fallbacks := 0
	for ci, ch := range charts {
		var uvs [][2]float64
		if abf {
			uvs = solveABFLayout(ch, normals, areas)
			if uvs == nil {
				fallbacks++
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
	}
	return cornerUV, triChart, fallbacks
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

// solveLSCMChart computes conformal UV coordinates (scaled to world metres) for
// one disk chart by assembling the sparse SPD normal equations A^T A x = A^T b
// from Levy et al. (2002) and solving with Jacobi-preconditioned Conjugate Gradient.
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

	// Assign free variable indices: free vertex v -> (2*idx, 2*idx+1).
	freeIdx := make([]int, n)
	nFree := 0
	for v := range n {
		if v == pinA || v == pinB {
			freeIdx[v] = -1
		} else {
			freeIdx[v] = nFree
			nFree++
		}
	}
	dim := 2 * nFree

	// Sparse row accumulator for M = A^T A and rhs = A^T b.
	rows := make([]map[int]float64, dim)
	for i := range rows {
		rows[i] = make(map[int]float64, 12)
	}
	rhs := make([]float64, dim)

	type term struct {
		idx int
		val float64
	}
	addRow := func(terms []term, bVal float64) {
		for _, t1 := range terms {
			rhs[t1.idx] += t1.val * bVal
			row := rows[t1.idx]
			for _, t2 := range terms {
				row[t2.idx] += t1.val * t2.val
			}
		}
	}

	var tBuf1 [6]term
	var tBuf2 [6]term
	for lt := range len(ch.LocalTri) {
		v0, v1, v2 := ch.LocalTri[lt][0], ch.LocalTri[lt][1], ch.LocalTri[lt][2]
		p0, p1, p2 := ch.VertPos[v0], ch.VertPos[v1], ch.VertPos[v2]
		var l1, x2, y2, area2 float64
		if angles != nil {
			var ok bool
			if l1, x2, y2, area2, ok = abfTriangleShape(p0, p1, angles[lt]); !ok {
				continue
			}
		} else {
			e1 := scenecore3.Sub3(p1, p0)
			e2 := scenecore3.Sub3(p2, p0)
			l1 = scenesculpt.Norm3(e1)
			if l1 < 1e-15 {
				continue
			}
			xAxis := sceneuvproject.UvScale3(e1, 1.0/l1)
			nVec := scenecore3.Cross3(e1, e2)
			area2 = scenesculpt.Norm3(nVec)
			if area2 < 1e-18 {
				continue
			}
			yAxis := scenecore3.Cross3(sceneuvproject.UvScale3(nVec, 1.0/area2), xAxis)
			x2 = sceneuvproject.UvDot3(e2, xAxis)
			y2 = sceneuvproject.UvDot3(e2, yAxis)
		}

		// Local triangle coordinates: (0,0), (l1,0), (x2,y2).
		dx := [3]float64{x2 - l1, -x2, l1}
		dy := [3]float64{-y2, y2, 0}
		s := 1.0 / math.Sqrt(2.0*area2)

		verts := [3]int{v0, v1, v2}
		n1, n2 := 0, 0
		b1, b2 := 0.0, 0.0
		for k := range 3 {
			v := verts[k]
			cdx := s * dx[k]
			cdy := s * dy[k]
			if v == pinA {
				// pinA = (0, 0): contributes 0 to RHS.
				continue
			}
			if v == pinB {
				// pinB = (1, 0): u = 1, v = 0 -> move c*u to RHS as -c*1.
				b1 -= cdy
				b2 -= cdx
				continue
			}
			uIdx := 2 * freeIdx[v]
			vIdx := uIdx + 1
			// r1 = sum(cdy * u - cdx * v) = b1
			if cdy != 0 {
				tBuf1[n1] = term{idx: uIdx, val: cdy}
				n1++
			}
			if cdx != 0 {
				tBuf1[n1] = term{idx: vIdx, val: -cdx}
				n1++
			}
			// r2 = sum(cdx * u + cdy * v) = b2
			if cdx != 0 {
				tBuf2[n2] = term{idx: uIdx, val: cdx}
				n2++
			}
			if cdy != 0 {
				tBuf2[n2] = term{idx: vIdx, val: cdy}
				n2++
			}
		}
		if n1 > 0 {
			addRow(tBuf1[:n1], b1)
		}
		if n2 > 0 {
			addRow(tBuf2[:n2], b2)
		}
	}

	uvs[pinA] = [2]float64{0, 0}
	uvs[pinB] = [2]float64{1, 0}
	if dim > 0 {
		csr := sceneuvlscm.BuildCSR(rows)
		x := sceneuvlscm.SolvePCG(csr, rhs, 1e-7, max(2000, 4*dim))
		for v := range n {
			fi := freeIdx[v]
			if fi >= 0 {
				uvs[v] = [2]float64{x[2*fi], x[2*fi+1]}
			}
		}
	}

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
