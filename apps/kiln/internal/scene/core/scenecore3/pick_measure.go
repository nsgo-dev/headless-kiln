package scenecore3

import (
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// drawableSkinJoints returns the joint count for d if it is skinned.
func DrawableSkinJoints(d *scenemodel.Drawable) int {
	if d == nil || d.Skin == nil {
		return 0
	}
	return len(d.Skin.Joints)
}
