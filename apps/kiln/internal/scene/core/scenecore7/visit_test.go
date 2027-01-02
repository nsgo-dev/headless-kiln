package scenecore7

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Every drawable of a model is placed by the joints of its own skin, and a pose measured beforehand tells the same as one measured for the asking.
func TestVisitPositionsPlacesEachSkinByItsOwnJoints(t *testing.T) {
	one := math3d.Vec4{X: 1}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{}}
	var joints []*scene3d.Node
	for i, name := range []string{"left", "right", "stiff"} {
		node, joint := scene3d.NewNode(name), scene3d.NewNode(name+" joint")
		joints = append(joints, joint)
		d := &scenemodel.Drawable{Node: node, Object: name, Parts: []scenemodel.Part{{Mesh: render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}}}}}
		if i < 2 {
			d.Skin = &scenemodel.Skin{Name: name, Joints: []*scene3d.Node{joint}, InverseBind: []math3d.Mat4{math3d.Mat4Identity()}}
			d.Parts[0].Skin = &scenemodel.PartSkin{Joints: make([][4]uint16, 3), Weights: []math3d.Vec4{one, one, one}}
		}
		b.Objects[name] = node
		b.Drawables = append(b.Drawables, d)
	}
	scale := math3d.Vec3{X: 1, Y: 1, Z: 1}
	for turn := range 3 {
		joints[0].SetLocal(math3d.Transform{Pos: math3d.Vec3{X: float32(-5 - turn)}, Rot: math3d.QuatIdentity(), Scale: scale})
		joints[1].SetLocal(math3d.Transform{Pos: math3d.Vec3{X: float32(5 + turn)}, Rot: math3d.QuatIdentity(), Scale: scale})
		want := []float32{float32(-5 - turn), float32(5 + turn), 0}
		posed := scenecore6.PoseParts(b)
		for _, p := range []scenecore6.PosedParts{nil, posed} {
			var got []math3d.Vec3
			if err := VisitPosed(b, "", p, func(v math3d.Vec3) { got = append(got, v) }); err != nil {
				t.Fatal(err)
			}
			if len(got) != 9 {
				t.Fatalf("visited %d positions, want 9", len(got))
			}
			for i, x := range want {
				if math.Abs(float64(got[3*i].X-x)) > 1e-6 {
					t.Errorf("turn %d: drawable %d stands at %v, want x %v", turn, i, got[3*i], x)
				}
				alone, _ := DrawableWorldBounds(b.Drawables[i])
				if box, ok := DrawablePosedBounds(b.Drawables[i], p); !ok || box != alone {
					t.Errorf("turn %d: drawable %d fills %v, want %v", turn, i, box, alone)
				}
			}
			var right []math3d.Vec3
			_ = VisitPosed(b, "right", p, func(v math3d.Vec3) { right = append(right, v) })
			if !slices.Equal(right, got[3:6]) {
				t.Errorf("turn %d: the object alone visits %v, want %v", turn, right, got[3:6])
			}
		}
	}
}
