package clitest2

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

func WriteTestInstancerPropGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("prop")
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "prop",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{
						{X: -0.5, Y: 0, Z: -0.5},
						{X: 0.5, Y: 0, Z: -0.5},
						{X: 0.5, Y: 0, Z: 0.5},
						{X: 0, Y: 1.5, Z: 0},
					},
					Indices: []uint32{0, 1, 2, 0, 1, 3, 1, 2, 3, 2, 0, 3},
				},
				Material: scenemodel.Material{
					Name:      "foliage",
					BaseColor: math3d.Vec4{X: 0.25, Y: 0.65, Z: 0.25, W: 1},
					Roughness: 0.7,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
