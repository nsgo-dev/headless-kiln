package scenescatter

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SubjectBounds is TargetBounds for orbiting a whole scene: with objectID empty it leaves out every drawable whose world bounds are flat along an axis (at most FlatY thick), such as the floor kiln import lays under a model, a ground plane, a wall or a backdrop, so the stage does not set the framing. It falls back to TargetBounds when nothing else is visible or objectID names an object.
func SubjectBounds(b *scenemodel.Built, objectID string) (math3d.AABB, bool, error) {
	if b == nil || objectID != "" {
		return scenecore8.TargetBounds(b, objectID)
	}
	var box math3d.AABB
	have := false
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		lb, ok := scenecore7.DrawableWorldBounds(d)
		if !ok || flatBounds(lb) {
			continue
		}
		if have {
			box = box.Union(lb)
		} else {
			box, have = lb, true
		}
	}
	if !have {
		return scenecore8.TargetBounds(b, "")
	}
	return box, true, nil
}

// IsStage reports that d's world bounds are flat along an axis (at most FlatY thick), as SubjectBounds leaves out of a scene's subject: a floor, ground plane, wall or backdrop.
func IsStage(d *scenemodel.Drawable) bool {
	lb, ok := scenecore7.DrawableWorldBounds(d)
	return ok && flatBounds(lb)
}

func flatBounds(b math3d.AABB) bool {
	s := b.Size()
	return min(s.X, s.Y, s.Z) <= FlatY
}
