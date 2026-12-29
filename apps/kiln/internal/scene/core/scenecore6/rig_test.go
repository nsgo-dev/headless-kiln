package scenecore6

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestPartWorldPositionsMorphedSkin places a triangle that is both morphed and skinned: the morph moves it before the joint turns it, and the caller gets the joints' matrices, which it turns the normals with.
func TestPartWorldPositionsMorphedSkin(t *testing.T) {
	joint := scene3d.NewNode("joint")
	joint.SetLocal(math3d.Transform{Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	one := math3d.Vec4{X: 1}
	d := &scenemodel.Drawable{
		Node: scene3d.NewNode("card"),
		Skin: &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{joint}, InverseBind: []math3d.Mat4{math3d.Mat4Identity()}},
		Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}},
			Skin: &scenemodel.PartSkin{Joints: make([][4]uint16, 3), Weights: []math3d.Vec4{one, one, one}},
		}},
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "slide", Positions: []math3d.Vec3{{X: 4}, {X: 4}, {X: 4}}}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		weight float32
		want   []math3d.Vec3
	}{{0, []math3d.Vec3{{}, {Y: 1}, {X: -1}}}, {0.5, []math3d.Vec3{{Y: 2}, {Y: 3}, {X: -1, Y: 2}}}} {
		if err := d.SetMorphWeights([]float32{c.weight}); err != nil {
			t.Fatal(err)
		}
		var jm []math3d.Mat4
		got := PartWorldPositions(d, 0, &jm)
		for v := range c.want {
			if got[v].Sub(c.want[v]).Len() > 1e-5 {
				t.Errorf("at weight %g vertex %d is at %v, want %v", c.weight, v, got[v], c.want[v])
			}
		}
		if len(jm) != 1 {
			t.Errorf("at weight %g the caller gets %d joint matrices, want 1", c.weight, len(jm))
		}
	}
}
