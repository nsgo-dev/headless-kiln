package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGravelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "gravel_albedo.png")
	outHeight := filepath.Join(dir, "gravel_height.png")
	outRough := filepath.Join(dir, "gravel_rough.png")
	outMask := filepath.Join(dir, "gravel_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "gravel",
		"-width", "96",
		"-height", "64",
		"-style", "river",
		"-mode", "albedo",
		"-scale", "10",
		"-wet", "0.6",
		"-color1", "#a39888",
		"-color2", "#4e585d",
		"-soil-color", "#2b2620",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gravel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgrvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "river" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 10 || doc.Wet != 0.6 || doc.Seed != 23 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.StoneFraction <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outAlbedo)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 64 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}
	for _, auxPath := range []string{outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, auxPath)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 64 {
			t.Fatalf("unexpected aux map size for %s: %v", auxPath, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", auxPath, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Plain text output across another style & mode.
	outScree := filepath.Join(dir, "scree_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "gravel",
		"-width", "64",
		"-height", "64",
		"-style", "scree",
		"-mode", "height",
		"-o", outScree,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gravel scree exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outScree) || !strings.Contains(stdout.String(), "style=scree") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexGravelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "gravel"},
		{"gen", "tex", "gravel", "extra-arg", "-o", outPath},
		{"gen", "tex", "gravel", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "gravel", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "gravel", "-width", "0", "-o", outPath},
		{"gen", "tex", "gravel", "-width", "8192", "-o", outPath},
		{"gen", "tex", "gravel", "-height", "0", "-o", outPath},
		{"gen", "tex", "gravel", "-height", "8192", "-o", outPath},
		{"gen", "tex", "gravel", "-scale", "1", "-o", outPath},
		{"gen", "tex", "gravel", "-scale", "128", "-o", outPath},
		{"gen", "tex", "gravel", "-wet", "-0.1", "-o", outPath},
		{"gen", "tex", "gravel", "-wet", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
