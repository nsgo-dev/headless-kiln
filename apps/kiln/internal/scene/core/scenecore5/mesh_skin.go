package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// mirroredTriangles returns, for every triangle of m, whether the rest matrices mats (one per vertex) mirror it, so its winding no longer agrees with its normals once it is mapped through them: the sum of its corners' 3x3 determinants is negative. It returns nil when no triangle is mirrored.
func MirroredTriangles(m render3d.Mesh, mats []math3d.Mat4) []bool {
	indexed := len(m.Indices) >= 3
	tris := scenecore2.TriangleCount(m)
	var out []bool
	for t := range tris {
		var det float64
		for k := range 3 {
			v := t*3 + k
			if indexed {
				v = int(m.Indices[v])
			}
			det += float64(scenecore1.Mat3Det(mats[v]))
		}
		if det < 0 {
			if out == nil {
				out = make([]bool, tris)
			}
			out[t] = true
		}
	}
	return out
}
