package meshro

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

func TestMeshRocketCLIAllStylesJSON(t *testing.T) {
	styles := []struct {
		name       string
		wantHeight float64
		wantFins   int
	}{
		{"retro", 12.0, 3},
		{"orbital", 24.0, 4},
		{"booster", 12.0, 4},
		{"lander", 6.5, 4},
		{"missile", 8.0, 4},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			outPath := filepath.Join(dir, st.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "rocket",
				"-o", outPath,
				"-style", st.name,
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
				Height    float64 `json:"height"`
				Fins      int     `json:"fins"`
				Lit       bool    `json:"lit"`
				HullColor string  `json:"hullColor"`
				TrimColor string  `json:"trimColor"`
				GlowColor string  `json:"glowColor"`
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
			if doc.Style != st.name || doc.Height != st.wantHeight || doc.Fins != st.wantFins || !doc.Lit {
				t.Fatalf("style=%q height=%v fins=%d lit=%t, want %q / %v / %d / true",
					doc.Style, doc.Height, doc.Fins, doc.Lit, st.name, st.wantHeight, st.wantFins)
			}
			if doc.Materials != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want 0", doc.MinY)
			}
			if math.Abs(doc.MaxY-doc.Height) > 0.05*doc.Height {
				t.Fatalf("MaxY = %v, want close to %v", doc.MaxY, doc.Height)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != 4 {
				t.Fatalf("decoded materials = %d, want 4", len(parsed.Materials))
			}
		})
	}
}

func TestMeshRocketCLITextAndOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "rocket",
		"-o", outPath,
		"-style", "booster",
		"-height", "18.5",
		"-fins", "6",
		"-lit=false",
		"-hull-color", "#F0F2F5",
		"-trim-color", "#1E2228",
		"-glow-color", "#33BBFF",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "booster rocket") || !strings.Contains(line, "6 fins") || !strings.Contains(line, "lit=false") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshRocketCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "rocket"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "rocket", "-o", outPath, "extra"}, ExitUsage},
		{"neg_height", []string{"gen", "mesh", "rocket", "-o", outPath, "-height", "-3"}, ExitUsage},
		{"fins_too_low", []string{"gen", "mesh", "rocket", "-o", outPath, "-fins", "2"}, ExitUsage},
		{"fins_too_high", []string{"gen", "mesh", "rocket", "-o", outPath, "-fins", "7"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "rocket", "-o", outPath, "-style", "saucer"}, ExitFailed},
		{"bad_hull_color", []string{"gen", "mesh", "rocket", "-o", outPath, "-hull-color", "nope"}, ExitFailed},
		{"bad_trim_color", []string{"gen", "mesh", "rocket", "-o", outPath, "-trim-color", "#12"}, ExitFailed},
		{"bad_glow_color", []string{"gen", "mesh", "rocket", "-o", outPath, "-glow-color", "gggggg"}, ExitFailed},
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
