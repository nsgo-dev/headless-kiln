package meshgr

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

func TestMeshGreenhouseCLIJSONAndGLB(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "victorian.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "greenhouse",
		"-o", outPath,
		"-style", "victorian",
		"-width", "5.0",
		"-depth", "7.5",
		"-height", "4.0",
		"-beds=true",
		"-frame-color", "#263830",
		"-base-color", "#C8C2B8",
		"-glass-color", "#B5DCEA",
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
		Beds      bool     `json:"beds"`
		Vertices  int      `json:"vertices"`
		Triangles int      `json:"triangles"`
		Materials []string `json:"materials"`
		MinY      float64  `json:"minY"`
		MaxY      float64  `json:"maxY"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "victorian" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if !doc.Beds || doc.Width != 5.0 || doc.Depth != 7.5 || doc.Height != 4.0 {
		t.Fatalf("unexpected options in report: %+v", doc)
	}
	if doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) < 4 {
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

func TestMeshGreenhouseCLIAllStylesTextOutput(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"garden", "victorian", "biodome", "hoop", "leanto"} {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gen", "mesh", "greenhouse", "-o", outPath, "-style", style}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s", style, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), style+" greenhouse") {
				t.Fatalf("unexpected text output for %s: %q", style, stdout.String())
			}
			if _, err := os.Stat(outPath); err != nil {
				t.Fatalf("expected output file %s: %v", outPath, err)
			}
		})
	}
}

func TestMeshGreenhouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantExit int
	}{
		{"missing-o", []string{"gen", "mesh", "greenhouse"}, ExitUsage},
		{"extra-pos-arg", []string{"gen", "mesh", "greenhouse", "-o", outPath, "extra"}, ExitUsage},
		{"bad-width", []string{"gen", "mesh", "greenhouse", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad-depth", []string{"gen", "mesh", "greenhouse", "-o", outPath, "-depth", "-2"}, ExitUsage},
		{"bad-height", []string{"gen", "mesh", "greenhouse", "-o", outPath, "-height", "0"}, ExitUsage},
		{"bad-style", []string{"gen", "mesh", "greenhouse", "-o", outPath, "-style", "unknown"}, ExitFailed},
		{"bad-color", []string{"gen", "mesh", "greenhouse", "-o", outPath, "-frame-color", "nothex"}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantExit {
				t.Fatalf("args %v: exit %d, want %d (stderr=%s)", tc.args, code, tc.wantExit, stderr.String())
			}
		})
	}
}
