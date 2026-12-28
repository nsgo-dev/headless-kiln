package scenescatter

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sceneWorldBounds is scenemodel.Built.WorldBounds with skinned drawables measured exactly at their current pose through their joints, as Inspect measures each drawable: upstream measures a glTF-skinned part's bind-space mesh through its mesh node's matrix, which glTF skinning ignores, so it misses a posed glTF skin, and bounds an envelope skin conservatively. The shadow checks keep upstream's bounds, which the renderer fits its shadow map to.
func SceneWorldBounds(b *scenemodel.Built) (math3d.AABB, bool) {
	skinned := false
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && Shown(d.Node) && scenecore6.DrawableSkinned(d) {
			skinned = true
			break
		}
	}
	if !skinned {
		return b.WorldBounds()
	}
	bounds := math3d.AABBEmpty()
	have := false
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !Shown(d.Node) {
			continue
		}
		if db := DrawableBounds(d); !db.Empty() {
			bounds = bounds.Union(db)
			have = true
		}
	}
	for _, t := range b.TerrainList {
		if t == nil || t.Node == nil || t.Heightmap == nil || !Shown(t.Node) {
			continue
		}
		if tb := t.Heightmap.Bounds(); !tb.Empty() {
			bounds = bounds.Union(tb.Transform(t.Node.WorldMatrix()))
			have = true
		}
	}
	return bounds, have
}
