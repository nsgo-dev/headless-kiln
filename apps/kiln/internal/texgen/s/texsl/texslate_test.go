package texsl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSlateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "slate_albedo.png")
	outHeight := filepath.Join(dir, "slate_height.png")
	outRough := filepath.Join(dir, "slate_rough.png")
	outMask := filepath.Join(dir, "slate_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "slate",
		"-width", "64",
		"-height", "48",
		"-style", "basalt",
		"-mode", "albedo",
		"-scale", "6",
		"-sharpness", "0.8",
		"-color1", "#444B54",
		"-color2", "#1F2329",
		"-seed", "29",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex slate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "basalt" || doc.Mode != "albedo" ||
		doc.Width != 64 || doc.Height != 48 || doc.Scale != 6 || doc.Seed != 29 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.HeightOutput != outHeight ||
		doc.RoughnessOutput != outRough || doc.MaskOutput != outMask {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.Color1 != "#444B54" || doc.Color2 != "#1F2329" {
		t.Fatalf("unexpected colors in doc: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s: unexpected size %v", p, img.Bounds())
		}
	}

	for _, p := range []string{outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, p)
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with obsidian roughness primary output.
	outObsidian := filepath.Join(dir, "obsidian_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "slate",
		"-width", "32",
		"-height", "32",
		"-style", "obsidian",
		"-mode", "roughness",
		"-o", outObsidian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex slate text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outObsidian) || !strings.Contains(stdout.String(), "style=obsidian") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexSlateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "slate"},
		{"gen", "tex", "slate", "extra-arg", "-o", outPath},
		{"gen", "tex", "slate", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "slate", "-mode", "normal", "-o", outPath},
		{"gen", "tex", "slate", "-width", "0", "-o", outPath},
		{"gen", "tex", "slate", "-height", "-8", "-o", outPath},
		{"gen", "tex", "slate", "-scale", "0", "-o", outPath},
		{"gen", "tex", "slate", "-scale", "128", "-o", outPath},
		{"gen", "tex", "slate", "-sharpness", "-0.1", "-o", outPath},
		{"gen", "tex", "slate", "-sharpness", "1.5", "-o", outPath},
		{"gen", "tex", "slate", "-color1", "invalid", "-o", outPath},
		{"gen", "tex", "slate", "-color2", "#12345", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
