package scenehaircardgen

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

func NewScalpFromTriangles(verts [][3]float64, tris [][3]int32) (*scenescatter.ScalpSurface, error) {
	if len(verts) == 0 || len(tris) == 0 {
		return nil, errors.New("scene: head mesh has no triangles")
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range verts {
		for a := range 3 {
			lo[a] = min(lo[a], v[a])
			hi[a] = max(hi[a], v[a])
		}
	}
	center := [3]float64{
		0.5 * (lo[0] + hi[0]),
		0.5 * (lo[1] + hi[1]),
		0.5 * (lo[2] + hi[2]),
	}
	radii := [3]float64{
		max(0.5*(hi[0]-lo[0]), 1e-4),
		max(0.5*(hi[1]-lo[1]), 1e-4),
		max(0.5*(hi[2]-lo[2]), 1e-4),
	}

	bvhTris := make([][3][3]float64, 0, len(tris))
	triNormals := make([][3]float64, 0, len(tris))
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
		l := scenescatter.HcLen(n)
		if l < 1e-12 {
			continue
		}
		n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
		triCent := [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
		if scenecore3.Dot3(n, scenecore3.Sub3(triCent, center)) < 0 {
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		bvhTris = append(bvhTris, [3][3]float64{a, b, c})
		triNormals = append(triNormals, n)
	}
	if len(bvhTris) == 0 {
		return nil, errors.New("scene: head mesh has only degenerate triangles")
	}

	return &scenescatter.ScalpSurface{
		Custom:     true,
		Center:     center,
		Radii:      radii,
		MeanR:      (radii[0] + radii[1] + radii[2]) / 3.0,
		MaxR:       max(radii[0], max(radii[1], radii[2])),
		Lo:         lo,
		Hi:         hi,
		Bvh:        scenecore8.NewSurfaceBVH(bvhTris),
		TriNormals: triNormals,
	}, nil
}
