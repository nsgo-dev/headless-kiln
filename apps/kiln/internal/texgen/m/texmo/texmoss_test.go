package texmo

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMossCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "moss_albedo.png")
	outHeight := filepath.Join(dir, "moss_height.png")
	outRough := filepath.Join(dir, "moss_rough.png")
	outMask := filepath.Join(dir, "moss_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "moss",
		"-width", "96",
		"-height", "64",
		"-style", "lichen",
		"-mode", "albedo",
		"-scale", "6",
		"-coverage", "0.7",
		"-moss-color1", "#6c9e3d",
		"-moss-color2", "#2d511c",
		"-base-color", "#3b3a38",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex moss exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmssResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "lichen" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 6 || doc.Coverage != 0.7 || doc.Seed != 23 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MossFraction <= 0 {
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
	outRuin := filepath.Join(dir, "ruin_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "moss",
		"-width", "64",
		"-height", "64",
		"-style", "ruin",
		"-mode", "roughness",
		"-coverage", "0.5",
		"-o", outRuin,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex moss ruin exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRuin) || !strings.Contains(stdout.String(), "style=ruin") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexMossCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "moss"},
		{"gen", "tex", "moss", "extra-arg", "-o", outPath},
		{"gen", "tex", "moss", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "moss", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "moss", "-width", "0", "-o", outPath},
		{"gen", "tex", "moss", "-width", "8192", "-o", outPath},
		{"gen", "tex", "moss", "-height", "0", "-o", outPath},
		{"gen", "tex", "moss", "-height", "8192", "-o", outPath},
		{"gen", "tex", "moss", "-scale", "0", "-o", outPath},
		{"gen", "tex", "moss", "-scale", "100", "-o", outPath},
		{"gen", "tex", "moss", "-coverage", "-0.1", "-o", outPath},
		{"gen", "tex", "moss", "-coverage", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails execution (non-OK exit).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "moss", "-moss-color1", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code == ExitOK {
		t.Fatalf("expected non-OK exit for invalid hex color, got ExitOK")
	}
}
