package clitest4

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// boxMesh is the closed box lo-hi with outward faces.
func boxMesh(lo, hi math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	c := func(i int) math3d.Vec3 {
		p := lo
		if i&1 != 0 {
			p.X = hi.X
		}
		if i&2 != 0 {
			p.Y = hi.Y
		}
		if i&4 != 0 {
			p.Z = hi.Z
		}
		return p
	}
	for i := range 8 {
		m.Positions = append(m.Positions, c(i))
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
	}
	for _, q := range [][4]uint32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}} {
		m.Indices = append(m.Indices, q[0], q[1], q[2], q[0], q[2], q[3])
	}
	return m
}

// WriteBedrockRigGLB writes a blocky two-bone figure: a red body box skinned to joint body at the origin and a blue arm box skinned to joint arm at (0.25, 0.75, 0), with a clip swinging the arm forward and back.
func WriteBedrockRigGLB(t *testing.T, path string) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("figure")
	_ = layer.AddChild(root)
	body := scene3d.NewNode("body")
	_ = root.AddChild(body)
	arm := scene3d.NewNode("arm")
	arm.SetPosition(math3d.Vec3{X: 0.25, Y: 0.75})
	_ = body.AddChild(arm)
	joints := []*scene3d.Node{body, arm}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "figure", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("mesh")
	_ = root.AddChild(meshNode)
	var parts []scenemodel.Part
	for i, b := range []struct {
		lo, hi math3d.Vec3
		color  math3d.Vec4
	}{
		{math3d.Vec3{X: -0.25, Z: -0.125}, math3d.Vec3{X: 0.25, Y: 0.75, Z: 0.125}, math3d.Vec4{X: 1, Y: 0.05, Z: 0.05, W: 1}},
		{math3d.Vec3{X: 0.25, Y: 0.25, Z: -0.0625}, math3d.Vec3{X: 0.375, Y: 0.75, Z: 0.0625}, math3d.Vec4{X: 0.05, Y: 0.05, Z: 1, W: 1}},
	} {
		m := boxMesh(b.lo, b.hi)
		ps := &scenemodel.PartSkin{}
		for range m.Positions {
			ps.Joints = append(ps.Joints, [4]uint16{uint16(i)})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		}
		parts = append(parts, scenemodel.Part{Mesh: m, MeshID: uint32(i), MaterialID: uint32(i), Skin: ps, Material: scenemodel.Material{BaseColor: b.color, Roughness: 0.5}})
	}
	bt := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"figure": root},
		Drawables: []*scenemodel.Drawable{{Object: "figure", Node: meshNode, Skin: skin, Parts: parts}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    2,
		Materials: 2,
	}
	swing := scenemodel.GLBAnimation{Name: "swing", Times: []float32{0, 0.5, 1}, Channels: []scenemodel.GLBChannel{{
		Node: arm, Path: scenemodel.GLBPathRotation,
		Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, -math.Pi/3), math3d.QuatIdentity()},
	}}}
	data, err := sceneexportglb.EncodeGLBFull(bt, []scenemodel.GLBAnimation{swing})
	if err != nil {
		t.Fatalf("EncodeGLBFull(figure): %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
