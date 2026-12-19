package animcore

// ClipImport is what an engine's importer needs to play a clip as it was authored: whether it loops, how its root moves and how its keys interpolate.
type ClipImport struct {
	// Loop is whether the clip's last pose is its first, travel and heading aside, as rootmotion's loop check or, without a hips bone, the loop seam check measures it.
	Loop bool `json:"loop"`
	// RootMotion is how the hips travel over the clip, nil when rootmotion finds no hips or root bone to follow.
	RootMotion *ClipRootMotion `json:"rootMotion,omitempty"`
	// Interpolation is STEP when every channel holds its keys, else LINEAR.
	Interpolation string `json:"interpolation"`
}

// ClipRootMotion is how the root travels over a clip, read from rootmotion's analysis of its hips.
type ClipRootMotion struct {
	// Bone is the hips or root bone rootmotion follows.
	Bone string `json:"bone"`
	// MovesXZ, MovesY and Turns say whether the clip ends away from where it starts on the ground, at another height, or facing another way.
	MovesXZ bool `json:"movesXZ"`
	MovesY  bool `json:"movesY"`
	Turns   bool `json:"turns"`
	// NetDisplacement is the hips' travel from the first frame to the last in metres, and TotalYawDeg their turn.
	NetDisplacement [3]float64 `json:"netDisplacement"`
	TotalYawDeg     float64    `json:"totalYawDeg"`
	AvgSpeedXZ      float64    `json:"avgSpeedXZ"`
	// OnRootBone is whether the clip keys the ground root bone above the hips, which then carries its travel, rather than leaving the travel on the hips.
	OnRootBone bool `json:"onRootBone,omitempty"`
}

// Moves is whether an engine has root motion to extract from the clip.
func (r *ClipRootMotion) Moves() bool { return r != nil && (r.MovesXZ || r.MovesY || r.Turns) }
