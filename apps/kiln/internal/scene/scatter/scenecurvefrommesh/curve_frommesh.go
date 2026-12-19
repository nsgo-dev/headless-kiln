package scenecurvefrommesh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
)

// selectMeshCurveEdges returns the selected undirected edges of wm, each as (low, high) vertex indices, sorted.
func SelectMeshCurveEdges(wm sceneworldmesh.WorldMesh, mode string, sharpDeg float64) [][2]int32 {
	faces := make(map[[2]int32][]int, len(wm.Tris)*3/2)
	for ti, t := range wm.Tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			faces[[2]int32{a, b}] = append(faces[[2]int32{a, b}], ti)
		}
	}
	cosLimit := math.Cos(sharpDeg * math.Pi / 180)
	var out [][2]int32
	for e, fs := range faces {
		switch {
		case len(fs) == 1:
			out = append(out, e)
		case mode == scenescatter.MeshCurveEdgesSharp && len(fs) > 2:
			out = append(out, e)
		case mode == scenescatter.MeshCurveEdgesSharp && len(fs) == 2:
			n0, ok0 := meshCurveFaceNormal(wm, fs[0])
			n1, ok1 := meshCurveFaceNormal(wm, fs[1])
			// A small epsilon keeps an exact right angle selected at -from-mesh-angle 90.
			if ok0 && ok1 && scenescatter.CVecDot(n0, n1) <= cosLimit+1e-9 {
				out = append(out, e)
			}
		}
	}
	slices.SortFunc(out, func(a, b [2]int32) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	return out
}

func meshCurveFaceNormal(wm sceneworldmesh.WorldMesh, ti int) ([3]float64, bool) {
	t := wm.Tris[ti]
	a, b, c := wm.Verts[t[0]], wm.Verts[t[1]], wm.Verts[t[2]]
	u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	v := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	n := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	l := math.Sqrt(scenescatter.CVecDot(n, n))
	if l < 1e-12 {
		return n, false
	}
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}, true
}
