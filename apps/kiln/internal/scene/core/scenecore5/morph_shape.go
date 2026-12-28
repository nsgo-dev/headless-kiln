package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// visibleDrawableParts lists the parts of b's visible drawables in drawable order.
func VisibleDrawableParts(b *scenemodel.Built) []scenecore3.DrawablePart {
	var out []scenecore3.DrawablePart
	if b == nil {
		return nil
	}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			out = append(out, scenecore3.DrawablePart{D: d, Pi: pi})
		}
	}
	return out
}

// restVertexMatrices returns, for part p of d, the function giving the matrix that takes vertex v to its rest world position: its node's world matrix for a rigid part, its blended joint matrices for a skinned one, and the identity for a WorldSpace skin.
func RestVertexMatrices(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) func(v int) math3d.Mat4 {
	if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
		wm := d.Node.WorldMatrix()
		return func(int) math3d.Mat4 { return wm }
	}
	if d.Skin.WorldSpace {
		return func(int) math3d.Mat4 { return math3d.Mat4Identity() }
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = scenecore2.SkinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	return func(v int) math3d.Mat4 { return scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm) }
}
