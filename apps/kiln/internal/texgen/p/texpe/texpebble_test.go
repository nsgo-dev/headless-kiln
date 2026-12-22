package texpe

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPebbleCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "pebble_albedo.png")
	outNormal := filepath.Join(dir, "pebble_normal.png")
	outRough := filepath.Join(dir, "pebble_rough.png")
	outHeight := filepath.Join(dir, "pebble_height.png")
	outAO := filepath.Join(dir, "pebble_ao.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "pebble",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRough,
		"-out-height", outHeight,
		"-out-ao", outAO,
		"-width", "64",
		"-height", "64",
		"-preset", "mosaic",
		"-mode", "albedo",
		"-scale", "1.25",
		"-density", "0.82",
		"-roundness", "0.7",
		"-wetness", "0.25",
		"-color-variation", "0.6",
		"-grout-depth", "0.75",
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
		Density          float64 `json:"density"`
		Roundness        float64 `json:"roundness"`
		Wetness          float64 `json:"wetness"`
		ColorVariation   float64 `json:"colorVariation"`
		GroutDepth       float64 `json:"groutDepth"`
		Seed             int64   `json:"seed"`
		PebbleCoverage   float64 `json:"pebbleCoverage"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Preset != "mosaic" || doc.Mode != "albedo" || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutNormal != outNormal || doc.OutRoughness != outRough || doc.OutHeight != outHeight || doc.OutAO != outAO {
		t.Fatalf("unexpected output paths in JSON: %+v", doc)
	}
	if doc.PebbleCoverage <= 0.1 || doc.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("unexpected metrics: coverage=%.4f seamlessEdgeDiff=%.4f", doc.PebbleCoverage, doc.SeamlessEdgeDiff)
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

func TestTexPebbleCLIModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "normal.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "pebble",
		"-o", out,
		"-width", "32",
		"-height", "32",
		"-preset", "stream",
		"-mode", "normal",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=stream") || !strings.Contains(stdout.String(), "mode=normal") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	// Stream preset default wetness (0.85) should apply when -wetness is omitted.
	if !strings.Contains(stdout.String(), "wetness=0.85") {
		t.Fatalf("expected preset default wetness=0.85 in text output, got: %s", stdout.String())
	}
}

func TestTexPebbleCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "pebble", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "pebble", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "pebble", "-o", out, "-preset", "lava", "-json"}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "pebble", "-o", out, "-mode", "emissive", "-json"}, ExitUsage},
		{"zero-width", []string{"gen", "tex", "pebble", "-o", out, "-width", "0", "-json"}, ExitUsage},
		{"bad-scale", []string{"gen", "tex", "pebble", "-o", out, "-scale", "10", "-json"}, ExitUsage},
		{"bad-density", []string{"gen", "tex", "pebble", "-o", out, "-density", "0.01", "-json"}, ExitUsage},
		{"bad-roundness", []string{"gen", "tex", "pebble", "-o", out, "-roundness", "1.5", "-json"}, ExitUsage},
		{"bad-wetness", []string{"gen", "tex", "pebble", "-o", out, "-wetness", "-0.1", "-json"}, ExitUsage},
		{"bad-color-variation", []string{"gen", "tex", "pebble", "-o", out, "-color-variation", "2.0", "-json"}, ExitUsage},
		{"bad-grout-depth", []string{"gen", "tex", "pebble", "-o", out, "-grout-depth", "-0.5", "-json"}, ExitUsage},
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
