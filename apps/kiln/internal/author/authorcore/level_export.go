package authorcore

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// mapPoint maps a position into the engine's axes and units, unrounded.
func (e RagdollEngine) MapPoint(v [3]float64) [3]float64 {
	m := e.Mirror(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]}).Scale(e.Scale)
	return [3]float64{m.X, m.Y, m.Z}
}

// mapQuat maps a rotation into the engine's axes, unrounded: the axis turns as a pseudovector, so the angle keeps its sign.
func (e RagdollEngine) MapQuat(q [4]float64) [4]float64 {
	m := e.Mirror(cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}).Scale(e.Det)
	return [4]float64{m.X, m.Y, m.Z, q[3]}
}

// mapScale maps a scale into the engine's axes: the axes it scales along change places, and a mirrored axis still scales by the same factor.
func (e RagdollEngine) MapScale(s [3]float64) [3]float64 {
	m := e.Mirror(cadcore.Vec3{X: s[0], Y: s[1], Z: s[2]})
	sign := e.Mirror(cadcore.Vec3{X: 1, Y: 1, Z: 1})
	return [3]float64{m.X * sign.X, m.Y * sign.Y, m.Z * sign.Z}
}
