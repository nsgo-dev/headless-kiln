package clitests8

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func TestNoiseCLISingleAnd16Bit(t *testing.T) {
	dir := t.TempDir()
	out8 := filepath.Join(dir, "fbm8.png")
	out16 := filepath.Join(dir, "fbm16.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "noise",
		"-type", "fbm",
		"-o", out8,
		"-size", "64",
		"-scale", "4",
		"-octaves", "5",
		"-seed", "42",
		"-contrast", "1.2",
		"-invert",
		"-bit-depth", "8",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("noise 8-bit exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.NoiseResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "fbm" || doc.Width != 64 || doc.Height != 64 ||
		doc.Scale != 4 || doc.Octaves != 5 || doc.Seed != 42 || !doc.Invert ||
		doc.BitDepth != 8 || doc.Channels != 1 || doc.Output != out8 {
		t.Fatalf("unexpected 8-bit noise JSON result: %+v", doc)
	}

	img8 := decodeNoisePNG(t, out8)
	if _, ok := img8.(*image.Gray); !ok {
		t.Fatalf("expected 8-bit grayscale PNG (*image.Gray), got %T", img8)
	}
	if img8.Bounds().Dx() != 64 || img8.Bounds().Dy() != 64 {
		t.Fatalf("bounds = %v, want 64x64", img8.Bounds())
	}

	// 16-bit grayscale PNG
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"gen", "tex", "noise",
		"-type", "ridged",
		"-o", out16,
		"-size", "32",
		"-bit-depth", "16",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("noise 16-bit exit %d; stderr:\n%s", code, stderr.String())
	}
	var doc16 clipose.NoiseResult
	if err := json.Unmarshal(stdout.Bytes(), &doc16); err != nil {
		t.Fatalf("unmarshal 16-bit json: %v", err)
	}
	if doc16.BitDepth != 16 || doc16.Channels != 1 {
		t.Fatalf("unexpected 16-bit metadata: %+v", doc16)
	}
	img16 := decodeNoisePNG(t, out16)
	if _, ok := img16.(*image.Gray16); !ok {
		t.Fatalf("expected 16-bit grayscale PNG (*image.Gray16), got %T", img16)
	}
}

func TestNoiseCLIPackRGBA(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "packed.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "noise",
		"-pack-rgba", "fbm,voronoi,ridged,curl",
		"-o", out,
		"-size", "32",
		"-scale", "4",
		"-octaves", "3",
		"-seed", "9",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("noise pack-rgba exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.NoiseResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Channels != 4 || len(doc.PackRGBA) != 4 ||
		doc.PackRGBA[0] != "fbm" || doc.PackRGBA[1] != "voronoi" ||
		doc.PackRGBA[2] != "ridged" || doc.PackRGBA[3] != "curl" {
		t.Fatalf("unexpected pack-rgba result: %+v", doc)
	}

	img := decodeNoisePNG(t, out)
	if _, ok := img.(*image.NRGBA); !ok {
		t.Fatalf("expected 8-bit RGBA PNG (*image.NRGBA), got %T", img)
	}
	if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Fatalf("bounds = %v, want 32x32", img.Bounds())
	}
}

func TestNoiseCLIAllTypes(t *testing.T) {
	dir := t.TempDir()
	for _, nt := range mediatrimsheet.NoiseTypes() {
		out := filepath.Join(dir, nt+".png")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "tex", "noise",
			"-type", nt,
			"-o", out,
			"-size", "24",
			"-scale", "4",
			"-json",
		}, bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("noise -type %s exit %d: %s", nt, code, stderr.String())
		}
		img := decodeNoisePNG(t, out)
		if img.Bounds().Dx() != 24 || img.Bounds().Dy() != 24 {
			t.Fatalf("%s bounds = %v, want 24x24", nt, img.Bounds())
		}
	}
}

// TestNoiseCLIColor covers what kiln gen tex noise took over from the catalog's own noise generator: a size per side, colors, and the roughness of the octaves.
func TestNoiseCLIColor(t *testing.T) {
	out := filepath.Join(t.TempDir(), "cells.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"gen", "tex", "noise", "-type", "voronoi-color", "-size", "48x32", "-scale", "3", "-gain", "0.7", "-lacunarity", "3", "-color2", "#ff8800", "-o", out, "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	var doc clipose.NoiseResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Width != 48 || doc.Height != 32 || doc.Channels != 4 || doc.Color1 != "#000000" || doc.Color2 != "#ff8800" || doc.Gain != 0.7 || doc.Lacunarity != 3 || doc.MeanLuma <= 0 {
		t.Fatalf("result %+v", doc)
	}
	img := decodeNoisePNG(t, out)
	if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 32 {
		t.Fatalf("bounds %v, want 48x32", img.Bounds())
	}
	for y := range 32 {
		for x := range 48 {
			if _, _, b, _ := img.At(x, y).RGBA(); b != 0 {
				t.Fatalf("pixel %d,%d has blue between #000000 and #ff8800", x, y)
			}
		}
	}
}

func TestNoiseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"gen", "tex", "noise"},
		{"gen", "tex", "noise", "-o", filepath.Join(dir, "out.jpg")},
		{"gen", "tex", "noise", "-type", "unknown", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-pack-rgba", "fbm,voronoi", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-bit-depth", "32", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-contrast", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-octaves", "9", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-gain", "1", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-gain", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-lacunarity", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-octaves", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-scale", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-width", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-height", "0", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-lacunarity", "5", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-color1", "red", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-type", "curl", "-color1", "#ff0000", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-type", "blue-noise", "-size", "64x63", "-o", filepath.Join(dir, "out.png")},
		{"gen", "tex", "noise", "-o", filepath.Join(dir, "out.png"), "extra"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append(args, "-json"), bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
		var env clicore.JSONResult
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Fatalf("args %v: invalid json failure envelope: %v\n%s", args, err, stdout.String())
		}
		if env.OK || env.Error == "" {
			t.Fatalf("args %v: expected ok=false with error, got %+v", args, env)
		}
	}
}

func decodeNoisePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}
