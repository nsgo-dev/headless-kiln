package clispatial

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
)

func init() {
	ClipFlags[animclipedit.ClipDatabase] = []string{"clips", "map"}
	ClipFlags[animclipedit.ClipSearch] = []string{"from", "at", "to", "top", "db", "map"}
}
