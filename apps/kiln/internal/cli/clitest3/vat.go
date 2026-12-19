package clitest3

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteTestRiggedGLBForVAT(t *testing.T, dir string) string {
	t.Helper()

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("panel")
	j0 := scene3d.NewNode("j0")
	j1 := scene3d.NewNode("j1")
	j1.SetPosition(math3d.Vec3{Y: 1})
	if err := root.AddChild(meshNode); err != nil {
		t.Fatalf("AddChild meshNode: %v", err)
	}
	if err := root.AddChild(j0); err != nil {
		t.Fatalf("AddChild j0: %v", err)
	}
	if err := j0.AddChild(j1); err != nil {
		t.Fatalf("AddChild j1: %v", err)
	}

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: -0.5, Y: 1, Z: 0},
			{X: 0.5, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.25, Y: 0.25},
			{X: 0.75, Y: 0.25},
			{X: 0.25, Y: 0.75},
			{X: 0.75, Y: 0.75},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	skin := &scenemodel.Skin{
		Name:        "rig",
		Joints:      []*scene3d.Node{j0, j1},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1})},
	}
	partSkin := &scenemodel.PartSkin{
		Joints:  [][4]uint16{{0}, {0}, {1}, {1}},
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}},
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"panel": meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: "panel",
			Skin:   skin,
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     1,
				MaterialID: 1,
				Skin:       partSkin,
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}

	anims := []scenemodel.GLBAnimation{{
		Name:  "walk",
		Times: []float32{0, 0.5, 1.0},
		Channels: []scenemodel.GLBChannel{{
			Node: j1,
			Path: scenemodel.GLBPathTranslation,
			Translations: []math3d.Vec3{
				{X: 0, Y: 1, Z: 0},
				{X: 0, Y: 1.4, Z: 0.3},
				{X: 0, Y: 1, Z: 0},
			},
		}},
	}}

	glbBytes, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	p := filepath.Join(dir, "rig.glb")
	if err := os.WriteFile(p, glbBytes, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}
