package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
)

func decodeBillboardPNG(t *testing.T, path string) (*image.NRGBA, []byte) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return out, raw
}

func countAlpha(img *image.NRGBA) (opaque, transparent int) {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 {
			opaque++
		} else {
			transparent++
		}
	}
	return opaque, transparent
}

func TestBillboardOctahedralHemiAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "sword.glb")
	if code, _, stderr := runCapture(t, "weapon", "-type", "sword", "-o", modelPath); code != ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}

	octDir1 := filepath.Join(dir, "oct1")
	meshPath1 := filepath.Join(dir, "impostor1.glb")
	code, stdout1, stderr1 := runCapture(t, "billboard",
		"-mode", "octahedral",
		"-grid", "4",
		"-hemi=true",
		"-atlas-size", "64",
		"-normals=true",
		"-depth=true",
		"-mesh", meshPath1,
		"-o", octDir1,
		"-json",
		modelPath,
	)
	if code != ExitOK {
		t.Fatalf("billboard octahedral run 1 failed (%d): %s", code, stderr1)
	}

	var doc1 billboardResult
	if err := json.Unmarshal([]byte(stdout1), &doc1); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout1)
	}
	if !doc1.OK || doc1.Command != "billboard" || doc1.Mode != "octahedral" {
		t.Fatalf("unexpected doc1: %+v", doc1)
	}
	if doc1.Device != "cpu" {
		t.Errorf("default device = %q, want cpu", doc1.Device)
	}
	if doc1.Grid != 4 || !doc1.Hemisphere || doc1.Views != 16 {
		t.Errorf("unexpected grid metadata: grid=%d hemi=%v views=%d", doc1.Grid, doc1.Hemisphere, doc1.Views)
	}
	if doc1.AtlasWidth != 64 || doc1.AtlasHeight != 64 || doc1.CellWidth != 16 || doc1.CellHeight != 16 {
		t.Errorf("unexpected atlas dims: %dx%d cell=%dx%d", doc1.AtlasWidth, doc1.AtlasHeight, doc1.CellWidth, doc1.CellHeight)
	}
	if doc1.MeshStats == nil || doc1.MeshStats.Triangles != 2 || doc1.MeshStats.Vertices != 4 {
		t.Fatalf("unexpected impostor mesh stats: %+v", doc1.MeshStats)
	}

	albedoImg1, albedoRaw1 := decodeBillboardPNG(t, filepath.Join(octDir1, "albedo.png"))
	normalImg1, normalRaw1 := decodeBillboardPNG(t, filepath.Join(octDir1, "normal.png"))
	depthImg1, depthRaw1 := decodeBillboardPNG(t, filepath.Join(octDir1, "depth.png"))

	for name, img := range map[string]*image.NRGBA{"albedo": albedoImg1, "normal": normalImg1, "depth": depthImg1} {
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Errorf("%s size = %v, want 64x64", name, img.Bounds().Size())
		}
		opaque, transparent := countAlpha(img)
		if opaque == 0 {
			t.Errorf("%s has no opaque pixels", name)
		}
		if transparent == 0 {
			t.Errorf("%s has no transparent background pixels", name)
		}
	}

	manifestRaw, err := os.ReadFile(filepath.Join(octDir1, "impostor.json"))
	if err != nil {
		t.Fatalf("read impostor.json: %v", err)
	}
	var manifest mediatexdelight.ImpostorManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("unmarshal impostor.json: %v", err)
	}
	if manifest.Grid != 4 || !manifest.Hemisphere || len(manifest.Cells) != 16 {
		t.Errorf("unexpected manifest: grid=%d hemi=%v cells=%d", manifest.Grid, manifest.Hemisphere, len(manifest.Cells))
	}
	if manifest.BoundingSphere.Radius <= 0 {
		t.Errorf("expected positive bounding sphere radius, got %v", manifest.BoundingSphere.Radius)
	}
	if manifest.ShaderParams.GridSize != 4 || manifest.Mesh != "impostor1.glb" {
		t.Errorf("unexpected shader params/mesh: %+v mesh=%q", manifest.ShaderParams, manifest.Mesh)
	}

	// Second run must be bit-exact deterministic on CPU.
	octDir2 := filepath.Join(dir, "oct2")
	code, stdout2, stderr2 := runCapture(t, "billboard",
		"-mode", "octahedral",
		"-grid", "4",
		"-hemi=true",
		"-atlas-size", "64",
		"-normals=true",
		"-depth=true",
		"-o", octDir2,
		"-json",
		modelPath,
	)
	if code != ExitOK {
		t.Fatalf("billboard octahedral run 2 failed (%d): %s", code, stderr2)
	}
	var doc2 billboardResult
	if err := json.Unmarshal([]byte(stdout2), &doc2); err != nil {
		t.Fatalf("unmarshal json 2: %v", err)
	}
	if doc1.PixelSHA256 != doc2.PixelSHA256 {
		t.Errorf("non-deterministic pixelSha256: %s != %s", doc1.PixelSHA256, doc2.PixelSHA256)
	}
	_, albedoRaw2 := decodeBillboardPNG(t, filepath.Join(octDir2, "albedo.png"))
	_, normalRaw2 := decodeBillboardPNG(t, filepath.Join(octDir2, "normal.png"))
	_, depthRaw2 := decodeBillboardPNG(t, filepath.Join(octDir2, "depth.png"))
	if !bytes.Equal(albedoRaw1, albedoRaw2) {
		t.Error("albedo.png differs across two CPU runs")
	}
	if !bytes.Equal(normalRaw1, normalRaw2) {
		t.Error("normal.png differs across two CPU runs")
	}
	if !bytes.Equal(depthRaw1, depthRaw2) {
		t.Error("depth.png differs across two CPU runs")
	}
}

func TestBillboardOctahedralFullSphereWorldNormals(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "sword.glb")
	if code, _, stderr := runCapture(t, "weapon", "-type", "sword", "-o", modelPath); code != ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}

	octDir := filepath.Join(dir, "full")
	code, stdout, stderr := runCapture(t, "billboard",
		"-mode", "octahedral",
		"-grid", "4",
		"-hemi=false",
		"-normal-space", "world",
		"-atlas-size", "64",
		"-o", octDir,
		"-json",
		modelPath,
	)
	if code != ExitOK {
		t.Fatalf("billboard full-sphere failed (%d): %s", code, stderr)
	}
	var doc billboardResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Hemisphere || doc.NormalSpace != "world" {
		t.Errorf("unexpected doc: hemi=%v normalSpace=%q", doc.Hemisphere, doc.NormalSpace)
	}

	raw, err := os.ReadFile(filepath.Join(octDir, "impostor.json"))
	if err != nil {
		t.Fatalf("read impostor.json: %v", err)
	}
	var m mediatexdelight.ImpostorManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal impostor.json: %v", err)
	}
	hasNegY := false
	for _, c := range m.Cells {
		if c.Direction[1] < -0.1 {
			hasNegY = true
			break
		}
	}
	if !hasNegY {
		t.Error("expected full-sphere impostor.json to include lower-hemisphere directions")
	}
}

func TestBillboardCrossCardModes(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "sword.glb")
	if code, _, stderr := runCapture(t, "weapon", "-type", "sword", "-o", modelPath); code != ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}

	cases := []struct {
		mode      string
		wantViews int
		wantTris  int
	}{
		{"quad", 1, 2},
		{"cross", 2, 4},
		{"tri", 3, 6},
	}

	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			outGLB := filepath.Join(dir, tc.mode+".glb")
			code, stdout, stderr := runCapture(t, "billboard",
				"-mode", tc.mode,
				"-atlas-size", "96",
				"-o", outGLB,
				"-json",
				modelPath,
			)
			if code != ExitOK {
				t.Fatalf("billboard %s failed (%d): %s", tc.mode, code, stderr)
			}
			var doc billboardResult
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatalf("unmarshal json: %v", err)
			}
			if !doc.OK || doc.Mode != tc.mode || doc.Views != tc.wantViews {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.MeshStats == nil || doc.MeshStats.Triangles != tc.wantTris {
				t.Fatalf("mesh tris = %+v, want %d", doc.MeshStats, tc.wantTris)
			}

			albedoImg, _ := decodeBillboardPNG(t, doc.Albedo)
			opaque, _ := countAlpha(albedoImg)
			if opaque == 0 {
				t.Errorf("%s albedo atlas has no opaque pixels", tc.mode)
			}

			reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), tc.mode+".glb", scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("reload %s: %v (diags: %v)", outGLB, err, ds)
			}
			var gotTris int
			for _, d := range reloaded.Built.Drawables {
				for _, p := range d.Parts {
					gotTris += len(p.Mesh.Indices) / 3
				}
			}
			if gotTris != tc.wantTris {
				t.Errorf("reloaded GLB tris = %d, want %d", gotTris, tc.wantTris)
			}
		})
	}
}

func TestBillboardUsageErrors(t *testing.T) {
	cases := [][]string{
		{"billboard"},
		{"billboard", "-mode", "invalid", "a.glb"},
		{"billboard", "-mode", "octahedral", "-grid", "1", "a.glb"},
		{"billboard", "-mode", "octahedral", "-grid", "8", "-atlas-size", "16", "a.glb"},
		{"billboard", "-mode", "cross", "-mesh", "card.glb", "a.glb"},
		{"billboard", "-mode", "cross", "-o", "not_glb.png", "a.glb"},
		{"billboard", "-mode", "cross", "-shader", "wgsl", "a.glb"},
		{"billboard", "-shader", "hlsl", "a.glb"},
		{"billboard", "-shader-out", "shaders", "a.glb"},
	}
	for _, args := range cases {
		if code, _, _ := runCapture(t, args...); code != ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (%d)", args, code, ExitUsage)
		}
	}
}
