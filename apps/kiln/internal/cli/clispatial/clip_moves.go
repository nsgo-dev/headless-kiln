package clispatial

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
)

func init() {
	travel := []string{"map", "cycles", "stride", "travel-speed", "in-place"}
	ClipFlags[animbvh.GaitSwim] = append(slices.Clone(travel), "water-height", "stroke")
	ClipFlags[animbvh.GaitTread] = []string{"map", "duration", "water-height"}
	ClipFlags[animbvh.GaitCrawl] = slices.Clone(travel)
	ClipFlags[animbvh.GaitProne] = slices.Clone(travel)
	for _, kind := range animbvh.HeldKinds {
		ClipFlags[kind] = append(slices.Clone(travel), "cadence", "step-height", "load")
	}
	ClipGenerated = append(ClipGenerated, animbvh.MoveKinds...)
	ClipGenerated = append(ClipGenerated, animbvh.HeldKinds...)
}
