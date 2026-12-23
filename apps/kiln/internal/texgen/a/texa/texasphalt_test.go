package texa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexAsphaltCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "road_albedo.png")
	outHeight := filepath.Join(dir, "road_height.png")
	outRough := filepath.Join(dir, "road_rough.png")
	outMask := filepath.Join(dir, "road_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "asphalt",
		"-width", "96",
		"-height", "64",
		"-style", "highway",
		"-mode", "albedo",
		"-cracks", "0.35",
		"-puddles", "0.4",
		"-wear", "0.3",
		"-base-color", "#383b40",
		"-paint-color", "#ede8dc",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex asphalt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc taspResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "highway" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Seed != 23 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.PaintFraction <= 0 || doc.PuddleFraction <= 0 || doc.CrackFraction <= 0 {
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
	outCrosswalk := filepath.Join(dir, "crosswalk_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "asphalt",
		"-width", "64",
		"-height", "64",
		"-style", "crosswalk",
		"-mode", "roughness",
		"-puddles", "0.2",
		"-o", outCrosswalk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex asphalt crosswalk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCrosswalk) || !strings.Contains(stdout.String(), "style=crosswalk") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexAsphaltCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "asphalt"},
		{"gen", "tex", "asphalt", "extra-arg", "-o", outPath},
		{"gen", "tex", "asphalt", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "asphalt", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "asphalt", "-width", "0", "-o", outPath},
		{"gen", "tex", "asphalt", "-width", "8192", "-o", outPath},
		{"gen", "tex", "asphalt", "-height", "0", "-o", outPath},
		{"gen", "tex", "asphalt", "-height", "8192", "-o", outPath},
		{"gen", "tex", "asphalt", "-cracks", "-0.01", "-o", outPath},
		{"gen", "tex", "asphalt", "-cracks", "1.2", "-o", outPath},
		{"gen", "tex", "asphalt", "-puddles", "-0.01", "-o", outPath},
		{"gen", "tex", "asphalt", "-puddles", "1.5", "-o", outPath},
		{"gen", "tex", "asphalt", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "asphalt", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
