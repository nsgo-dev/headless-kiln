package scenemeshops

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// UnwrapCADUVs gives every part of b, a built CAD model, packed, non-overlapping UV charts for a texture of DefaultUVSize texels, growing it up to MaxCADUVSize while they do not fit, unfolding curved faces where that serves them better than planar charts, as kiln cad gives its .glb output. CAD materials sample no textures, so the UVs change nothing the model draws.
func UnwrapCADUVs(b *scenemodel.Built) (scenemesh.MeshProcessReport, error) {
	return ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: scenemesh.DefaultUVSize, UnwrapAtlasMax: scenemesh.MaxCADUVSize, UnwrapUnfold: true})
}
