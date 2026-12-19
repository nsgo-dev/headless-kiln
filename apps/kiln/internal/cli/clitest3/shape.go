package clitest3

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteShapeTestGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("face")
	_ = root.AddChild(n)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: -0.01, Y: 1, Z: 0},
			{X: 0.01, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: "face",
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			MaterialID: 1,
		}},
	}
	targets := []scenemodel.MorphTarget{
		{
			Name: "smile",
			Positions: []math3d.Vec3{
				{X: -0.1, Y: 0.2, Z: 0},
				{X: 0.1, Y: 0.2, Z: 0},
				{X: 0, Y: 0.05, Z: 0},
				{X: 0, Y: 0.05, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: -0.1, Y: 0, Z: 0},
				{X: 0.1, Y: 0, Z: 0},
				{},
				{},
			},
		},
		{
			Name: "browUp",
			Positions: []math3d.Vec3{
				{},
				{},
				{X: 0, Y: 0.3, Z: 0.05},
				{X: 0, Y: 0.3, Z: 0.05},
			},
		},
		{
			Name:      "tiny",
			Positions: []math3d.Vec3{{X: 1e-6}, {}, {}, {}},
		},
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"face": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
