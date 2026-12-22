package authormeshdecimate

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SimplifyLockedBorders decimates m as render3d.SimplifyMesh does, to opts.TargetTriangles or else opts.Ratio of its triangles, but locks every vertex on an open border, so modular and terrain tiles decimated apart still meet without cracks. It works around render3d.SimplifyMesh having no border lock (https://github.com/nsgo-dev/nsgo-game/issues/4658); switch to it once that lands. It interpolates UVs, normals and colours along collapsed edges; it has no error bound, so it refuses opts.MaxError.
func SimplifyLockedBorders(m render3d.Mesh, opts render3d.SimplifyOptions) (render3d.Mesh, error) {
	if err := m.Validate(); err != nil {
		return render3d.Mesh{}, err
	}
	if err := opts.Validate(); err != nil {
		return render3d.Mesh{}, err
	}
	if opts.MaxError > 0 {
		return render3d.Mesh{}, fmt.Errorf("%w: locked borders take no error bound", render3d.ErrInvalidSimplifyOptions)
	}
	target := opts.TargetTriangles
	if target <= 0 {
		target = max(int(math.Round(float64(mlodTriCount(&m))*float64(opts.Ratio))), 1)
	}
	out, _ := mlodDecimateMesh(m, target, true, false)
	return out, nil
}
