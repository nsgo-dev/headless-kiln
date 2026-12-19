package clitest2

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteMultiSlotTestGLB(t *testing.T, dir string) string {
	t.Helper()

	makeTri := func(z float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -0.5, Y: 0, Z: z},
				{X: 0.5, Y: 0, Z: z},
				{X: 0, Y: 1, Z: z},
			},
			Normals: []math3d.Vec3{
				{Z: 1},
				{Z: 1},
				{Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0},
				{X: 1, Y: 0},
				{X: 0.5, Y: 1},
			},
			Indices: []uint32{0, 1, 2},
		}
	}

	n0 := scene3d.NewNode("body")
	n1 := scene3d.NewNode("visor")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"body": n0, "visor": n1}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "body",
				Node:   n0,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0),
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "Armor",
							BaseColor: math3d.Vec4{X: 0.2, Y: 0.25, Z: 0.3, W: 1},
							Metallic:  0.1,
							Roughness: 0.7,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
			{
				Object: "visor",
				Node:   n1,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0.25),
						MeshID:     2,
						MaterialID: 2,
						Material: scenemodel.Material{
							Name:      "Visor",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
							Metallic:  0.0,
							Roughness: 0.5,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	p := filepath.Join(dir, "helmet.glb")
	if err := os.WriteFile(p, glbBytes, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return p
}
