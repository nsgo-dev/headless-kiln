package meshga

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

func TestMeshGatehouseCLIAllStylesJSON(t *testing.T) {
	styles := []string{"castle", "drawbridge", "palisade", "eastern", "scifi"}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "gatehouse",
				"-o", outPath,
				"-style", st,
				"-width", "11.0",
				"-height", "9.0",
				"-open", "0.75",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool    `json:"ok"`
				Command   string  `json:"command"`
				Output    string  `json:"output"`
				Style     string  `json:"style"`
				Width     float64 `json:"width"`
				Height    float64 `json:"height"`
				Open      float64 `json:"open"`
				Seed      int64   `json:"seed"`
				Materials int     `json:"materials"`
				Vertices  int     `json:"vertices"`
				Triangles int     `json:"triangles"`
				MinY      float64 `json:"minY"`
				MaxY      float64 `json:"maxY"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != st || doc.Width != 11.0 || doc.Height != 9.0 || doc.Open != 0.75 {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if doc.Materials != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want 0", doc.MinY)
			}
			if doc.MaxY < doc.Height {
				t.Fatalf("MaxY = %v, want >= %v", doc.MaxY, doc.Height)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != 3 {
				t.Fatalf("decoded materials = %d, want 3", len(parsed.Materials))
			}
		})
	}
}

func TestMeshGatehouseCLITextAndOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "gatehouse",
		"-o", outPath,
		"-style", "drawbridge",
		"-open", "1",
		"-wall-color", "#848078",
		"-gate-color", "#664422",
		"-trim-color", "#282C30",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "drawbridge gatehouse") || !strings.Contains(line, "open=1") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshGatehouseCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "gatehouse"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "gatehouse", "-o", outPath, "extra"}, ExitUsage},
		{"bad_width", []string{"gen", "mesh", "gatehouse", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad_height", []string{"gen", "mesh", "gatehouse", "-o", outPath, "-height", "-5"}, ExitUsage},
		{"open_low", []string{"gen", "mesh", "gatehouse", "-o", outPath, "-open", "-0.2"}, ExitUsage},
		{"open_high", []string{"gen", "mesh", "gatehouse", "-o", outPath, "-open", "1.5"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "gatehouse", "-o", outPath, "-style", "unknown"}, ExitFailed},
		{"bad_color", []string{"gen", "mesh", "gatehouse", "-o", outPath, "-wall-color", "nope"}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
