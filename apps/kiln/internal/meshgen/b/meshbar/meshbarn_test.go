package meshbar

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

func TestMeshBarnCLIJSONAndGLB(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "gambrel_silo.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "barn",
		"-o", outPath,
		"-style", "gambrel",
		"-width", "9",
		"-depth", "13",
		"-height", "9",
		"-silo",
		"-wall-color", "#A02820",
		"-roof-color", "#363A3E",
		"-trim-color", "#F4F1EA",
		"-seed", "23",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool     `json:"ok"`
		Command   string   `json:"command"`
		Output    string   `json:"output"`
		Style     string   `json:"style"`
		Width     float64  `json:"width"`
		Depth     float64  `json:"depth"`
		Height    float64  `json:"height"`
		Silo      bool     `json:"silo"`
		Seed      int64    `json:"seed"`
		Vertices  int      `json:"vertices"`
		Triangles int      `json:"triangles"`
		Materials []string `json:"materials"`
		MinY      float64  `json:"minY"`
		MaxY      float64  `json:"maxY"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "gambrel" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if !doc.Silo || doc.Seed != 23 || doc.Width != 9 || doc.Depth != 13 || doc.Height != 9 {
		t.Fatalf("unexpected options in report: %+v", doc)
	}
	if doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) < 3 {
		t.Fatalf("unexpected geometry stats: %+v", doc)
	}
	if math.Abs(doc.MinY) > 1e-4 {
		t.Fatalf("MinY = %v, want 0", doc.MinY)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(doc.Materials) {
		t.Fatalf("decoded glb mismatch: meshes=%d mats=%d want=%d",
			len(parsed.Meshes), len(parsed.Materials), len(doc.Materials))
	}
}

func TestMeshBarnCLIAllStylesTextOutput(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"gambrel", "silo", "stable", "shed", "granary"} {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gen", "mesh", "barn", "-o", outPath, "-style", style}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s", style, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), style+" barn") {
				t.Fatalf("unexpected text output for %s: %q", style, stdout.String())
			}
			if _, err := os.Stat(outPath); err != nil {
				t.Fatalf("expected output file %s: %v", outPath, err)
			}
		})
	}
}

func TestMeshBarnCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantExit int
	}{
		{"missing-o", []string{"gen", "mesh", "barn"}, ExitUsage},
		{"extra-pos-arg", []string{"gen", "mesh", "barn", "-o", outPath, "extra"}, ExitUsage},
		{"neg-width", []string{"gen", "mesh", "barn", "-o", outPath, "-width", "-1"}, ExitUsage},
		{"neg-depth", []string{"gen", "mesh", "barn", "-o", outPath, "-depth", "-1"}, ExitUsage},
		{"neg-height", []string{"gen", "mesh", "barn", "-o", outPath, "-height", "-1"}, ExitUsage},
		{"bad-style", []string{"gen", "mesh", "barn", "-o", outPath, "-style", "unknown"}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantExit {
				t.Fatalf("%s: exit %d, want %d (stderr=%s)", tc.name, code, tc.wantExit, stderr.String())
			}
		})
	}
}
