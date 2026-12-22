package texma

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMarbleTileCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "marble_albedo.png")
	outHeight := filepath.Join(dir, "marble_height.png")
	outRough := filepath.Join(dir, "marble_rough.png")
	outMask := filepath.Join(dir, "marble_mask.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "marbletile",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-width", "64",
		"-height", "64",
		"-pattern", "octagon",
		"-mode", "albedo",
		"-cols", "4",
		"-rows", "4",
		"-grout", "0.025",
		"-veins", "1.2",
		"-color1", "#F4F0E8",
		"-color2", "#1F2229",
		"-vein-color", "#8E8A82",
		"-grout-color", "#C5B89E",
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
		OutHeight        string  `json:"outHeight"`
		OutRoughness     string  `json:"outRoughness"`
		OutMask          string  `json:"outMask"`
		Width            int     `json:"width"`
		Height           int     `json:"height"`
		Pattern          string  `json:"pattern"`
		Mode             string  `json:"mode"`
		Cols             int     `json:"cols"`
		Rows             int     `json:"rows"`
		Grout            float64 `json:"grout"`
		Veins            float64 `json:"veins"`
		Seed             int64   `json:"seed"`
		GroutFraction    float64 `json:"groutFraction"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Pattern != "octagon" || doc.Mode != "albedo" || doc.Seed != 77 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths in JSON: %+v", doc)
	}
	if doc.GroutFraction <= 0 || doc.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("unexpected metrics: groutFraction=%.4f seamlessEdgeDiff=%.4f", doc.GroutFraction, doc.SeamlessEdgeDiff)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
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

func TestTexMarbleTileCLIModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "rough.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "marbletile",
		"-o", out,
		"-width", "32",
		"-height", "32",
		"-pattern", "brick",
		"-mode", "roughness",
		"-veins", "0",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "pattern=brick") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
}

func TestTexMarbleTileCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "tex", "marbletile", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "marbletile", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-pattern", []string{"gen", "tex", "marbletile", "-o", out, "-pattern", "spiral", "-json"}, ExitUsage},
		{"bad-mode", []string{"gen", "tex", "marbletile", "-o", out, "-mode", "ao", "-json"}, ExitUsage},
		{"zero-width", []string{"gen", "tex", "marbletile", "-o", out, "-width", "0", "-json"}, ExitUsage},
		{"bad-grout", []string{"gen", "tex", "marbletile", "-o", out, "-grout", "0.5", "-json"}, ExitUsage},
		{"bad-veins", []string{"gen", "tex", "marbletile", "-o", out, "-veins", "3.0", "-json"}, ExitUsage},
		{"bad-color", []string{"gen", "tex", "marbletile", "-o", out, "-width", "32", "-height", "32", "-color1", "invalid", "-json"}, ExitFailed},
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
