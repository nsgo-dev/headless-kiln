package clitest1

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WriteClothSheetTestGLB writes a 1.2 by 1 m cloth sheet of 6 by 6 vertices; withVColorPins paints its 6 left-edge vertices black and the rest white in COLOR_0, so -pin vcolor and auto pin the left edge.
func WriteClothSheetTestGLB(t *testing.T, path string, withVColorPins bool) {
	t.Helper()
	nx, ny := 5, 5
	w, h := float32(1.2), float32(1.0)
	nVerts := (nx + 1) * (ny + 1)
	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	var vcolors []math3d.Vec4
	if withVColorPins {
		vcolors = make([]math3d.Vec4, 0, nVerts)
	}
	for iy := range ny + 1 {
		v := float32(iy) / float32(ny)
		for ix := range nx + 1 {
			u := float32(ix) / float32(nx)
			positions = append(positions, math3d.Vec3{X: u * w, Y: v * h, Z: 0})
			normals = append(normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
			uvs = append(uvs, math3d.Vec2{X: u, Y: v})
			if withVColorPins {
				if ix == 0 {
					vcolors = append(vcolors, math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1})
				} else {
					vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
				}
			}
		}
	}
	indices := make([]uint32, 0, nx*ny*6)
	stride := uint32(nx + 1)
	for iy := range ny {
		for ix := range nx {
			i0 := uint32(iy)*stride + uint32(ix)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			indices = append(indices, i0, i1, i3, i0, i3, i2)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("flag")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if vcolors != nil {
		mesh.LinearColors = vcolors
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"flag": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "flag",
			Parts: []scenemodel.Part{{
				Mesh:         mesh,
				MeshID:       1,
				MaterialID:   1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.7, DoubleSided: true},
				VertexColors: vcolors,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}
