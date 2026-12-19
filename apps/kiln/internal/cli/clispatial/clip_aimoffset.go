package clispatial

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
)

// clipAimOffset is the clip operation that writes an aim offset's yaw and pitch pose grid.
const ClipAimOffset = "aimoffset"

func init() {
	ClipFlags[ClipAimOffset] = []string{"yaw", "pitch", "chain", "weights", "ref", "engine", "map"}
}

type AimOffsetReport struct {
	animimport.AimOffsetReport
	Engine string `json:"engine"`
	// GraphMaxErrorDeg is the largest aim error NSGo Game's anim3d plays the written graph with, at the grid's samples.
	GraphMaxErrorDeg *float64 `json:"graphMaxErrorDeg,omitempty"`
}
