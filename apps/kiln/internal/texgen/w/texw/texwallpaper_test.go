package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWallpaperCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "wall_albedo.png")
	outHeight := filepath.Join(dir, "wall_height.png")
	outRough := filepath.Join(dir, "wall_rough.png")
	outMetal := filepath.Join(dir, "wall_metal.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "wallpaper",
		"-width", "96",
		"-height", "64",
		"-pattern", "artdeco",
		"-mode", "albedo",
		"-scale", "3",
		"-age", "0.35",
		"-bg-color", "#1a2f38",
		"-pattern-color", "#d8b464",
		"-seed", "23",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-metallic", outMetal,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex wallpaper exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twlpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "artdeco" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 3 || doc.Seed != 23 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMetallic != outMetal {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MotifFraction <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotAlbedo := clikittest.ReadNRGBA(t, outAlbedo)
	if gotAlbedo.Bounds().Dx() != 96 || gotAlbedo.Bounds().Dy() != 64 {
		t.Fatalf("unexpected albedo size: %v", gotAlbedo.Bounds())
	}
	for _, auxPath := range []string{outHeight, outRough, outMetal} {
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
	outTrellis := filepath.Join(dir, "trellis_metallic.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "wallpaper",
		"-width", "64",
		"-height", "64",
		"-pattern", "trellis",
		"-mode", "metallic",
		"-o", outTrellis,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex wallpaper trellis exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTrellis) || !strings.Contains(stdout.String(), "pattern=trellis") || !strings.Contains(stdout.String(), "mode=metallic") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexWallpaperCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "wallpaper"},
		{"gen", "tex", "wallpaper", "extra-arg", "-o", outPath},
		{"gen", "tex", "wallpaper", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "wallpaper", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "wallpaper", "-width", "0", "-o", outPath},
		{"gen", "tex", "wallpaper", "-width", "8192", "-o", outPath},
		{"gen", "tex", "wallpaper", "-height", "0", "-o", outPath},
		{"gen", "tex", "wallpaper", "-height", "8192", "-o", outPath},
		{"gen", "tex", "wallpaper", "-scale", "0", "-o", outPath},
		{"gen", "tex", "wallpaper", "-scale", "64", "-o", outPath},
		{"gen", "tex", "wallpaper", "-age", "-0.1", "-o", outPath},
		{"gen", "tex", "wallpaper", "-age", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
