package scenecore

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ExportCamera is one cutscene camera that EncodeFBX, EncodeUSDA and EncodeUSDZ write as an animated camera node, so a shot reaches Unreal Sequencer or Unity Timeline with its lens.
type ExportCamera struct {
	// Name names the node: the cutscene's camera track id.
	Name string
	// Clip is the animation the keys belong to: the FBX AnimationStack they are curves of, or the clip a USD layer writes.
	Clip string
	// Times are the key times in seconds, the sample times of Clip.
	Times []float32
	Keys  []CameraKey
	// FilmWidth and FilmHeight are the gate in millimetres that the rendered frame fills, so their ratio is the frame's aspect.
	FilmWidth, FilmHeight float64
	// FStop is the lens aperture as an f-number; 0 leaves it out.
	FStop float64
	// Focus says the keys carry a FocusDistance.
	Focus bool
}

// CameraKey is a camera's pose and lens at one key.
type CameraKey struct {
	// Pos and Rot place the camera in the world as NSGo Game does: looking down its -Z axis with +Y up.
	Pos math3d.Vec3
	Rot math3d.Quat
	// FOVY is the vertical field of view in radians; FocalLength, in millimetres, gives it on the camera's film gate.
	FOVY        float64
	FocalLength float64
	// Near, Far and FocusDistance are in metres along the view axis.
	Near, Far     float64
	FocusDistance float64
}
