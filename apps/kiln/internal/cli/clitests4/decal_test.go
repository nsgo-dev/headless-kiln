package clitests4

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeDecalTestCylinderGLB(t *testing.T, dir string) string {
	t.Helper()
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	const radius = 0.5
	const height = 1.2
	const segs = 32
	const rings = 6
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		y := (v - 0.5) * height
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			ang := u * 2 * math.Pi
			nx, nz := math.Cos(ang), math.Sin(ang)
			positions = append(positions, math3d.Vec3{X: float32(radius * nx), Y: float32(y), Z: float32(radius * nz)})
			normals = append(normals, math3d.Vec3{X: float32(nx), Y: 0, Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := uint32(iy)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, c, b, b, c, d)
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("barrel")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"barrel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "barrel",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      "metal",
					BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
					Roughness: 0.5,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test cylinder GLB: %v", err)
	}
	path := filepath.Join(dir, "barrel.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeDecalTestStickerPNG(t *testing.T, dir string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			dx, dy := float64(x)-7.5, float64(y)-7.5
			if dx*dx+dy*dy <= 36 {
				img.SetNRGBA(x, y, color.NRGBA{R: 230, G: 50, B: 50, A: 255})
			}
		}
	}
	path := filepath.Join(dir, "sticker.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDecalCLIMergedAndDecalOnly(t *testing.T) {
	dir := t.TempDir()
	targetPath := writeDecalTestCylinderGLB(t, dir)
	stickerPath := writeDecalTestStickerPNG(t, dir)
	mergedOut := filepath.Join(dir, "merged.glb")
	onlyOut := filepath.Join(dir, "only.glb")

	// 1. Default merged mode with texture + JSON report.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"decal", targetPath,
		"-o", mergedOut,
		"-pos", "0,0,1.5",
		"-size", "0.4,0.4",
		"-subdiv", "8",
		"-offset", "0.003",
		"-texture", stickerPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("decal merged failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK            bool                    `json:"ok"`
		Command       string                  `json:"command"`
		File          string                  `json:"file"`
		Bytes         int                     `json:"bytes"`
		DecalOnly     bool                    `json:"decalOnly"`
		HitVertices   int                     `json:"hitVertices"`
		TotalVertices int                     `json:"totalVertices"`
		Triangles     int                     `json:"triangles"`
		Coverage      float64                 `json:"coverage"`
		Bounds        sceneobject.DecalBounds `json:"bounds"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("parse decal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "decal" {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.HitVertices != 81 || doc.TotalVertices != 81 || doc.Triangles != 128 || doc.Coverage != 1 {
		t.Fatalf("unexpected decal counts: %+v", doc)
	}
	if doc.Bytes <= 0 || doc.Bounds.Max[2] <= 0.5 {
		t.Fatalf("unexpected output bytes/bounds: %+v", doc)
	}

	// Reload merged GLB and verify both barrel and decal parts exist.
	loaded, ds, err := climesh.LoadMeshInput(mergedOut)
	if err != nil {
		t.Fatalf("reload merged GLB: %v (ds=%v)", err, ds)
	}
	if len(loaded.Built.Drawables) < 2 {
		t.Fatalf("expected merged GLB to have >= 2 drawables, got %d", len(loaded.Built.Drawables))
	}

	// 2. Decal-only mode with -normal, -rot, -color.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"decal", targetPath,
		"-o", onlyOut,
		"-pos", "0,0,1.5",
		"-normal",
		"-rot", "30",
		"-size", "0.35",
		"-subdiv", "6",
		"-color", "#e63946cc",
		"-decal-only",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("decal-only failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	doc = struct {
		OK            bool                    `json:"ok"`
		Command       string                  `json:"command"`
		File          string                  `json:"file"`
		Bytes         int                     `json:"bytes"`
		DecalOnly     bool                    `json:"decalOnly"`
		HitVertices   int                     `json:"hitVertices"`
		TotalVertices int                     `json:"totalVertices"`
		Triangles     int                     `json:"triangles"`
		Coverage      float64                 `json:"coverage"`
		Bounds        sceneobject.DecalBounds `json:"bounds"`
	}{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("parse decal-only json: %v", err)
	}
	if !doc.OK || !doc.DecalOnly || doc.Triangles != 72 {
		t.Fatalf("unexpected decal-only result: %+v", doc)
	}
	loadedOnly, _, err := climesh.LoadMeshInput(onlyOut)
	if err != nil {
		t.Fatalf("reload decal-only GLB: %v", err)
	}
	if len(loadedOnly.Built.Drawables) != 1 {
		t.Fatalf("expected decal-only GLB to have 1 drawable, got %d", len(loadedOnly.Built.Drawables))
	}
}

func TestDecalCLIValidation(t *testing.T) {
	cases := [][]string{
		{"decal"},
		{"decal", "target.glb"},
		{"decal", "target.glb", "-o", "out.obj"},
		{"decal", "target.glb", "-o", "out.glb", "-pos", "1,2"},
		{"decal", "target.glb", "-o", "out.glb", "-dir", "0,0,0"},
		{"decal", "target.glb", "-o", "out.glb", "-size", "-1,1"},
		{"decal", "target.glb", "-o", "out.glb", "-subdiv", "0"},
		{"decal", "target.glb", "-o", "out.glb", "-color", "not-a-color"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
