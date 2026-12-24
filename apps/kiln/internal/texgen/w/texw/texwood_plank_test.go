package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWoodPlankLayoutsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "plank_albedo.png")
	outHeight := filepath.Join(dir, "plank_height.png")
	outRough := filepath.Join(dir, "plank_rough.png")
	outMask := filepath.Join(dir, "plank_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "wood",
		"-width", "96",
		"-height", "64",
		"-pattern", "staggered",
		"-mode", "albedo",
		"-planks-y", "6",
		"-planks-x", "3",
		"-seam", "0.03",
		"-bevel", "0.025",
		"-grain", "1.2",
		"-knots", "0.5",
		"-nails",
		"-color1", "#d09d62",
		"-color2", "#7d4a22",
		"-gap-color", "#1f1209",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex wood -pattern staggered exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twdpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "staggered" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Rows != 6 || doc.Cols != 3 || doc.Seed != 23 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.SeamFraction <= 0 {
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

	// Plain text output across another pattern & mode.
	outChevron := filepath.Join(dir, "chevron_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "wood",
		"-width", "64",
		"-height", "64",
		"-pattern", "chevron",
		"-mode", "roughness",
		"-o", outChevron,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex wood -pattern staggered chevron exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outChevron) || !strings.Contains(stdout.String(), "pattern=chevron") || !strings.Contains(stdout.String(), "mode=roughness") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexWoodPlankLayoutsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "wood", "-pattern", "staggered"},
		{"gen", "tex", "wood", "-pattern", "staggered", "extra-arg", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-preset", "oak", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-rings", "10", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-heightmap", "-mode", "mask", "-o", outPath},
		{"gen", "tex", "wood", "-mode", "height", "-o", outPath},
		{"gen", "tex", "wood", "-nails", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-width", "0", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-width", "8192", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-height", "0", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-height", "8192", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-planks-y", "0", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-planks-y", "128", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-planks-x", "0", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-planks-x", "64", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-seam", "-0.01", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-seam", "0.25", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-bevel", "-0.01", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-bevel", "0.25", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-grain", "-0.1", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-grain", "2.5", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-knots", "-0.1", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "staggered", "-knots", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
