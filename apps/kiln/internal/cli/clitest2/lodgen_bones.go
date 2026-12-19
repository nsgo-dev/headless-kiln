package clitest2

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeHandRigGLB writes a forearm, palm and two two-joint fingers as one grid up Y, skinned to lowerarm_l, a lowerarm_twist_01_l that weighs 0.02 on the forearm, hand_l, which alone poses the palm (1 <= y <= 2), and the index (x < 0.5) and thumb finger joints above it. With clip it also writes a "wave" clip that turns hand_l, index_01_l and thumb_01_l.
func WriteHandRigGLB(t *testing.T, path string, clip bool) {
	t.Helper()
	root := scene3d.NewNode("main")
	model := scene3d.NewNode("hand_model")
	_ = root.AddChild(model)
	skin := &scenemodel.Skin{Name: "rig"}
	joint := func(name string, parent *scene3d.Node, x, y float32) *scene3d.Node {
		j := scene3d.NewNode(name)
		j.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: x, Y: y}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		_ = parent.AddChild(j)
		inv, _ := j.WorldMatrix().Inverse()
		skin.Joints = append(skin.Joints, j)
		skin.InverseBind = append(skin.InverseBind, inv)
		return j
	}
	arm := joint("lowerarm_l", root, 0, 0)
	joint("lowerarm_twist_01_l", arm, 0, 0.5)
	hand := joint("hand_l", arm, 0, 1)
	i1 := joint("index_01_l", hand, 0.25, 1)
	joint("index_02_l", i1, 0, 0.75)
	t1 := joint("thumb_01_l", hand, 0.75, 1)
	joint("thumb_02_l", t1, 0, 0.75)
	const lowerarm, twist, handJ, index1, thumb1 = 0, 1, 2, 3, 5

	cols, rows := 8, 32
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := float32(c)/float32(cols), 4*float32(r)/float32(rows)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: x, Y: y / 4})
			f := uint16(index1)
			if x >= 0.5 {
				f = thumb1
			}
			switch {
			case y < 1:
				ps.Joints = append(ps.Joints, [4]uint16{lowerarm, twist})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.98, Y: 0.02})
			case y <= 2:
				ps.Joints = append(ps.Joints, [4]uint16{handJ})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
			case y <= 2.75:
				w := (y - 2) / 0.75
				ps.Joints = append(ps.Joints, [4]uint16{handJ, f})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
			default:
				w := (y - 2.75) / 1.25
				ps.Joints = append(ps.Joints, [4]uint16{f, f + 1})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
			}
		}
	}
	for r := range rows {
		for c := range cols {
			v := uint32(r*(cols+1) + c)
			m.Indices = append(m.Indices, v, v+1, v+uint32(cols)+1, v+1, v+uint32(cols)+2, v+uint32(cols)+1)
		}
	}
	d := &scenemodel.Drawable{Node: model, Object: "hand_model", Skin: skin, Parts: []scenemodel.Part{{
		Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
		Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.5, W: 1}},
	}}}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"hand_model": model},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	var anims []scenemodel.GLBAnimation
	if clip {
		turn := func(n *scene3d.Node, angle float32) scenemodel.GLBChannel {
			return scenemodel.GLBChannel{Node: n, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, angle)}}
		}
		anims = []scenemodel.GLBAnimation{{Name: "wave", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{turn(hand, 0.4), turn(i1, 0.8), turn(t1, -0.8)}}}
	}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
