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

func WriteHitboxTestBoxesGLB(t *testing.T, path string, boxes [][6]float32) {
	t.Helper()
	var positions []math3d.Vec3
	var indices []uint32
	for _, b := range boxes {
		minX, minY, minZ, maxX, maxY, maxZ := b[0], b[1], b[2], b[3], b[4], b[5]
		v := []math3d.Vec3{
			{X: minX, Y: minY, Z: minZ},
			{X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: maxY, Z: minZ},
			{X: minX, Y: maxY, Z: minZ},
			{X: minX, Y: minY, Z: maxZ},
			{X: maxX, Y: minY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ},
			{X: minX, Y: maxY, Z: maxZ},
		}
		idx := []uint32{
			0, 2, 1, 0, 3, 2,
			4, 5, 6, 4, 6, 7,
			0, 1, 5, 0, 5, 4,
			2, 3, 7, 2, 7, 6,
			0, 4, 7, 0, 7, 3,
			1, 2, 6, 1, 6, 5,
		}
		base := uint32(len(positions))
		positions = append(positions, v...)
		for _, k := range idx {
			indices = append(indices, base+k)
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("mesh")
	if err := root.AddChild(obj); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "mesh",
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}
