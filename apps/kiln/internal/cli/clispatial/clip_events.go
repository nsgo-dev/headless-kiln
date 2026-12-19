package clispatial

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
)

func init() {
	ClipFlags[animimport.ClipEvents] = []string{"clip", "list", "add", "remove", "clear", "shift", "auto-footsteps", "feet", "map", "export", "curves", "sync-markers", "sync-group"}
	ClipFlags[animimport.ClipBlend2D] = []string{"clips", "duration"}
}
