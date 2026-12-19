package clitest3

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// writeAtlasLODFixture writes a .glb holding a checkered board, its texture repeated repeat times along X, with a coarser Board_LOD1 level beside a gold trim.
func WriteAtlasLODFixture(t *testing.T, dir string, repeat float32) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			c := color.NRGBA{R: 20, G: 40, B: 200, A: 255}
			if (x/8+y/8)%2 == 1 {
				c = color.NRGBA{R: 240, G: 240, B: 40, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	checker := scenemodel.Material{Name: "Checker", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5, BaseColorTexture: &scenemodel.Texture{
		Name: "checker.png", Image: img, Sampler: render3d.SamplerOptions{MinFilter: gpu.FilterNearest, MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat},
	}}
	gold := scenemodel.Material{Name: "Gold", BaseColor: math3d.Vec4{X: 1, Y: 0.7, Z: 0.1, W: 1}, Roughness: 0.5, Metallic: 1}

	root := scene3d.NewNode("root")
	boardN, trimN := scene3d.NewNode("Board"), scene3d.NewNode("Trim")
	trimN.SetPosition(math3d.Vec3{Y: 2})
	_ = root.AddChild(boardN)
	_ = root.AddChild(trimN)
	fine, coarse := clitest1.AtlasLODGrid(4, 2, repeat), clitest1.AtlasLODGrid(1, 1, repeat)
	board := scenemodel.Part{Mesh: fine, MeshID: 1, MaterialID: 1, Material: checker, LODs: []scenemodel.PartLOD{
		{Mesh: fine, MeshID: 1, MinScreenRatio: 0.4, Triangles: 16, Vertices: uint32(len(fine.Positions))},
		{Mesh: coarse, MeshID: 3, Triangles: 2, Vertices: uint32(len(coarse.Positions))},
	}}
	trim := clitest1.AtlasLODGrid(1, 1, 1)
	trim.UVs = nil
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: boardN, Object: "Board", Parts: []scenemodel.Part{board}},
			{Node: trimN, Object: "Trim", Parts: []scenemodel.Part{{Mesh: trim, MeshID: 2, MaterialID: 2, Material: gold}}},
		},
		Meshes: 3, Materials: 2,
		Objects: map[string]*scene3d.Node{"Board": boardN, "Trim": trimN},
	}
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{LODs: true}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fmt.Sprintf("board-%g.glb", repeat))
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
