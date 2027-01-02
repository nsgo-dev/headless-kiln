package animcore

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// relaxedCurl is how far a hand at rest curls its fingers toward a fist: a hanging hand's fingers fall loosely bent.
const RelaxedCurl = 0.3

// detailState is what the detail layer poses at one time: each hand's curl toward a fist ([0] the left; below 0 the hand opens and spreads its fingers) and its wrist's swing back from the forearm in radians, the eyes' turn to the rig's left and up in radians, the jaw's opening in radians and the eyelids' blink from 0 to 1.
type DetailState struct {
	Hand, Wrist [2]float64 `json:"-" yaml:"-" xml:"-"`
	Yaw, Pitch  float64    `json:"-" yaml:"-" xml:"-"`
	Jaw, Blink  float64
}

// handRig is one hand's wrist and fingers, lower its forearm and hang the arm's rest correction, whose frame the wrist swings in. along runs from the wrist to the middle finger's knuckle, across from the little finger's knuckle to the index finger's, and palm out of the palm, all unit and in rest model space; they are zero when the hand has no fingers.
type HandRig struct {
	Hand, Lower         int `json:"-" yaml:"-" xml:"-"`
	Hang                math3d.Quat
	Along, Across, Palm math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Fingers             []FingerRig
}

// fingerRig is one finger's name (one of detailFingers) and its joints from the hand out, the rest model-space axis each turns about to curl toward the palm, how far in radians each turns back at most as it opens, and the axis and angle its first joint fans out by when the hand opens.
type FingerRig struct {
	Name   string `json:"-" yaml:"-" xml:"-"`
	Joints []int  `json:"-" yaml:"-" xml:"-"`
	Axes   []math3d.Vec3
	Fist   []float64 `json:"-" yaml:"-" xml:"-"`
	FanAx  math3d.Vec3
	Fan    float64
	// Shut is how far in radians each joint turns about its axis of ShutAx to close a fist whose tips press into the palm, the fingers side by side and the thumb across them.
	ShutAx []math3d.Vec3
	Shut   []float64
}

// The fingers from the thumb, their joints, and the turns in degrees of each joint of a finger and of the thumb a hand that opens bends back by a share of.
var (
	DetailFingers     = []string{"Thumb", "Index", "Middle", "Ring", "Little"}
	DetailFingerJoint = []string{"Proximal", "Intermediate", "Distal"}
	DetailThumbJoint  = []string{"Metacarpal", "Proximal", "Distal"}
	FingerFist        = []float64{48, 58, 38}
	ThumbFist         = []float64{0, 6, 10}
	// fingerFan is how far each finger after the thumb fans out from the middle finger in an open hand, toward the thumb for a positive angle.
	FingerFan = []float64{0, 7, 0, -5, -10}
)

// blinkAt is the eyelids' closure at t of blinks starting at starts: each closes over two and a half frames at 30 fps, stays shut for one and opens over four, as fast as a person's.
func BlinkAt(t float64, starts []float64) float64 {
	const closing, shut, opening = 0.08, 0.03, 0.13
	w := 0.0
	for _, s := range starts {
		x := t - s
		switch {
		case x < 0 || x > closing+shut+opening:
		case x < closing:
			w = max(w, Ease(x/closing))
		case x < closing+shut:
			w = 1
		default:
			w = max(w, 1-Ease((x-closing-shut)/opening))
		}
	}
	return w
}

// fixation is where the eyes rest from t seconds on: yaw to the rig's left and pitch up, in degrees.
type Fixation struct {
	T, Yaw, Pitch float64 `json:"-" yaml:"-" xml:"-"`
}

// gazeAt is where the eyes look at t in radians, jumping between fixations in 0.06 s, a saccade's quick turn.
func GazeAt(t float64, fix []Fixation) (yaw, pitch float64) {
	const saccade = 0.06
	for i, f := range fix {
		if t < f.T {
			break
		}
		w := 1.0
		if x := (t - f.T) / saccade; x < 1 {
			w = Ease(x)
		}
		py, pp := 0.0, 0.0
		if i > 0 {
			py, pp = fix[i-1].Yaw, fix[i-1].Pitch
		}
		yaw, pitch = py+(f.Yaw-py)*w, pp+(f.Pitch-pp)*w
	}
	return yaw * math.Pi / 180, pitch * math.Pi / 180
}
