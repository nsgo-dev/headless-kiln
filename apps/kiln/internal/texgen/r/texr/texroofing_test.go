package texr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexRoofingCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "roof_albedo.png")
	outHeight := filepath.Join(dir, "roof_height.png")
	outRough := filepath.Join(dir, "roof_rough.png")
	outMask := filepath.Join(dir, "roof_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "roofing",
		"-width", "64",
		"-height", "48",
		"-style", "terracotta",
		"-mode", "albedo",
		"-rows", "4",
		"-cols", "4",
		"-moss", "0.25",
		"-wear", "0.3",
		"-color1", "#C45B38",
		"-color2", "#8E3B22",
		"-moss-color", "#3F6A2E",
		"-seed", "17",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex roofing exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trfgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "terracotta" || doc.Mode != "albedo" ||
		doc.Width != 64 || doc.Height != 48 || doc.Rows != 4 || doc.Cols != 4 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.HeightOutput != outHeight ||
		doc.RoughnessOutput != outRough || doc.MaskOutput != outMask {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.Color1 != "#C45B38" || doc.Color2 != "#8E3B22" || doc.MossColor != "#3F6A2E" {
		t.Fatalf("unexpected colors in doc: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s: unexpected size %v", p, img.Bounds())
		}
	}

	// Verify grayscale channels on auxiliary maps.
	for _, p := range []string{outHeight, outRough, outMask} {
		img := clikittest.ReadNRGBA(t, p)
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with height primary output and shake style.
	outShake := filepath.Join(dir, "shake_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "roofing",
		"-width", "32",
		"-height", "32",
		"-style", "shake",
		"-mode", "height",
		"-o", outShake,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex roofing text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outShake) || !strings.Contains(stdout.String(), "style=shake") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexRoofingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "roofing"},
		{"gen", "tex", "roofing", "extra-arg", "-o", outPath},
		{"gen", "tex", "roofing", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "roofing", "-mode", "normal", "-o", outPath},
		{"gen", "tex", "roofing", "-width", "0", "-o", outPath},
		{"gen", "tex", "roofing", "-height", "-8", "-o", outPath},
		{"gen", "tex", "roofing", "-rows", "0", "-o", outPath},
		{"gen", "tex", "roofing", "-cols", "128", "-o", outPath},
		{"gen", "tex", "roofing", "-moss", "-0.1", "-o", outPath},
		{"gen", "tex", "roofing", "-moss", "1.5", "-o", outPath},
		{"gen", "tex", "roofing", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "roofing", "-wear", "1.5", "-o", outPath},
		{"gen", "tex", "roofing", "-color1", "invalid", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
