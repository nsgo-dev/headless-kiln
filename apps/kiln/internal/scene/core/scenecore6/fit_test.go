package scenecore6

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// TestFitCamera holds that boxes of any proportion lie centred in the frame and reach its margin on their longer side.
func TestFitCamera(t *testing.T) {
	const margin = 1.15
	for _, size := range []math3d.Vec3{{X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0.1}, {X: 0.05, Y: 3, Z: 0.05}, {X: 40, Y: 0.5, Z: 8}, {X: 0.01, Y: 0.02, Z: 0.01}} {
		for _, aspect := range []float32{1, 16.0 / 9, 0.5} {
			for _, perspective := range []bool{true, false} {
				from := math3d.Vec3{X: 3, Y: 2, Z: 4}
				cam := scene3d.NewPerspectiveCamera(from, math3d.DegToRad(38), aspect, 0.1, 100)
				if !perspective {
					cam = scene3d.NewOrthographicCamera(from, 2, aspect, 0.1, 100)
				}
				cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
				var corners []math3d.Vec3
				for i := range 8 {
					corners = append(corners, math3d.Vec3{X: 7 + size.X*float32(i&1), Y: size.Y * float32(i>>1&1), Z: -3 + size.Z*float32(i>>2)})
				}
				got := FitCamera(cam, aspect, margin, func(fn func(math3d.Vec3)) {
					for _, c := range corners {
						fn(c)
					}
				})
				if got.Forward().Sub(cam.Forward()).Len() > 1e-5 {
					t.Fatalf("%v at %v: the camera turned", size, aspect)
				}
				minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
				vp := got.ViewProj()
				for _, c := range corners {
					p := vp.TransformPoint(c)
					minX, maxX = min(minX, float64(p.X)), max(maxX, float64(p.X))
					minY, maxY = min(minY, float64(p.Y)), max(maxY, float64(p.Y))
					if p.Z < 0 || p.Z > 1 {
						t.Errorf("%v at %v, perspective %v: depth %v is clipped", size, aspect, perspective, p.Z)
					}
				}
				if fill := max(maxX-minX, maxY-minY) / 2; fill < 0.8 || fill > 1/margin+0.01 {
					t.Errorf("%v at %v, perspective %v: fills %.3f of the frame, want 0.80 to %.3f", size, aspect, perspective, fill, 1/margin)
				}
				if max(math.Abs(maxX+minX), math.Abs(maxY+minY)) > 0.02 || max(maxX, maxY, -minX, -minY) > 1 {
					t.Errorf("%v at %v, perspective %v: spans %.3f..%.3f, %.3f..%.3f", size, aspect, perspective, minX, maxX, minY, maxY)
				}
			}
		}
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Z: 5}, 1, 1, 0.1, 100)
	if FitCamera(cam, 1, margin, func(func(math3d.Vec3)) {}) != cam {
		t.Error("a fit to nothing moved the camera")
	}
}
