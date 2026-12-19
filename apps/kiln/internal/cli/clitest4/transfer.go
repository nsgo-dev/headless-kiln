package clitest4

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSkinnedArmGLB writes a two-joint arm (upper at the origin, lower at y=1) skinning an open tube of radius 0.2 along +Y, with one clip bending the forearm.
func WriteSkinnedArmGLB(t *testing.T, path string) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("body")
	_ = layer.AddChild(root)
	upper := scene3d.NewNode("upper")
	_ = root.AddChild(upper)
	lower := scene3d.NewNode("lower")
	lower.SetPosition(math3d.Vec3{Y: 1})
	_ = upper.AddChild(lower)
	joints := []*scene3d.Node{upper, lower}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "arm", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("arm")
	_ = root.AddChild(meshNode)
	m := clitest3.InternalTestTube(0.2)
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		w := float32(min(max((float64(p.Y)-0.75)/0.5, 0), 1))
		ps.Joints = append(ps.Joints, [4]uint16{0, 1})
		ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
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
	bend := scenemodel.GLBAnimation{Name: "bend", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{{
		Node: lower, Path: scenemodel.GLBPathRotation,
		Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/3)},
	}}}
	data, err := sceneexportglb.EncodeGLBFull(b, []scenemodel.GLBAnimation{bend})
	if err != nil {
		t.Fatalf("EncodeGLBFull(arm): %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
