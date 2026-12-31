package sceneinspect

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// TestSkinTears shares a strip of skin between a wing's tip joint and the chest three bones up: spread over 40 cm the turn of the wing bends it and nothing tears, over 2 cm the triangles there stretch past twice their length.
func TestSkinTears(t *testing.T) {
	joints := []scenecore5.SkinJoint{
		{ID: "Chest", Parent: -1, RestPos: [3]float64{0, -0.3, 0}},
		{ID: "Shoulder", Parent: 0, RestPos: [3]float64{0.1, -0.3, 0}},
		{ID: "Upper", Parent: 1, RestPos: [3]float64{0.2, -0.3, 0}},
		{ID: "Lower", Parent: 2, RestPos: [3]float64{0.3, -0.3, 0}},
	}
	// More joints below the tip keep the arm's from counting as the trunk's.
	for i := range 8 {
		joints = append(joints, scenecore5.SkinJoint{ID: "Hair" + string(rune('A'+i)), Parent: 0})
	}
	tears := func(band float64) int {
		var s scenelod.InternalSkinSurface
		far := []bool{}
		for i := range 101 {
			y := -0.5 + float64(i)*0.01
			w := min(max(0.5+y/band, 0), 1)
			for _, z := range []float64{0, 0.01} {
				s.Pos = append(s.Pos, [3]float64{0.3, y, z})
				s.Joints = append(s.Joints, [4]uint16{0, 3})
				s.Weights = append(s.Weights, [4]float32{float32(1 - w), float32(w)})
				far = append(far, w >= scenelod.BleedWeight && w <= 1-scenelod.BleedWeight)
			}
			if v := int32(2 * i); i > 0 {
				s.Tris = append(s.Tris, [3]int32{v - 2, v, v - 1}, [3]int32{v, v + 1, v - 1})
			}
		}
		n, _ := skinTears(s, joints, map[[2]uint16]int{{0, 3}: 1}, far)
		return n
	}
	if n := tears(0.4); n != 0 {
		t.Errorf("%d triangles tear where the weights spread over 40 cm", n)
	}
	if n := tears(0.02); n == 0 {
		t.Error("nothing tears where they change over 2 cm")
	}
}
