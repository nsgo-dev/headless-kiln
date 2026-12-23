package meshmu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshMuseumCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPyramid := filepath.Join(dir, "pyramid.glb")

	// JSON run for Louvre-style glass-pyramid courtyard museum.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "museum",
		"-preset", "pyramid",
		"-length", "38",
		"-width", "30",
		"-height", "18",
		"-columns", "8",
		"-banners", "4",
		"-pedestals", "4",
		"-segments", "24",
		"-seed", "7",
		"-stone-color", "#e2dacb",
		"-glass-color", "#84b8d0",
		"-metal-color", "#4e565d",
		"-banner-color", "#a1242b",
		"-accent-color", "#d8b048",
		"-json",
		"-o", outPyramid,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh museum pyramid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmsmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPyramid ||
		doc.Preset != "pyramid" || doc.Columns != 8 || doc.Banners != 4 || doc.Pedestals != 4 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-18.0) > 0.15 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outPyramid)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for heist-ready interior gallery.
	outGallery := filepath.Join(dir, "gallery.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "museum",
		"-preset", "gallery",
		"-length", "24",
		"-width", "18",
		"-height", "9",
		"-pedestals", "6",
		"-o", outGallery,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh museum gallery exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGallery) || !strings.Contains(stdout.String(), "preset=gallery") || !strings.Contains(stdout.String(), "pedestals=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMuseumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "museum"},
		{"gen", "mesh", "museum", "extra.glb", "-o", outPath},
		{"gen", "mesh", "museum", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "museum", "-length", "0", "-o", outPath},
		{"gen", "mesh", "museum", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "museum", "-height", "0", "-o", outPath},
		{"gen", "mesh", "museum", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "museum", "-columns", "25", "-o", outPath},
		{"gen", "mesh", "museum", "-banners", "-1", "-o", outPath},
		{"gen", "mesh", "museum", "-banners", "17", "-o", outPath},
		{"gen", "mesh", "museum", "-pedestals", "-1", "-o", outPath},
		{"gen", "mesh", "museum", "-pedestals", "17", "-o", outPath},
		{"gen", "mesh", "museum", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "museum", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "museum", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
