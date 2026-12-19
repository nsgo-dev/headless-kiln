package clispatial

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// clipLocomotion are the clip operations that generate locomotion transitions.
var ClipLocomotion = []string{animcore.GaitTurn, animcore.GaitStart, animcore.GaitStop, animcore.GaitPivot}

func init() {
	// A start, stop or pivot takes the gait's shape flags so it meets the walk or run generated with the same ones.
	shape := []string{"map", "stride", "travel-speed", "cadence", "step-height", "bounce", "arm-swing", "foot-roll", "flat-feet", "sway"}
	ClipFlags[animcore.GaitTurn] = []string{"map", "angle", "steps", "from", "sway"}
	ClipFlags[animcore.GaitStart] = append([]string{"from", "to"}, shape...)
	ClipFlags[animcore.GaitStop] = append([]string{"from", "to"}, shape...)
	ClipFlags[animcore.GaitPivot] = append([]string{"gait", "angle", "steps"}, shape...)
}

// transitionReport is one transition clip and what generated it.
type TransitionReport struct {
	Clip string `json:"clip"`
	animcore.GaitReport
}
