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

func MbrgCLIWriteTwoRingsGLB(t *testing.T, path string, sides int) {
	t.Helper()
	bot := clitest2.MbrgCLIMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, sides)
	top := clitest2.MbrgCLIMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, sides)

	merged := bot
	base := uint32(len(merged.Positions))
	merged.Positions = append(merged.Positions, top.Positions...)
	merged.Normals = append(merged.Normals, top.Normals...)
	merged.UVs = append(merged.UVs, top.UVs...)
	for _, idx := range top.Indices {
		merged.Indices = append(merged.Indices, base+idx)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pipes")
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pipes": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "pipes",
				Parts: []scenemodel.Part{
					{
						Mesh:       merged,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "pipe",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}

	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}
