package sceneprojectbake

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildBakeTilePlane returns a one-quad low-poly plane facing +Y at height y over the rectangle minX..maxX by minZ..maxZ, its UVs spanning 0..1 so U runs along +X and V along +Z, as a top view reads the texture.
func BuildBakeTilePlane(name string, minX, minZ, maxX, maxZ, y float64) (*sceneclothedit1.Scene, error) {
	if !(maxX > minX) || !(maxZ > minZ) {
		return nil, fmt.Errorf("tile plane: bounds %g,%g,%g,%g are empty", minX, minZ, maxX, maxZ)
	}
	if name == "" {
		name = "baked"
	}
	fy := float32(y)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: float32(minX), Y: fy, Z: float32(minZ)},
			{X: float32(maxX), Y: fy, Z: float32(minZ)},
			{X: float32(maxX), Y: fy, Z: float32(maxZ)},
			{X: float32(minX), Y: fy, Z: float32(maxZ)},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		// Counter-clockwise seen from +Y.
		Indices: []uint32{0, 2, 1, 0, 3, 2},
	}
	root := scene3d.NewNode("main")
	objNode := scene3d.NewNode(name)
	_ = root.AddChild(objNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: objNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   objNode,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:     mesh,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: name + ".glb", Built: b}, nil
}
