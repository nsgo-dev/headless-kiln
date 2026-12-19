package clitests4

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestDilateCLI(t *testing.T) {
	dir := t.TempDir()

	// 32x32 transparent texture with a central 8x8 red square.
	alphaIn := filepath.Join(dir, "alpha.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	for y := 12; y < 20; y++ {
		for x := 12; x < 20; x++ {
			src.SetNRGBA(x, y, red)
		}
	}
	clitest3.WriteTestNRGBA(t, alphaIn, src)

	t.Run("diffusion-alpha-json", func(t *testing.T) {
		outPath := filepath.Join(dir, "alpha_out.png")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"dilate", alphaIn, "-margin", "4", "-keep-alpha=true", "-json", "-o", outPath}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc clitexpack.DilateResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "dilate" || doc.Mode != "alpha" || doc.Method != "diffusion" {
			t.Fatalf("unexpected doc: %+v", doc)
		}
		if !doc.KeepAlpha || doc.ForegroundPixels != 64 || doc.PixelsFilled != 192 || doc.PassesRun != 4 {
			t.Fatalf("unexpected counts: %+v", doc)
		}
		got := clitest3.ReadTestNRGBA(t, outPath)
		if p := got.NRGBAAt(11, 15); p != (color.NRGBA{R: 255, G: 0, B: 0, A: 0}) {
			t.Fatalf("dilated pixel (11,15) = %+v, want {255 0 0 0}", p)
		}
		if p := got.NRGBAAt(15, 15); p != red {
			t.Fatalf("foreground pixel (15,15) = %+v, want %+v", p, red)
		}
	})

	t.Run("nearest-voronoi-infinite", func(t *testing.T) {
		twoIn := filepath.Join(dir, "two.png")
		two := image.NewNRGBA(image.Rect(0, 0, 16, 8))
		blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}
		for y := 2; y < 6; y++ {
			two.SetNRGBA(2, y, red)
			two.SetNRGBA(13, y, blue)
		}
		clitest3.WriteTestNRGBA(t, twoIn, two)

		outPath := filepath.Join(dir, "two_nearest.png")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"dilate", twoIn, "-method", "nearest", "-margin", "0", "-keep-alpha=false", "-json", "-o", outPath}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc clitexpack.DilateResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		if !doc.OK || doc.Method != "nearest" || doc.PixelsRemainingEmpty != 0 || doc.KeepAlpha {
			t.Fatalf("unexpected doc: %+v", doc)
		}
		got := clitest3.ReadTestNRGBA(t, outPath)
		if p := got.NRGBAAt(0, 4); p != red {
			t.Fatalf("left side (0,4) = %+v, want red", p)
		}
		if p := got.NRGBAAt(15, 4); p != blue {
			t.Fatalf("right side (15,4) = %+v, want blue", p)
		}
	})

	t.Run("color-mode-plain-output", func(t *testing.T) {
		bgIn := filepath.Join(dir, "bg.png")
		bgImg := clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		green := color.NRGBA{R: 20, G: 220, B: 40, A: 255}
		for y := 6; y < 10; y++ {
			for x := 6; x < 10; x++ {
				bgImg.SetNRGBA(x, y, green)
			}
		}
		clitest3.WriteTestNRGBA(t, bgIn, bgImg)

		outPath := filepath.Join(dir, "bg_out.png")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"dilate", bgIn, "-mode", "color", "-bg", "#000000", "-margin", "2", "-o", outPath}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		got := clitest3.ReadTestNRGBA(t, outPath)
		if p := got.NRGBAAt(5, 7); p != green {
			t.Fatalf("dilated color pixel (5,7) = %+v, want %+v", p, green)
		}
	})
}

func TestDilateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clitest3.WriteTestNRGBA(t, inPath, clitest3.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"dilate"},
		{"dilate", inPath},
		{"dilate", inPath, "-mode", "bogus", "-o", outPath},
		{"dilate", inPath, "-method", "bogus", "-o", outPath},
		{"dilate", inPath, "-margin", "-1", "-o", outPath},
		{"dilate", inPath, "-alpha-threshold", "255", "-o", outPath},
		{"dilate", inPath, "-mode", "color", "-bg", "not-a-hex", "-o", outPath},
		{"dilate", inPath, "-mode", "color", "-bg-tolerance", "-1", "-o", outPath},
		{"dilate", inPath, "-mode", "mask", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
