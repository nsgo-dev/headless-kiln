package sceneuvabf

import (
	"math"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvslim"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SlimProjectCharts lays m out in charts with as little stretch as possible and no triangle turned over, in world metres. With the auto seam mode, or none named, it cuts creases above angleLimitDeg and the welded edges in extra, and then as much more as it takes for every chart to have an L² stretch of at most maxStretch and lie nowhere over itself. With the others it cuts only what they and extra say, and what opens a chart into a disk; the last result counts the charts of those it had to lay out by LSCM, turned triangles and all.
func SlimProjectCharts(m render3d.Mesh, world math3d.Mat4, angleLimitDeg float64, seamMode scenecore.UVSeamMode, extra map[[2]int]bool, maxStretch float64) ([][2]float64, []int, int) {
	pos, tri, normals, areas, edges := sceneuvproject.ExtractWeldedMesh(m, world)
	if len(tri) == 0 {
		return nil, nil, 0
	}
	wpos := sceneuvlscm.BuildWeldedPositions(m, pos, tri)
	cornerUV := make([][2]float64, 3*len(tri))
	triChart := make([]int, len(tri))
	put := func(t, k int, uv [2]float64) { cornerUV[3*t+k] = [2]float64{uv[0], -uv[1]} } // glTF's V points down
	if seamMode != sceneuvlscm.UVSeamAuto {
		charts := sceneuvlscm.CutMeshAlongSeamSet(wpos, tri, normals, areas, edges, angleLimitDeg, seamMode, extra)
		var fallbacks atomic.Int64
		sceneuvslim.Parallel(len(charts), func(ci int) {
			ch := charts[ci]
			uv, ok := slimLayout(ch)
			if !ok {
				uv = solveLSCMChart(ch, normals, areas, nil)
				fallbacks.Add(1)
			}
			for lt, gt := range ch.Tris {
				triChart[gt] = ci
				for k := range 3 {
					put(gt, k, uv[ch.LocalTri[lt][k]])
				}
			}
		})
		return cornerUV, triChart, int(fallbacks.Load())
	}

	// Triangles that welding left without an area take the UVs of what they lie on.
	var solid [][3]int32
	var from, flat []int
	for t, v := range tri {
		if v[0] == v[1] || v[1] == v[2] || v[2] == v[0] {
			flat = append(flat, t)
			continue
		}
		solid = append(solid, [3]int32{int32(v[0]), int32(v[1]), int32(v[2])})
		from = append(from, t)
	}
	cosLimit := math.Cos(angleLimitDeg * math.Pi / 180)
	surface := sceneuvslim.NewSurface(wpos, solid, func(a, b, t, o int32) sceneuvslim.Join {
		s, r := from[t], from[o]
		switch {
		case extra[[2]int{int(a), int(b)}]:
			return sceneuvslim.Cut
		case areas[s] > 1e-18 && areas[r] > 1e-18 && sceneuvproject.UvDot3(normals[s], normals[r]) < cosLimit:
			return sceneuvslim.Crease
		}
		return sceneuvslim.Joined
	})
	charts := surface.Charts(maxStretch)
	for ci, c := range charts {
		for i, f := range c.Faces {
			t := from[f]
			triChart[t] = ci
			for k := range 3 {
				put(t, k, c.UV[c.Tris[i][k]])
			}
		}
	}
	if len(flat) > 0 {
		corner := make([]int, len(wpos))
		for i := range corner {
			corner[i] = -1
		}
		for _, t := range from {
			for k, v := range tri[t] {
				if corner[v] < 0 {
					corner[v] = 3*t + k
				}
			}
		}
		for _, t := range flat {
			for _, v := range tri[t] {
				if c := corner[v]; c >= 0 {
					triChart[t] = triChart[c/3]
					cornerUV[3*t], cornerUV[3*t+1], cornerUV[3*t+2] = cornerUV[c], cornerUV[c], cornerUV[c]
					break
				}
			}
		}
	}
	return cornerUV, triChart, 0
}

// slimLayout lays ch out with the least stretch, or reports false when neither LSCM nor a circle gives it a start without a turned triangle.
func slimLayout(ch sceneuvlscm.LscmChart) ([][2]float64, bool) {
	tris := make([][3]int32, len(ch.LocalTri))
	rests := make([]sceneuvslim.Rest, len(tris))
	for t, v := range ch.LocalTri {
		tris[t] = [3]int32{int32(v[0]), int32(v[1]), int32(v[2])}
		rests[t] = sceneuvslim.RestOf(ch.VertPos[v[0]], ch.VertPos[v[1]], ch.VertPos[v[2]])
	}
	uv, ok := sceneuvslim.Start(ch.VertPos, tris, rests, sceneuvslim.Loops(len(ch.VertPos), tris))
	if ok {
		sceneuvslim.New(len(uv), tris, rests, nil).Minimize(uv, slimSteps, nil)
	}
	return uv, ok
}

// slimSteps bounds the steps slimLayout takes.
const slimSteps = 100
