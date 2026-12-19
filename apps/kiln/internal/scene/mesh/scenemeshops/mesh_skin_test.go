package scenemeshops

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// skinnedSeamBuilt builds two stacked unit quads without UVs or colours whose vertices on the shared edge y=1 are duplicated: the lower quad is bound fully to joint 0 and the upper one to joint 1, as two rigid pieces touching at a seam are.
func skinnedSeamBuilt() *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	j0, j1 := scene3d.NewNode("j0"), scene3d.NewNode("j1")
	_ = layer.AddChild(j0)
	_ = layer.AddChild(j1)
	body := scene3d.NewNode("body")
	_ = layer.AddChild(body)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}, {Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 2}, {Y: 2}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	ps := &scenemodel.PartSkin{}
	for v := range m.Positions {
		j := uint16(0)
		if v >= 4 {
			j = 1
		}
		ps.Joints = append(ps.Joints, [4]uint16{j})
		ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}
	d := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"j0": j0, "j1": j1, "body": body},
	}
}

// TestSubdivideSkinWeldsSeam checks that subdividing a skinned part without UVs or colours gives co-located vertices bound to different joints the same influences, as render3d.SubdivideSkinned welds them, so the seam stays closed when posed, while the outer edges keep their own joint.
func TestSubdivideSkinWeldsSeam(t *testing.T) {
	b := skinnedSeamBuilt()
	if _, err := ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{SubdivideLevels: 1}); err != nil {
		t.Fatal(err)
	}
	p := b.Drawables[0].Parts[0]
	m := p.Mesh
	if len(m.UVs) != 0 {
		t.Errorf("subdivision added %d UVs", len(m.UVs))
	}
	at := map[math3d.Vec3]int{}
	for v, pos := range m.Positions {
		w := p.Skin.Weights[v]
		if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-4 {
			t.Fatalf("vertex %d weights sum %v", v, s)
		}
		if o, ok := at[pos]; ok && (p.Skin.Joints[o] != p.Skin.Joints[v] || p.Skin.Weights[o] != w) {
			t.Errorf("vertices %d and %d at %v have influences %v %v and %v %v", o, v, pos, p.Skin.Joints[o], p.Skin.Weights[o], p.Skin.Joints[v], w)
		}
		at[pos] = v
		want := -1
		switch pos.Y {
		case 0:
			want = 0
		case 2:
			want = 1
		}
		if want >= 0 && (p.Skin.Joints[v][0] != uint16(want) || w.X != 1) {
			t.Errorf("vertex %d at %v has influences %v %v, want joint %d only", v, pos, p.Skin.Joints[v], w, want)
		}
	}
}
