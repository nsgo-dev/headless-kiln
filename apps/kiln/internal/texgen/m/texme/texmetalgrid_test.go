package texme

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMetalGridCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "fence_albedo.png")
	outHeight := filepath.Join(dir, "fence_height.png")
	outRough := filepath.Join(dir, "fence_roughness.png")
	outMask := filepath.Join(dir, "fence_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "metalgrid",
		"-width", "96",
		"-height", "96",
		"-style", "chainlink",
		"-mode", "albedo",
		"-scale", "8",
		"-thickness", "0.24",
		"-rust", "0.2",
		"-metal-color", "#BAC2CA",
		"-rust-color", "#8F421C",
		"-seed", "17",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex metalgrid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmgrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "chainlink" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Scale != 8 || !doc.Transparent || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.OpenFraction <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outAlbedo)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 96 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}
	hasTransparentHole := false
	for i := 0; i < len(gotAlbedo.Pix); i += 4 {
		if gotAlbedo.Pix[i+3] == 0 {
			hasTransparentHole = true
			break
		}
	}
	if !hasTransparentHole {
		t.Fatalf("expected default -transparent=true to emit A=0 open holes in albedo PNG")
	}

	for _, auxPath := range []string{outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, auxPath)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("unexpected aux map size for %s: %v", auxPath, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
				t.Fatalf("%s: expected opaque grayscale pixel, got (%d,%d,%d,%d)", auxPath, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
			}
		}
	}

	// Plain text output with -transparent=false on another style and mode.
	outHex := filepath.Join(dir, "hex_opaque.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "metalgrid",
		"-width", "64",
		"-height", "64",
		"-style", "hexgrille",
		"-mode", "albedo",
		"-transparent=false",
		"-o", outHex,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex metalgrid hexgrille exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHex) || !strings.Contains(stdout.String(), "style=hexgrille") || !strings.Contains(stdout.String(), "mode=albedo") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHex := clikittest.ReadNRGBA(t, outHex)
	for i := 0; i < len(gotHex.Pix); i += 4 {
		if gotHex.Pix[i+3] != 255 {
			t.Fatalf("expected opaque alpha with -transparent=false, got %d", gotHex.Pix[i+3])
		}
	}
}

func TestTexMetalGridCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "metalgrid"},
		{"gen", "tex", "metalgrid", "extra-arg", "-o", outPath},
		{"gen", "tex", "metalgrid", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "metalgrid", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "metalgrid", "-width", "0", "-o", outPath},
		{"gen", "tex", "metalgrid", "-width", "8192", "-o", outPath},
		{"gen", "tex", "metalgrid", "-height", "0", "-o", outPath},
		{"gen", "tex", "metalgrid", "-height", "8192", "-o", outPath},
		{"gen", "tex", "metalgrid", "-scale", "0", "-o", outPath},
		{"gen", "tex", "metalgrid", "-scale", "128", "-o", outPath},
		{"gen", "tex", "metalgrid", "-thickness", "0.02", "-o", outPath},
		{"gen", "tex", "metalgrid", "-thickness", "0.75", "-o", outPath},
		{"gen", "tex", "metalgrid", "-rust", "-0.1", "-o", outPath},
		{"gen", "tex", "metalgrid", "-rust", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
