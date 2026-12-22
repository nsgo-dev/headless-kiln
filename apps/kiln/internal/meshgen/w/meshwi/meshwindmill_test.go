package meshwi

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

func TestMeshWindmillCLIAllStylesJSON(t *testing.T) {
	styles := []struct {
		name       string
		wantBlades int
	}{
		{"dutch", 4},
		{"stone", 4},
		{"farm", 12},
		{"mediterranean", 4},
		{"turbine", 3},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			outPath := filepath.Join(dir, st.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "windmill",
				"-o", outPath,
				"-style", st.name,
				"-height", "9.0",
				"-blade-length", "4.5",
				"-angle", "22.5",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK          bool    `json:"ok"`
				Command     string  `json:"command"`
				Output      string  `json:"output"`
				Style       string  `json:"style"`
				Height      float64 `json:"height"`
				BladeLength float64 `json:"bladeLength"`
				Blades      int     `json:"blades"`
				Angle       float64 `json:"angle"`
				Seed        int64   `json:"seed"`
				Materials   int     `json:"materials"`
				Vertices    int     `json:"vertices"`
				Triangles   int     `json:"triangles"`
				MinY        float64 `json:"minY"`
				MaxY        float64 `json:"maxY"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != st.name || doc.Blades != st.wantBlades {
				t.Fatalf("style=%q blades=%d, want %q / %d", doc.Style, doc.Blades, st.name, st.wantBlades)
			}
			if doc.Materials != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want 0", doc.MinY)
			}
			if doc.MaxY <= doc.Height {
				t.Fatalf("MaxY = %v, want > %v", doc.MaxY, doc.Height)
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

func TestMeshWindmillCLITextAndOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "windmill",
		"-o", outPath,
		"-style", "mediterranean",
		"-blades", "8",
		"-angle", "30",
		"-wall-color", "#F4F0E8",
		"-roof-color", "#775533",
		"-sail-color", "#FFFFFF",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "mediterranean windmill") || !strings.Contains(line, "8 blades") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshWindmillCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "windmill"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "windmill", "-o", outPath, "extra"}, ExitUsage},
		{"bad_height", []string{"gen", "mesh", "windmill", "-o", outPath, "-height", "0"}, ExitUsage},
		{"blade_ge_height", []string{"gen", "mesh", "windmill", "-o", outPath, "-height", "5", "-blade-length", "5"}, ExitUsage},
		{"bad_blades", []string{"gen", "mesh", "windmill", "-o", outPath, "-blades", "1"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "windmill", "-o", outPath, "-style", "windmill99"}, ExitFailed},
		{"bad_color", []string{"gen", "mesh", "windmill", "-o", outPath, "-wall-color", "nope"}, ExitFailed},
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
