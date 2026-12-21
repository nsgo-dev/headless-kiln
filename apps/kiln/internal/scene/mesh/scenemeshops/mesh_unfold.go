package scenemeshops

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// UnwrapCADUVs gives every part of b, a built CAD model, packed, non-overlapping UV charts for a texture of DefaultUVSize texels, growing it up to MaxCADUVSize while they do not fit, unfolding curved faces where that serves them better than planar charts, as kiln cad gives its .glb output, and computes glTF tangents on parts whose material carries a normal map.
func UnwrapCADUVs(b *scenemodel.Built) (scenemesh.MeshProcessReport, error) {
	rep, err := ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: scenemesh.DefaultUVSize, UnwrapAtlasMax: scenemesh.MaxCADUVSize, UnwrapUnfold: true, UnwrapAllowTextured: true})
	if err != nil {
		return rep, err
	}
	if err := EnsureNormalTangents(b); err != nil {
		return rep, err
	}
	return rep, nil
}

// EnsureNormalTangents computes glTF tangent frames for every part in b whose material carries a normal map and whose mesh has UVs but lacks tangents.
func EnsureNormalTangents(b *scenemodel.Built) error {
	if b == nil {
		return nil
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if p.Material.NormalTexture == nil || n == 0 || len(p.Mesh.UVs) != n || len(p.Mesh.Tangents) == n {
				continue
			}
			if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
				return err
			}
		}
	}
	return nil
}
