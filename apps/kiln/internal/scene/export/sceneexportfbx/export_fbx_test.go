package sceneexportfbx

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFBXEulerRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	rad := math.Pi / 180
	for range 200 {
		q := math3d.Quat{X: float32(rng.NormFloat64()), Y: float32(rng.NormFloat64()), Z: float32(rng.NormFloat64()), W: float32(rng.NormFloat64())}.Norm()
		e := FbxEuler(q)
		qx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(e[0]*rad))
		qy := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(e[1]*rad))
		qz := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(e[2]*rad))
		// FBX's XYZ order turns about X first: R = Rz·Ry·Rx.
		got := qz.Mul(qy).Mul(qx)
		if math.Abs(float64(got.Dot(q))) < 1-1e-5 {
			t.Fatalf("Euler %v of %v rebuilds %v", e, q, got)
		}
		flipped := FbxEulerCompatible(e, [3]float64{e[0] + 170, 180 - e[1], e[2] + 190})
		f := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(flipped[2]*rad)).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(flipped[1]*rad))).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(flipped[0]*rad)))
		if math.Abs(float64(f.Dot(q))) < 1-1e-5 {
			t.Fatalf("compatible Euler %v of %v names another rotation", flipped, e)
		}
	}
}
