package authorcore

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// generateGLTFAwareTangents computes MikkTSpace tangents in glTF's convention, the one NSGo Game shades normal maps with.
func GenerateGLTFAwareTangents(m *render3d.Mesh) error {
	return scenemesh.MikkTSpaceTangents(m)
}
