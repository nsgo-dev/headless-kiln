package texr

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTexRoofFishscaleCLIJSONAndMultiMap(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "shingle_albedo.png")
	outNormal := filepath.Join(dir, "shingle_normal.png")
	outRough := filepath.Join(dir, "shingle_rough.png")
	outHeight := filepath.Join(dir, "shingle_height.png")
	outAO := filepath.Join(dir, "shingle_ao.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "roof",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRough,
		"-out-height", outHeight,
		"-out-ao", outAO,
		"-width", "64",
		"-height", "64",
		"-mode", "fishscale",
		"-channel", "albedo",
		"-rows", "6",
		"-cols", "6",
		"-overlap", "0.4",
		"-grain-strength", "0.75",
		"-wear", "0.3",
		"-moss", "0.25",
		"-seed", "77",
		"-json",
	}, nil, &stdout, &stderr)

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
	if doc.Width != 64 || doc.Height != 64 || doc.Preset != "fishscale" || doc.Mode != "albedo" || doc.Seed != 77 {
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

func TestTexRoofFishscaleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "roof", "-mode", "fishscale"},
		{"gen", "tex", "roof", "-mode", "fishscale", "-channel", "metallic", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-channel", "ao", "-heightmap", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-width", "4", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-rows", "1", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-overlap", "0.95", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-grain-strength", "2.0", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-wear", "-0.1", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-moss", "1.5", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-finish", "tuscan-clay", "-o", out},
		{"gen", "tex", "roof", "-mode", "fishscale", "-out-mask", out, "-o", out},
		{"gen", "tex", "roof", "-overlap", "0.4", "-o", out},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
