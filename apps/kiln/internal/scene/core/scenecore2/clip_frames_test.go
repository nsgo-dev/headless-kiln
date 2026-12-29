package scenecore2

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestClipFramesTakeFloat32Lengths(t *testing.T) {
	for _, fps := range []float64{12, 24, 30, 60} {
		for n := 1; n <= 20000; n += 1 + n/50 {
			s := float64(float32(float64(n) / fps))
			if !WholeFrames(s, fps) || FramesWithin(s, fps) != n || FramesCovering(s, fps) != n {
				t.Fatalf("%d frames at %g fps, %.9g s: whole %v, within %d, covering %d", n, fps, s, WholeFrames(s, fps), FramesWithin(s, fps), FramesCovering(s, fps))
			}
		}
	}
	// 300 ms is 3.6 frames at 12 fps.
	if WholeFrames(0.3, 12) || FramesWithin(0.3, 12) != 3 || FramesCovering(0.3, 12) != 4 {
		t.Errorf("3.6 frames: whole %v, within %d, covering %d", WholeFrames(0.3, 12), FramesWithin(0.3, 12), FramesCovering(0.3, 12))
	}
	if !WholeFrames(0, 30) || FramesWithin(0, 30) != 0 || FramesCovering(0, 30) != 0 {
		t.Error("an empty clip is not 0 frames")
	}
}

// TestLeafTail ends a leaf bone on its +Y in a rig that points along its bones, and on along its parent's direction in a rig that keeps the world's axes.
func TestLeafTail(t *testing.T) {
	near := func(a, b math3d.Vec3) bool { return a.Sub(b).Len() < 1e-6 }
	along := math3d.Transform{Pos: math3d.Vec3{Y: 0.3}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 0.4), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	if got := LeafTail(along, false); !near(got, math3d.Vec3{Y: 0.3}) {
		t.Errorf("along its bones: %v", got)
	}
	world := math3d.Transform{Pos: math3d.Vec3{X: -0.25}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	if got := LeafTail(world, false); !near(got, math3d.Vec3{X: -0.25}) {
		t.Errorf("world axes: %v", got)
	}
	world.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2)
	if got := LeafTail(world, false); !near(world.Rot.RotateVec3(got), world.Pos) {
		t.Errorf("a turned joint: %v, which is %v under its parent", got, world.Rot.RotateVec3(got))
	}
	if got := LeafTail(world, true); !near(got, math3d.Vec3{Y: 0.25}) {
		t.Errorf("a root: %v", got)
	}
}
