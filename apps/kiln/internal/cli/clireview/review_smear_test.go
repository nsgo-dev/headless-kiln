package clireview

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestSmearFinding checks that the close-up of smeared paint is taken from outside the model, turned to its front or its back.
func TestSmearFinding(t *testing.T) {
	bounds := math3d.AABB{Min: math3d.Vec3{X: -0.5, Z: -0.5}, Max: math3d.Vec3{X: 0.5, Y: 2, Z: 0.5}}
	for _, c := range []struct {
		x, z float64
		want string
	}{{0, 0.3, "orbit=0,10"}, {0.2, 0, "orbit=45,10"}, {-0.2, -0.05, "orbit=-39,10"}, {0, -0.3, "orbit=180,10"}, {-0.1, -0.3, "orbit=-166,10"}} {
		f := smearFinding(animclipedit.PaintedStretch{Clip: "wave", Time: 1.25, Ratio: 4, Posed: [3]float64{c.x, 1, c.z}, Bones: []string{"Arm", "Chest"}}, bounds)
		if f.Code != codeSmear || !strings.Contains(f.Message, "'clip=wave t=1.25 "+c.want+" at=") || !strings.Contains(f.Message, "Arm and Chest") {
			t.Errorf("at %g, %g: %s, want %s", c.x, c.z, f.Message, c.want)
		}
	}
}

func TestRightMoves(t *testing.T) {
	rest := []math3d.Vec3{{X: -0.5, Y: 1}, {X: 0.5, Y: 1}}
	up := func(right, left float32) []math3d.Vec3 {
		return []math3d.Vec3{{X: -0.5, Y: 1 + right}, {X: 0.5, Y: 1 + left}}
	}
	for _, c := range []struct {
		name  string
		poses [][]math3d.Vec3
		want  bool
	}{
		{"a wave of the right hand", [][]math3d.Vec3{up(0, 0), up(0.8, 0.1)}, true},
		{"a wave of the left hand", [][]math3d.Vec3{up(0, 0), up(0.1, 0.8)}, false},
		{"one arm after the other", [][]math3d.Vec3{up(0.8, 0), up(0, 0.7)}, false},
		{"nothing moves", [][]math3d.Vec3{up(0, 0)}, false},
	} {
		if got := rightMoves(rest, c.poses); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
