package meshdi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdspWriteTestGridGLB(t *testing.T, path string) {
	t.Helper()
	const nx, nz = 2, 2
	vertsX, vertsZ := nx+1, nz+1
	positions := make([]math3d.Vec3, 0, vertsX*vertsZ)
	normals := make([]math3d.Vec3, 0, vertsX*vertsZ)
	uvs := make([]math3d.Vec2, 0, vertsX*vertsZ)
	for iz := range vertsZ {
		fz := float32(iz) / float32(nz)
		for ix := range vertsX {
			fx := float32(ix) / float32(nx)
			positions = append(positions, math3d.Vec3{X: fx, Y: 0, Z: fz})
			normals = append(normals, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: fx, Y: fz})
		}
	}
	indices := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			v00 := uint32(iz*vertsX + ix)
			v10 := v00 + 1
			v01 := v00 + uint32(vertsX)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("plane")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"plane": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "plane",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "ground",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.7,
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

func mdspWriteTestHeightPNG(t *testing.T, path string, c color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create height png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode height png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close height png: %v", err)
	}
}

func TestMeshDisplaceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "plane.glb")
	mapPath := filepath.Join(dir, "white.png")
	outPath := filepath.Join(dir, "plane-displaced.glb")
	mdspWriteTestGridGLB(t, inPath)
	mdspWriteTestHeightPNG(t, mapPath, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshdisplace", inPath,
		"-map", mapPath,
		"-strength", "0.4",
		"-midlevel", "0.5",
		"-direction", "y",
		"-channel", "luma",
		"-uv-scale", "2",
		"-pin-borders",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdisplace exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdspResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshdisplace" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 9 || doc.VerticesPinned != 8 ||
		doc.Direction != "y" || math.Abs(doc.Strength-0.4) > 1e-9 || math.Abs(doc.Midlevel-0.5) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.MaxDisplacement-0.2) > 1e-5 {
		t.Fatalf("expected center vertex displacement 0.2, got %v", doc.MaxDisplacement)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 || math.Abs(doc.BoundsMax[1]-0.2) > 1e-5 {
		t.Fatalf("expected Y bounds [0, 0.2], got [%v, %v]", doc.BoundsMin[1], doc.BoundsMax[1])
	}

	// Verify output GLB loads cleanly and displaced positions match.
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), filepath.Base(outPath), scenecore2.ImportOptions{})
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("reload displaced glb: %v", err)
	}
	maxY := float32(-1e9)
	for _, p := range sc.Built.Drawables[0].Parts[0].Mesh.Positions {
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	if math.Abs(float64(maxY)-0.2) > 1e-4 {
		t.Fatalf("expected loaded GLB max Y=0.2, got %v", maxY)
	}
}

func TestMeshDisplaceCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "plane.glb")
	mapPath := filepath.Join(dir, "white.png")
	outPath := filepath.Join(dir, "out.glb")
	mdspWriteTestGridGLB(t, inPath)
	mdspWriteTestHeightPNG(t, mapPath, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	cases := []struct {
		name string
		args []string
	}{
		{"missing-input", []string{"meshdisplace", "-map", mapPath, "-o", outPath}},
		{"missing-map", []string{"meshdisplace", inPath, "-o", outPath}},
		{"missing-output", []string{"meshdisplace", inPath, "-map", mapPath}},
		{"invalid-direction", []string{"meshdisplace", inPath, "-map", mapPath, "-direction", "diagonal", "-o", outPath}},
		{"invalid-channel", []string{"meshdisplace", inPath, "-map", mapPath, "-channel", "alpha2", "-o", outPath}},
		{"invalid-midlevel", []string{"meshdisplace", inPath, "-map", mapPath, "-midlevel", "1.5", "-o", outPath}},
		{"invalid-uv-scale", []string{"meshdisplace", inPath, "-map", mapPath, "-uv-scale", "0", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}
