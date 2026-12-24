package texsh

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexShingleCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "shingle_albedo.png")
	outNormal := filepath.Join(dir, "shingle_normal.png")
	outRough := filepath.Join(dir, "shingle_rough.png")
	outHeight := filepath.Join(dir, "shingle_height.png")
	outAO := filepath.Join(dir, "shingle_ao.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "shingle",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRough,
		"-out-height", outHeight,
		"-out-ao", outAO,
		"-width", "64",
		"-height", "64",
		"-preset", "cedar",
		"-mode", "albedo",
		"-rows", "6",
		"-cols", "6",
		"-overlap", "0.4",
		"-grain-strength", "0.75",
		"-weathering", "0.3",
		"-moss-amount", "0.25",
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
		Rows             int     `json:"rows"`
		Cols             int     `json:"cols"`
		Overlap          float64 `json:"overlap"`
		GrainStrength    float64 `json:"grainStrength"`
		Weathering       float64 `json:"weathering"`
		MossAmount       float64 `json:"mossAmount"`
		Seed             int64   `json:"seed"`
		MeanAO           float64 `json:"meanAO"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Preset != "cedar" || doc.Mode != "albedo" || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutNormal != outNormal || doc.OutRoughness != outRough || doc.OutHeight != outHeight || doc.OutAO != outAO {
		t.Fatalf("unexpected output paths in JSON: %+v", doc)
	}
	if doc.MeanAO <= 0.3 || doc.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("unexpected metrics: meanAO=%.4f seamlessEdgeDiff=%.4f", doc.MeanAO, doc.SeamlessEdgeDiff)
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

func TestTexShingleCLITextOutputAndModes(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "normal.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "shingle",
		"-o", out,
		"-width", "32",
		"-height", "32",
		"-preset", "diamond",
		"-mode", "normal",
		"-moss-amount", "0",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=diamond") || !strings.Contains(stdout.String(), "mode=normal") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestTexShingleCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "shingle", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "shingle", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "shingle", "-o", out, "-preset", "bamboo", "-json"}, ExitUsage},
		{"moved-preset", []string{"gen", "tex", "shingle", "-o", out, "-preset", "fishscale", "-json"}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "shingle", "-o", out, "-mode", "metallic", "-json"}, ExitUsage},
		{"small-width", []string{"gen", "tex", "shingle", "-o", out, "-width", "4", "-json"}, ExitUsage},
		{"bad-rows", []string{"gen", "tex", "shingle", "-o", out, "-rows", "1", "-json"}, ExitUsage},
		{"bad-overlap", []string{"gen", "tex", "shingle", "-o", out, "-overlap", "0.95", "-json"}, ExitUsage},
		{"bad-grain", []string{"gen", "tex", "shingle", "-o", out, "-grain-strength", "2.0", "-json"}, ExitUsage},
		{"bad-weathering", []string{"gen", "tex", "shingle", "-o", out, "-weathering", "-0.1", "-json"}, ExitUsage},
		{"bad-moss", []string{"gen", "tex", "shingle", "-o", out, "-moss-amount", "1.5", "-json"}, ExitUsage},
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
