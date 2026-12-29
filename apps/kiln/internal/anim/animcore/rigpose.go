package animcore

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// sampledClip is a clip as every joint's local transform at each of its key times, in seconds.
type SampledClip struct {
	Times  []float64 `json:"-" yaml:"-" xml:"-"`
	Frames [][]math3d.Transform
}

// frameTimes returns 0, every 1/fps before d and d itself, the key times of a clip d seconds long sampled at fps; a step within a microsecond of d, or within the float32 rounding of a longer d, is left out, so the last two keys stay apart.
func FrameTimes(d float64, fps int) []float64 {
	times := []float64{0}
	for k := 1; ; k++ {
		t := float64(k) / float64(fps)
		if t >= d-max(1e-6, d*1.2e-7) {
			break
		}
		times = append(times, t)
	}
	if d > 0 {
		times = append(times, d)
	}
	return times
}

// quatFromTo returns the shortest rotation turning direction a onto direction b, the identity when either is zero.
func QuatFromTo(a, b math3d.Vec3) math3d.Quat {
	if a.LenSq() < 1e-12 || b.LenSq() < 1e-12 {
		return math3d.QuatIdentity()
	}
	a, b = a.Norm(), b.Norm()
	d := a.Dot(b)
	if d < -0.999999 {
		axis := math3d.Vec3{X: 1}.Cross(a)
		if axis.LenSq() < 1e-6 {
			axis = math3d.Vec3{Y: 1}.Cross(a)
		}
		return math3d.QuatFromAxisAngle(axis.Norm(), math.Pi)
	}
	c := a.Cross(b)
	return math3d.Quat{X: c.X, Y: c.Y, Z: c.Z, W: 1 + d}.Norm()
}

// rotX, rotY and rotZ are rotations of rad radians about the model axes.
func RotX(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rad))
}

func RotY(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(rad))
}

func RotZ(rad float64) math3d.Quat {
	return math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(rad))
}
