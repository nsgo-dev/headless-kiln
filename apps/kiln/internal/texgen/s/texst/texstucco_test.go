package texst

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexStuccoCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "stucco_albedo.png")
	outNormal := filepath.Join(dir, "stucco_normal.png")
	outRough := filepath.Join(dir, "stucco_rough.png")
	outHeight := filepath.Join(dir, "stucco_height.png")
	outAO := filepath.Join(dir, "stucco_ao.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "stucco",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRough,
		"-out-height", outHeight,
		"-out-ao", outAO,
		"-width", "64",
		"-height", "64",
		"-preset", "tuscan",
		"-mode", "albedo",
		"-scale", "4",
		"-trowel", "0.7",
		"-grit", "0.5",
		"-cracks", "0.3",
		"-weathering", "0.4",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc struct {
		OK               bool    `json:"ok"`
		Command          string  `json:"command"`
		Output           string  `json:"output"`
		OutNormal        string  `json:"outNormal"`
		OutRoughness     string  `json:"outRoughness"`
		OutHeight        string  `json:"outHeight"`
		OutAO            string  `json:"outAO"`
		Width            int     `json:"width"`
		Height           int     `json:"height"`
		Preset           string  `json:"preset"`
		Mode             string  `json:"mode"`
		Scale            float64 `json:"scale"`
		TrowelStrength   float64 `json:"trowelStrength"`
		Grit             float64 `json:"grit"`
		CrackDensity     float64 `json:"crackDensity"`
		Weathering       float64 `json:"weathering"`
		Seed             int64   `json:"seed"`
		MeanLuminance    float64 `json:"meanLuminance"`
		MeanRoughness    float64 `json:"meanRoughness"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Preset != "tuscan" || doc.Mode != "albedo" || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutNormal != outNormal || doc.OutRoughness != outRough || doc.OutHeight != outHeight || doc.OutAO != outAO {
		t.Fatalf("unexpected output paths in JSON: %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("unexpected seamlessEdgeDiff=%.4f", doc.SeamlessEdgeDiff)
	}

	for _, p := range []string{outAlbedo, outNormal, outRough, outHeight, outAO} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
		}
	}
}

func TestTexStuccoCLIModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "venetian_normal.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "stucco",
		"-o", out,
		"-width", "32",
		"-height", "32",
		"-preset", "venetian",
		"-mode", "normal",
		"-cracks", "0",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=venetian") || !strings.Contains(stdout.String(), "mode=normal") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestTexStuccoCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "stucco", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "stucco", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "stucco", "-o", out, "-preset", "concrete", "-json"}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "stucco", "-o", out, "-mode", "metallic", "-json"}, ExitUsage},
		{"zero-width", []string{"gen", "tex", "stucco", "-o", out, "-width", "0", "-json"}, ExitUsage},
		{"bad-scale", []string{"gen", "tex", "stucco", "-o", out, "-scale", "0.1", "-json"}, ExitUsage},
		{"bad-trowel", []string{"gen", "tex", "stucco", "-o", out, "-trowel", "1.5", "-json"}, ExitUsage},
		{"bad-grit", []string{"gen", "tex", "stucco", "-o", out, "-grit", "-0.2", "-json"}, ExitUsage},
		{"bad-cracks", []string{"gen", "tex", "stucco", "-o", out, "-cracks", "2.0", "-json"}, ExitUsage},
		{"bad-weathering", []string{"gen", "tex", "stucco", "-o", out, "-weathering", "1.2", "-json"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, tc.wantCode, stderr.String(), stdout.String())
			}
			var doc struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				Error   string `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid JSON error envelope: %v\nraw: %s", tc.name, err, stdout.String())
			}
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("%s: unexpected JSON error envelope: %+v", tc.name, doc)
			}
		})
	}
}
