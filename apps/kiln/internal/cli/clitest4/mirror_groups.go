package clitest4

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSkinnedHalfBoxGLBWith writes the half box x in [0, 1] with joints spine, left at x = 1 and right at x = -1, binding the x == 1 vertices to left and the x == 0 seam vertices to seamJoints with seamWeights.
func WriteSkinnedHalfBoxGLBWith(t *testing.T, path, left, right string, seamJoints [4]uint16, seamWeights math3d.Vec4) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("body")
	_ = layer.AddChild(root)
	spine := scene3d.NewNode("spine")
	_ = root.AddChild(spine)
	handL := scene3d.NewNode(left)
	handL.SetPosition(math3d.Vec3{X: 1})
	_ = spine.AddChild(handL)
	handR := scene3d.NewNode(right)
	handR.SetPosition(math3d.Vec3{X: -1})
	_ = spine.AddChild(handR)
	joints := []*scene3d.Node{spine, handL, handR}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "body", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("box")
	_ = root.AddChild(meshNode)
	m := clitest2.MakeCLIHalfBoxMesh()
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		if p.X == 0 {
			ps.Joints = append(ps.Joints, seamJoints)
			ps.Weights = append(ps.Weights, seamWeights)
		} else {
			ps.Joints = append(ps.Joints, [4]uint16{1})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		}
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"body": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
