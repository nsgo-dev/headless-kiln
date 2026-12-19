package animcore

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// retargetIKBlendFrames eases each foot lock in and out over this many frames, as rigik does by default.
const RetargetIKBlendFrames = 3

// RetargetIK turns on Retarget's contact pass, which runs on every written clip with rigik's two-bone solver.
type RetargetIK struct {
	// Feet locks each target foot, while the source foot is planted, to where the source foot stands scaled by the hip scale.
	Feet bool
	// Hands moves the left hand to keep the source's hand-to-hand relationship in the right hand's space, or with Prop each hand to keep its hold on the prop.
	Hands bool
	// KeepContacts writes each foot contact's onset as the footstep_l or footstep_r event clip events -auto-footsteps would add, unless the clip has one within 50 ms.
	KeepContacts bool
	// Prop names a joint both rigs have that the hands hold; a hand above it in the hierarchy keeps its motion and every other hand follows it.
	Prop string
}

// RetargetFeetIK is what the foot pass did to one clip. Slides are the largest horizontal distance a foot travels over one contact, measured against the ground the source foot is planted on, in the target's units.
type RetargetFeetIK struct {
	Contacts       int     `json:"contacts"`
	MaxSlideBefore float64 `json:"maxSlideBefore"`
	MaxSlideAfter  float64 `json:"maxSlideAfter"`
	Events         int     `json:"events,omitempty"`
}

// RetargetHandsIK is what the hand pass did to one clip. Gaps are the largest distance, over every frame, from a moved hand to where the source relationship puts it.
type RetargetHandsIK struct {
	Target       string   `json:"target"`
	Hands        []string `json:"hands"`
	MaxGapBefore float64  `json:"maxGapBefore"`
	MaxGapAfter  float64  `json:"maxGapAfter"`
}

// writeRotationChannels rewrites, from frames, the rotation channel of every joint in joints, adding one where an has none, with each key in the hemisphere of the one before.
func WriteRotationChannels(an *scenecore4.GLBNodeAnimation, frames [][]math3d.Transform, joints []int) {
	for _, j := range joints {
		values := make([]float32, 0, 4*len(frames))
		var prev math3d.Quat
		for k, f := range frames {
			q := f[j].Rot.Norm()
			if k > 0 && prev.Dot(q) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			prev = q
			values = append(values, q.X, q.Y, q.Z, q.W)
		}
		i := slices.IndexFunc(an.Channels, func(c scenecore2.GLBNodeChannel) bool {
			return c.Node == j && c.Path == "rotation" && c.Times == nil
		})
		if i < 0 {
			an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: j, Path: "rotation"})
			i = len(an.Channels) - 1
		}
		an.Channels[i].Values = values
	}
}
