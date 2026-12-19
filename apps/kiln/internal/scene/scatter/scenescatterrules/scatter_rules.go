package scenescatterrules

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
)

func AppendTrianglePrims(out []scenescatter.ScatterZonePrim, wm sceneworldmesh.WorldMesh, margin float64) []scenescatter.ScatterZonePrim {
	for _, t := range wm.Tris {
		a, b, c := wm.Verts[t[0]], wm.Verts[t[1]], wm.Verts[t[2]]
		out = append(out, scenescatter.NewScatterPolyPrim([][2]float64{{a[0], a[2]}, {b[0], b[2]}, {c[0], c[2]}}, margin))
	}
	return out
}
