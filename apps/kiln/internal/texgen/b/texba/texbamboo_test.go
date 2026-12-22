package texba

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBambooCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "bamboo_albedo.png")
	outNormal := filepath.Join(dir, "bamboo_normal.png")
	outRough := filepath.Join(dir, "bamboo_rough.png")
	outHeight := filepath.Join(dir, "bamboo_height.png")
	outAO := filepath.Join(dir, "bamboo_ao.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "bamboo",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRough,
		"-out-height", outHeight,
		"-out-ao", outAO,
		"-width", "64",
		"-height", "64",
		"-preset", "fence",
		"-mode", "albedo",
		"-poles", "8",
		"-node-freq", "3",
		"-fiber-strength", "0.6",
		"-weathering", "0.3",
		"-gloss", "0.7",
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
		Poles            int     `json:"poles"`
		NodeFreq         float64 `json:"nodeFreq"`
		FiberStrength    float64 `json:"fiberStrength"`
		Weathering       float64 `json:"weathering"`
		Gloss            float64 `json:"gloss"`
		Seed             int64   `json:"seed"`
		MeanLuminance    float64 `json:"meanLuminance"`
		MeanRoughness    float64 `json:"meanRoughness"`
		MeanAO           float64 `json:"meanAO"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Preset != "fence" || doc.Mode != "albedo" || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutNormal != outNormal || doc.OutRoughness != outRough ||
		doc.OutHeight != outHeight || doc.OutAO != outAO {
		t.Fatalf("unexpected output paths in JSON: %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.10 {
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

func TestTexBambooCLIModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "woven_normal.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "bamboo",
		"-o", out,
		"-width", "32",
		"-height", "32",
		"-preset", "woven",
		"-mode", "normal",
		"-poles", "8",
		"-fiber-strength", "0",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=woven") || !strings.Contains(stdout.String(), "mode=normal") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestTexBambooCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "bamboo", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "bamboo", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "bamboo", "-o", out, "-preset", "wicker", "-json"}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "bamboo", "-o", out, "-mode", "metallic", "-json"}, ExitUsage},
		{"small-width", []string{"gen", "tex", "bamboo", "-o", out, "-width", "4", "-json"}, ExitUsage},
		{"bad-poles", []string{"gen", "tex", "bamboo", "-o", out, "-poles", "1", "-json"}, ExitUsage},
		{"bad-node-freq", []string{"gen", "tex", "bamboo", "-o", out, "-node-freq", "25", "-json"}, ExitUsage},
		{"bad-fiber", []string{"gen", "tex", "bamboo", "-o", out, "-fiber-strength", "2.0", "-json"}, ExitUsage},
		{"bad-weathering", []string{"gen", "tex", "bamboo", "-o", out, "-weathering", "-0.5", "-json"}, ExitUsage},
		{"bad-gloss", []string{"gen", "tex", "bamboo", "-o", out, "-gloss", "1.5", "-json"}, ExitUsage},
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
