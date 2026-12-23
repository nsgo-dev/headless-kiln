package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDenimCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "denim_albedo.png")
	outHeight := filepath.Join(dir, "denim_height.png")
	outRough := filepath.Join(dir, "denim_rough.png")
	outMask := filepath.Join(dir, "denim_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "denim",
		"-width", "96",
		"-height", "64",
		"-style", "denim",
		"-mode", "albedo",
		"-scale", "24",
		"-wear", "0.35",
		"-warp-color", "#1d3254",
		"-weft-color", "#ddd7ca",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex denim exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tdnmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "denim" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 24 || doc.Seed != 23 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.WarpColor != "#1d3254" || doc.WeftColor != "#ddd7ca" {
		t.Fatalf("unexpected colors: warp=%s weft=%s", doc.WarpColor, doc.WeftColor)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MeanRoughness < 0.75 {
		t.Fatalf("unexpected metrics: %+v", doc)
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
	outRipstop := filepath.Join(dir, "ripstop_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "denim",
		"-width", "64",
		"-height", "64",
		"-style", "ripstop",
		"-mode", "roughness",
		"-scale", "16",
		"-wear", "0.1",
		"-o", outRipstop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex denim ripstop exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRipstop) || !strings.Contains(stdout.String(), "style=ripstop") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexDenimCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "denim"},
		{"gen", "tex", "denim", "extra-arg", "-o", outPath},
		{"gen", "tex", "denim", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "denim", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "denim", "-width", "0", "-o", outPath},
		{"gen", "tex", "denim", "-width", "8192", "-o", outPath},
		{"gen", "tex", "denim", "-height", "0", "-o", outPath},
		{"gen", "tex", "denim", "-height", "8192", "-o", outPath},
		{"gen", "tex", "denim", "-scale", "2", "-o", outPath},
		{"gen", "tex", "denim", "-scale", "512", "-o", outPath},
		{"gen", "tex", "denim", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "denim", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
