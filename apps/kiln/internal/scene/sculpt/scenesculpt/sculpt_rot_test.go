package scenesculpt

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// TestSculptRotationMatchesSceneObjects holds a primitive's rot to the rotation NSGo Game gives a scene object's rotX, rotY and rotZ, and requires the matrix to be orthonormal, so a rotated primitive's distance is still a distance.
func TestSculptRotationMatchesSceneObjects(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	for range 50 {
		r := [3]float64{(rng.Float64()*2 - 1) * math.Pi, (rng.Float64()*2 - 1) * math.Pi, (rng.Float64()*2 - 1) * math.Pi}
		m := SculptRotation(r)
		q := sceneformat.ObjectLocalTransform3D(&sceneformat.ObjectDoc{RotX: float32(r[0]), RotY: float32(r[1]), RotZ: float32(r[2])}).Rot
		for _, v := range [][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0.3, -0.7, 0.2}} {
			want := q.RotateVec3(math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
			got := RotateAbout(m, [3]float64{}, v)
			if math.Abs(got[0]-float64(want.X)) > 1e-6 || math.Abs(got[1]-float64(want.Y)) > 1e-6 || math.Abs(got[2]-float64(want.Z)) > 1e-6 {
				t.Fatalf("rot %v turns %v to %v, the scene object rotation to %v", r, v, got, want)
			}
		}
		for i := range 3 {
			for j := range 3 {
				dot := m[0][i]*m[0][j] + m[1][i]*m[1][j] + m[2][i]*m[2][j]
				want := 0.0
				if i == j {
					want = 1
				}
				if math.Abs(dot-want) > 1e-12 {
					t.Fatalf("rot %v: columns %d and %d have dot %v, want %v", r, i, j, dot, want)
				}
			}
		}
	}
}
