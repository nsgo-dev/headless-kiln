package text

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexThatchCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "thatch_albedo.png")
	outNormal := filepath.Join(dir, "thatch_normal.png")
	outRough := filepath.Join(dir, "thatch_rough.png")
	outHeight := filepath.Join(dir, "thatch_height.png")
	outAO := filepath.Join(dir, "thatch_ao.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "thatch",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRough,
		"-out-height", outHeight,
		"-out-ao", outAO,
		"-width", "64",
		"-height", "64",
		"-preset", "mossy",
		"-mode", "albedo",
		"-scale", "1.0",
		"-tiers", "4",
		"-stalk-density", "1.2",
		"-weathering", "0.4",
		"-moss-amount", "0.6",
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
		Tiers            int     `json:"tiers"`
		StalkDensity     float64 `json:"stalkDensity"`
		Weathering       float64 `json:"weathering"`
		MossAmount       float64 `json:"mossAmount"`
		Seed             int64   `json:"seed"`
		MossCoverage     float64 `json:"mossCoverage"`
		MeanAO           float64 `json:"meanAO"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Preset != "mossy" || doc.Mode != "albedo" || doc.Tiers != 4 || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutNormal != outNormal || doc.OutRoughness != outRough || doc.OutHeight != outHeight || doc.OutAO != outAO {
		t.Fatalf("unexpected output paths in JSON: %+v", doc)
	}
	if doc.MossCoverage <= 0 || doc.MeanAO <= 0 || doc.SeamlessEdgeDiff > 0.14 {
		t.Fatalf("unexpected metrics: mossCoverage=%.4f meanAO=%.4f seamlessEdgeDiff=%.4f", doc.MossCoverage, doc.MeanAO, doc.SeamlessEdgeDiff)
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

func TestTexThatchCLIModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "kayabuki_normal.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "thatch",
		"-o", out,
		"-width", "32",
		"-height", "32",
		"-preset", "kayabuki",
		"-mode", "normal",
		"-tiers", "6",
		"-moss-amount", "0",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=kayabuki") || !strings.Contains(stdout.String(), "mode=normal") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestTexThatchCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "thatch", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "thatch", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "thatch", "-o", out, "-preset", "bamboo", "-json"}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "thatch", "-o", out, "-mode", "metallic", "-json"}, ExitUsage},
		{"zero-width", []string{"gen", "tex", "thatch", "-o", out, "-width", "0", "-json"}, ExitUsage},
		{"bad-scale", []string{"gen", "tex", "thatch", "-o", out, "-scale", "10.0", "-json"}, ExitUsage},
		{"bad-tiers", []string{"gen", "tex", "thatch", "-o", out, "-tiers", "0", "-json"}, ExitUsage},
		{"bad-density", []string{"gen", "tex", "thatch", "-o", out, "-stalk-density", "0.1", "-json"}, ExitUsage},
		{"bad-weathering", []string{"gen", "tex", "thatch", "-o", out, "-weathering", "1.5", "-json"}, ExitUsage},
		{"bad-moss", []string{"gen", "tex", "thatch", "-o", out, "-moss-amount", "-0.2", "-json"}, ExitUsage},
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
