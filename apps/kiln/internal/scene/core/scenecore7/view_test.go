package scenecore7

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestTurntableDistance(t *testing.T) {
	// A figure 1.7 m tall on a 0.6 m base.
	bounds := math3d.AABB{Min: math3d.Vec3{X: -0.3, Z: -0.3}, Max: math3d.Vec3{X: 0.3, Y: 1.7, Z: 0.3}}
	const frames, aspect, fov = 8, float32(16.0 / 9.0), float32(40)
	elev := math3d.DegToRad(20)

	sphere := scenecore6.TurntableDistance(bounds, elev, fov, aspect, scenecore4.TurntableMargin, false, frames)
	for i := range frames {
		angle := float32(2*math.Pi*float64(i)) / frames
		if got, want := *scenecore6.TurntableCameraAt(bounds, angle, elev, fov, aspect, sphere), *TurntableCamera(bounds, angle, elev, fov, aspect); got != want {
			t.Fatalf("frame %d: the sphere distance gives %+v, TurntableCamera %+v", i, got, want)
		}
	}

	box := scenecore6.TurntableDistance(bounds, elev, fov, aspect, 1, true, frames)
	if box >= sphere/scenecore4.TurntableMargin {
		t.Errorf("box fit %v m is no closer than the sphere fit %v m", box, sphere/scenecore4.TurntableMargin)
	}
	// With margin 1 every corner stays in the frame from every angle, and one touches its edge.
	tanV := math.Tan(float64(math3d.DegToRad(fov)) / 2)
	tanH := tanV * float64(aspect)
	widest := 0.0
	for i := range frames {
		cam := scenecore6.TurntableCameraAt(bounds, float32(2*math.Pi*float64(i))/frames, elev, fov, aspect, box)
		for _, c := range scenecore4.BoxCorners(bounds) {
			rel := c.Sub(cam.Pos)
			depth := float64(rel.Dot(cam.Forward()))
			x := math.Abs(float64(rel.Dot(cam.Right()))) / (depth * tanH)
			y := math.Abs(float64(rel.Dot(cam.Up()))) / (depth * tanV)
			widest = max(widest, x, y)
		}
	}
	if widest > 1+1e-4 || widest < 1-1e-3 {
		t.Errorf("box fit with margin 1: the farthest corner is at %v of the half frame, want 1", widest)
	}

	if a, b := scenecore6.TurntableDistance(bounds, elev, 20, aspect, 1, true, frames), scenecore6.TurntableDistance(bounds, elev, 60, aspect, 1, true, frames); a <= b {
		t.Errorf("a narrower field of view should stand farther back: 20 degrees %v m, 60 degrees %v m", a, b)
	}
}
