package scenecore6

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// posedVertexMatrices returns, for part pi of d at the scene's current pose, the world-space transform matrix for each vertex v:
// for skinned parts, the blended joint matrix sum_k w_k * J_k * IBM_k (via Skin.JointMatrices); for rigid parts, d.Node.WorldMatrix().
func PosedVertexMatrices(d *scenemodel.Drawable, pi int, jms map[*scenemodel.Skin][]math3d.Mat4) func(v int) math3d.Mat4 {
	if !scenecore5.SkinnedPart(d, pi) {
		wm := d.Node.WorldMatrix()
		return func(int) math3d.Mat4 { return wm }
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = d.Skin.JointMatrices(nil, nil)
		jms[d.Skin] = jm
	}
	p := &d.Parts[pi]
	return func(v int) math3d.Mat4 { return scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm) }
}
