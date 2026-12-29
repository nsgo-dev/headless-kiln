package scenecore2

import "math"

// frameSlack is how far a clip's length may lie from a whole number of frames, in frames, and still count as one: a glTF clip's length is a float32 of seconds and reports round theirs to the microsecond, so 23 frames at 30 fps read back as 22.9999995.
const frameSlack = 1e-3

// slackOf is frameSlack, or for a clip so long that a float32 of seconds is coarser than that, its rounding at that length.
func slackOf(frames float64) float64 { return math.Max(frameSlack, math.Abs(frames)*1.2e-7) }

// WholeFrames reports whether seconds is a whole number of frames at fps, within the rounding of a stored clip length.
func WholeFrames(seconds, fps float64) bool {
	f := seconds * fps
	return math.Abs(f-math.Round(f)) <= slackOf(f)
}

// FramesWithin is the number of whole frame steps at fps that fit in seconds, a step that ends on seconds within the rounding of a stored clip length included. The last step's time may lie that rounding past seconds, so clamp sample times to the clip.
func FramesWithin(seconds, fps float64) int {
	f := seconds * fps
	return int(math.Floor(f + slackOf(f)))
}

// FramesCovering is the number of frame steps at fps it takes to reach seconds, a step that ends on seconds within the rounding of a stored clip length being the last.
func FramesCovering(seconds, fps float64) int {
	f := seconds * fps
	return int(math.Ceil(f - slackOf(f)))
}
