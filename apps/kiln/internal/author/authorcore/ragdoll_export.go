package authorcore

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// ragdollEngine maps Kiln's right-handed Y-up metres into an engine's axes: mirror is the axis change as its own inverse, det its determinant and scale the engine units per metre.
type RagdollEngine struct {
	Axes   string                          `json:"-" yaml:"-" xml:"-"`
	Mirror func(cadcore.Vec3) cadcore.Vec3 `json:"-" yaml:"-" xml:"-"`
	Det    float64
	Scale  float64
}

// point maps a position in a bone's glTF frame.
func (e RagdollEngine) Point(v cadcore.Vec3) [3]float64 { return r6v(e.Mirror(v).Scale(e.Scale)) }

// axis maps a rotation axis, which a mirror turns over (a pseudovector), so angles about it keep their sign.
func (e RagdollEngine) Axis(v cadcore.Vec3) [3]float64 { return r6v(e.Mirror(v).Scale(e.Det)) }

// quat maps a rotation in a bone's glTF frame.
func (e RagdollEngine) Quat(q [4]float64) [4]float64 {
	v := e.Mirror(cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}).Scale(e.Det)
	return [4]float64{authormeshchest.R6(v.X), authormeshchest.R6(v.Y), authormeshchest.R6(v.Z), authormeshchest.R6(q[3])}
}

func r6v(v cadcore.Vec3) [3]float64 {
	return [3]float64{authormeshchest.R6(v.X), authormeshchest.R6(v.Y), authormeshchest.R6(v.Z)}
}
