package animcore

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestRolledDoesNotSlip rolls a foot whose sole curves up at the toe and heel from standing flat onto either end: the point it stands on stays put until the next takes over, which touches down where it already was, and the sole never goes under the ground.
func TestRolledDoesNotSlip(t *testing.T) {
	l := GaitLeg{Ankle: math3d.Vec3{X: 0.1, Y: 0.09, Z: 0},
		Sole: []math3d.Vec3{{X: 0.1, Y: 0.02, Z: -0.07}, {X: 0.1, Y: 0, Z: -0.04}, {X: 0.1, Y: 0, Z: 0.08}, {X: 0.1, Y: 0.012, Z: 0.12}, {X: 0.1, Y: 0.04, Z: 0.15}}}
	l.SoleLocal = make([]math3d.Vec3, len(l.Sole))
	at := func(pitch float64, i int) math3d.Vec3 {
		ankle, _, _ := l.Rolled(pitch, math3d.Vec3{})
		return ankle.Add(RotX(-pitch).RotateVec3(l.Sole[i].Sub(l.Ankle)))
	}
	const step = 0.002
	for _, dir := range []float64{-1, 1} {
		_, stood, _ := l.Rolled(0, math3d.Vec3{})
		rolls := 0
		for pitch := 0.0; math.Abs(pitch) < 1.2; pitch += dir * step {
			_, contact, _ := l.Rolled(pitch, math3d.Vec3{})
			for i := range l.Sole {
				if p := at(pitch, i); p.Y < -1e-5 {
					t.Fatalf("pitch %.3f: point %d at %v, under the ground", pitch, i, p)
				}
			}
			if contact == stood {
				continue
			}
			if rolls++; pitch != 0 {
				near := math.Inf(1)
				for i := range l.Sole {
					near = min(near, float64(at(pitch-dir*step, i).Sub(contact).Len()))
				}
				if near > 1e-3 {
					t.Errorf("pitch %.3f: the foot rolls onto a point at %v that was %.4g m away", pitch, contact, near)
				}
			}
			stood = contact
		}
		if rolls < 1 {
			t.Errorf("the foot rolled onto %d points, want its curved end reached", rolls)
		}
	}
}
