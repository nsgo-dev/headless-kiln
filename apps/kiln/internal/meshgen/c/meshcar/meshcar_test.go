package meshcar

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

func TestMeshCarCLIAllStylesJSON(t *testing.T) {
	styles := []struct {
		name        string
		wantMinMats int
	}{
		{"sedan", 7},
		{"sports", 7},
		{"suv", 7},
		{"police", 8},
		{"hovercar", 8},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			outPath := filepath.Join(dir, st.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "car",
				"-o", outPath,
				"-style", st.name,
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
				Length    float64  `json:"length"`
				Width     float64  `json:"width"`
				Height    float64  `json:"height"`
				Lit       bool     `json:"lit"`
				Vertices  int      `json:"vertices"`
				Triangles int      `json:"triangles"`
				Materials []string `json:"materials"`
				HasUVs    bool     `json:"hasUVs"`
				Bounds    struct {
					Min [3]float64 `json:"min"`
					Max [3]float64 `json:"max"`
				} `json:"bounds"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != st.name || !doc.Lit || !doc.HasUVs {
				t.Fatalf("unexpected flags/style: %+v", doc)
			}
			if len(doc.Materials) < st.wantMinMats || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("MinY = %v, want 0", doc.Bounds.Min[1])
			}
			if doc.Length < 4.0 || doc.Length > 5.0 {
				t.Fatalf("default length = %v, want ~4.4m", doc.Length)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != len(doc.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
			}
		})
	}
}

func TestMeshCarCLITextAndOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "car",
		"-o", outPath,
		"-style", "sports",
		"-length", "5.0",
		"-lit=false",
		"-body-color", "#2266EE",
		"-glass-color", "#112233",
		"-wheel-color", "#181818",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "sports car") || !strings.Contains(line, "unlit") || !strings.Contains(line, "5.00m") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshCarCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "car"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "car", "-o", outPath, "extra"}, ExitUsage},
		{"neg_length", []string{"gen", "mesh", "car", "-o", outPath, "-length", "-1"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "car", "-o", outPath, "-style", "tank"}, ExitFailed},
		{"bad_body_color", []string{"gen", "mesh", "car", "-o", outPath, "-body-color", "nope"}, ExitFailed},
		{"bad_glass_color", []string{"gen", "mesh", "car", "-o", outPath, "-glass-color", "#123"}, ExitFailed},
		{"bad_wheel_color", []string{"gen", "mesh", "car", "-o", outPath, "-wheel-color", "zzzzzz"}, ExitFailed},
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
