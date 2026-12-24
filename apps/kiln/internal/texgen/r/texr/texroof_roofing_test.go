package texr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexRoofRoofingModesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "roof_albedo.png")
	outHeight := filepath.Join(dir, "roof_height.png")
	outRough := filepath.Join(dir, "roof_rough.png")
	outMask := filepath.Join(dir, "roof_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "roof",
		"-width", "64",
		"-height", "48",
		"-mode", "clay-barrel",
		"-channel", "albedo",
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
		t.Fatalf("gen tex roof -mode clay-barrel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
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
		"gen", "tex", "roof",
		"-width", "32",
		"-height", "32",
		"-mode", "shake",
		"-channel", "height",
		"-o", outShake,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex roof -mode clay-barrel text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outShake) || !strings.Contains(stdout.String(), "style=shake") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexRoofRoofingModesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "roof", "-mode", "clay-barrel"},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-preset", "tuscan-clay", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-heightmap", "-channel", "mask", "-o", outPath},
		{"gen", "tex", "roof", "-channel", "height", "-o", outPath},
		{"gen", "tex", "roof", "-color1", "#C45B38", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "extra-arg", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-channel", "normal", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-width", "0", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-height", "-8", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-rows", "0", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-cols", "128", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-moss", "-0.1", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-moss", "1.5", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-wear", "1.5", "-o", outPath},
		{"gen", "tex", "roof", "-mode", "clay-barrel", "-color1", "invalid", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
