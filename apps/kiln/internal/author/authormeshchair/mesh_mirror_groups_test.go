package authormeshchair

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMirrorRemapJointsKeepsZeroWeightSlots(t *testing.T) {
	jm := []uint16{0, 2, 1}
	j := [4]uint16{1, 2, 1, 7}
	if !MirrorRemapJoints(&j, math3d.Vec4{X: 0.6, Y: 0.4}, jm) {
		t.Fatal("expected a remap")
	}
	if j != ([4]uint16{2, 1, 1, 7}) {
		t.Fatalf("joints = %v, want weighted slots swapped and the rest kept", j)
	}
	j = [4]uint16{0}
	if MirrorRemapJoints(&j, math3d.Vec4{X: 1}, jm) {
		t.Fatal("a centre joint must not count as remapped")
	}
}
