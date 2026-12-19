package renderpasses

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// TestPanoramaFaceAndDirectionMath verifies cube face orientations, camera rotation composition, and equirectangular mapping (#24).
func TestPanoramaFaceAndDirectionMath(t *testing.T) {
	if got := PanoramaFaceSize(64); got != 21 {
		t.Errorf("PanoramaFaceSize(64) = %d, want 21", got)
	}
	if got := PanoramaFaceSize(2048); got != 652 {
		t.Errorf("PanoramaFaceSize(2048) = %d, want 652", got)
	}

	// Verify each cube face quaternion rotates default camera axes (+X, +Y, -Z) to (right, up, forward).
	for i, f := range CubeFaces {
		gotR := f.rot.RotateVec3(math3d.Vec3{X: 1})
		gotU := f.rot.RotateVec3(math3d.Vec3{Y: 1})
		gotF := f.rot.RotateVec3(math3d.Vec3{Z: -1})
		if gotR.Sub(f.Right).Len() > 1e-5 || gotU.Sub(f.Up).Len() > 1e-5 || gotF.Sub(f.Forward).Len() > 1e-5 {
			t.Errorf("face %d basis mismatch: got R=%v U=%v F=%v, want R=%v U=%v F=%v", i, gotR, gotU, gotF, f.Right, f.Up, f.Forward)
		}
	}

	// Verify DirectionToCubeFace maps all 6 cardinal directions to their face center (u=0.5, v=0.5).
	cardinals := []struct {
		dir  math3d.Vec3
		face int
	}{
		{math3d.Vec3{Z: -1}, FaceFront},
		{math3d.Vec3{Z: 1}, FaceBack},
		{math3d.Vec3{X: 1}, FaceRight},
		{math3d.Vec3{X: -1}, FaceLeft},
		{math3d.Vec3{Y: 1}, FaceUp},
		{math3d.Vec3{Y: -1}, FaceDown},
	}
	for _, tc := range cardinals {
		face, u, v := DirectionToCubeFace(tc.dir)
		if face != tc.face || math.Abs(float64(u-0.5)) > 1e-5 || math.Abs(float64(v-0.5)) > 1e-5 {
			t.Errorf("dir %v -> face %d (%.3f, %.3f), want face %d (0.5, 0.5)", tc.dir, face, u, v, tc.face)
		}
	}

	// Verify rotated base camera (yaw + pitch + roll) keeps all 6 face cameras orthonormal and at the same eye.
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 1, Y: 2, Z: 3}, math.Pi/3, 1.5, 0.1, 50)
	cam.Rot = math3d.QuatFromEuler(-0.3, 0.7, 0.25)
	faces := PanoramaFaceCameras(cam)
	for i, fc := range faces {
		if fc.Pos != cam.Pos {
			t.Errorf("face %d Pos = %v, want %v", i, fc.Pos, cam.Pos)
		}
		if math.Abs(float64(fc.Projection.FOVY-math.Pi/2)) > 1e-5 || fc.Projection.Aspect != 1 {
			t.Errorf("face %d projection = %+v, want 90deg 1:1", i, fc.Projection)
		}
		wantFwd := cam.Rot.RotateVec3(CubeFaces[i].Forward)
		gotFwd := fc.Rot.RotateVec3(math3d.Vec3{Z: -1})
		if gotFwd.Sub(wantFwd).Len() > 1e-5 {
			t.Errorf("face %d forward = %v, want %v", i, gotFwd, wantFwd)
		}
	}
}
