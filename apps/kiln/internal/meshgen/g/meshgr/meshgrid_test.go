package meshgr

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

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mgrdCLITestHeightmap(t *testing.T, path string) {
	t.Helper()
	const size = 9
	img := image.NewGray(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)*0.5, float64(size-1)*0.5
	maxR := math.Hypot(cx, cy)
	for y := range size {
		for x := range size {
			r := math.Hypot(float64(x)-cx, float64(y)-cy) / maxR
			h := max(0.0, 1.0-r)
			img.SetGray(x, y, color.Gray{Y: uint8(math.Round(h * 255.0))})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create heightmap: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode heightmap: %v", err)
	}
}

func TestMeshGridCLI(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "peak.png")
	outPath := filepath.Join(dir, "terrain.glb")
	mgrdCLITestHeightmap(t, hmapPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "grid",
		"-o", outPath,
		"-width", "12",
		"-depth", "8",
		"-segs-x", "6",
		"-segs-z", "4",
		"-heightmap", hmapPath,
		"-height-scale", "3.0",
		"-base-y", "0.5",
		"-uv-tile-u", "2",
		"-uv-tile-v", "2",
		"-skirt", "1.5",
		"-color", "#667755",
		"-material", "grass_chunk",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK             bool    `json:"ok"`
		Command        string  `json:"command"`
		Output         string  `json:"output"`
		Width          float64 `json:"width"`
		Depth          float64 `json:"depth"`
		SegsX          int     `json:"segsX"`
		SegsZ          int     `json:"segsZ"`
		UsedHeightmap  bool    `json:"usedHeightmap"`
		Vertices       int     `json:"vertices"`
		Triangles      int     `json:"triangles"`
		SkirtTriangles int     `json:"skirtTriangles"`
		MinY           float64 `json:"minY"`
		MaxY           float64 `json:"maxY"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if !doc.UsedHeightmap {
		t.Fatalf("UsedHeightmap = false, want true")
	}
	if doc.SkirtTriangles != 4*(6+4) {
		t.Fatalf("SkirtTriangles = %d, want %d", doc.SkirtTriangles, 4*(6+4))
	}
	if doc.Triangles != 6*4*2+doc.SkirtTriangles {
		t.Fatalf("Triangles = %d, want %d", doc.Triangles, 6*4*2+doc.SkirtTriangles)
	}
	if math.Abs(doc.MinY+1.0) > 1e-4 {
		t.Fatalf("MinY = %v, want -1.0 (baseY 0.5 - skirt 1.5)", doc.MinY)
	}
	if math.Abs(doc.MaxY-3.5) > 0.05 {
		t.Fatalf("MaxY = %v, want ≈ 3.5 (baseY 0.5 + heightScale 3.0)", doc.MaxY)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 || parsed.Materials[0].Name != "grass_chunk" {
		t.Fatalf("unexpected decoded glb: meshes=%d mats=%+v", len(parsed.Meshes), parsed.Materials)
	}
}

func TestMeshGridCLITextAndFlat(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "floor.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "grid", "-o", outPath, "-segs-x", "4", "-segs-z", "4"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("4x4 grid")) {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshGridCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing -o", []string{"gen", "mesh", "grid"}, ExitUsage},
		{"extra positional arg", []string{"gen", "mesh", "grid", "-o", outPath, "extra.glb"}, ExitUsage},
		{"zero width", []string{"gen", "mesh", "grid", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad segs-x", []string{"gen", "mesh", "grid", "-o", outPath, "-segs-x", "999"}, ExitUsage},
		{"negative skirt", []string{"gen", "mesh", "grid", "-o", outPath, "-skirt", "-1"}, ExitUsage},
		{"bad color", []string{"gen", "mesh", "grid", "-o", outPath, "-color", "zzzz"}, ExitFailed},
		{"missing heightmap", []string{"gen", "mesh", "grid", "-o", outPath, "-heightmap", filepath.Join(dir, "missing.png")}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("Run(%v) exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
