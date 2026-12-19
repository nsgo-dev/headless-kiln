package scenecore

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// skinnedRestMesh returns a copy of the skinned part p of d with its positions and normals at their rest world pose, the way the renderer places them, and the winding of the triangles a mirroring rest matrix reverses put back, caching each skin's rest joint matrices in jms; it reports false for a rigid part, which the caller places with its node's world matrix.
func SkinnedRestMesh(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) (render3d.Mesh, bool) {
	if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
		return render3d.Mesh{}, false
	}
	if d.Skin.WorldSpace {
		return p.Mesh, true
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = scenecore2.SkinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	m := scenecore2.CloneMesh(p.Mesh)
	hasN := len(m.Normals) == len(m.Positions)
	mats := make([]math3d.Mat4, len(m.Positions))
	for v, pos := range m.Positions {
		var n math3d.Vec3
		if hasN {
			n = m.Normals[v]
		}
		sp, sn := render3d.SkinVertex(pos, n, p.Skin.Joints[v], p.Skin.Weights[v], jm)
		m.Positions[v] = sp
		if hasN {
			m.Normals[v] = sn
		}
		mats[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
	}
	// A mirroring rest matrix reverses the triangles it maps, as a mirroring node does, so their winding is put back to agree with the normals.
	if flip := scenecore5.MirroredTriangles(m, mats); flip != nil {
		scenecore2.FlipTriangles(&m, flip)
	}
	return m, true
}
