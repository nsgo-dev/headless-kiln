package texcr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCropCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")

	src := image.NewNRGBA(image.Rect(0, 0, 24, 20))
	for y := 6; y < 12; y++ {
		for x := 5; x < 15; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Auto-trim alpha + pad + POT + bottom-center + JSON.
	outAuto := filepath.Join(dir, "auto_pot.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcrop", inPath,
		"-pad", "2",
		"-pow2",
		"-square",
		"-align", "bottom-center",
		"-bg-color", "#10203080",
		"-o", outAuto,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrop auto exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcrop" ||
		doc.InputWidth != 24 || doc.InputHeight != 20 ||
		doc.CropX != 5 || doc.CropY != 6 || doc.CropWidth != 10 || doc.CropHeight != 6 ||
		doc.OutputWidth != 16 || doc.OutputHeight != 16 ||
		!doc.Auto || doc.TrimBy != "alpha" || !doc.POT || !doc.Square ||
		doc.Align != "bottom-center" || doc.BG != "#10203080" || doc.Output != outAuto {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outAuto)
	if got.Bounds().Dx() != 16 || got.Bounds().Dy() != 16 {
		t.Fatalf("output size = %dx%d, want 16x16", got.Bounds().Dx(), got.Bounds().Dy())
	}
	if p := got.NRGBAAt(0, 0); p != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 0x80}) {
		t.Fatalf("margin pixel = %+v, want #10203080", p)
	}

	// Explicit crop + text output.
	outRect := filepath.Join(dir, "rect.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcrop", inPath,
		"-x", "5",
		"-y", "6",
		"-width", "8",
		"-height", "4",
		"-o", outRect,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcrop rect exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRect) || !strings.Contains(stdout.String(), "out 8x4") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotRect := clikittest.ReadNRGBA(t, outRect)
	if gotRect.Bounds().Dx() != 8 || gotRect.Bounds().Dy() != 4 {
		t.Fatalf("rect output size = %dx%d, want 8x4", gotRect.Bounds().Dx(), gotRect.Bounds().Dy())
	}
}

func TestTexCropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texcrop"},
		{"texcrop", inPath, "-trim-by", "#12", "-o", outPath},
		{"texcrop", inPath, "-trim-by", "bogus", "-o", outPath},
		{"texcrop", inPath, "-threshold", "1.5", "-o", outPath},
		{"texcrop", inPath, "-pad", "-2", "-o", outPath},
		{"texcrop", inPath, "-align", "right", "-o", outPath},
		{"texcrop", inPath, "-bg-color", "notacolor", "-o", outPath},
		{"texcrop", inPath, "-x", "1", "-y", "1", "-o", outPath},
		{"texcrop", inPath, "-x", "-1", "-width", "4", "-height", "4", "-o", outPath},
		{"texcrop", inPath, "-auto=true", "-width", "4", "-height", "4", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexCropTrimsAsTextrimAndTexbounds holds texcrop to the images the merged textrim and texbounds wrote.
func TestTexCropTrimsAsTextrimAndTexbounds(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")
	poster := func(noise bool) *image.NRGBA {
		img := clikittest.Sprite(37, 29, false)
		for y := range 29 {
			for x := range 37 {
				if img.NRGBAAt(x, y).A != 0 {
					continue
				}
				c := color.NRGBA{R: 16, G: 32, B: 48, A: 255}
				if noise {
					c.R += uint8(x % 4)
					c.G += uint8(y % 3)
				}
				img.SetNRGBA(x, y, c)
			}
		}
		return img
	}
	clikittest.WriteNRGBA(t, filepath.Join(dir, "soft.png"), clikittest.Sprite(37, 29, true))
	clikittest.WriteNRGBA(t, filepath.Join(dir, "flat.png"), poster(false))
	clikittest.WriteNRGBA(t, filepath.Join(dir, "poster.png"), poster(true))
	for _, c := range []struct{ in, args, want string }{
		{"soft.png", "-threshold 0", "97b8596827f463f7"},
		{"soft.png", "-threshold 0 -pad 3 -square -pow2", "1daf3327d994a083"},
		{"soft.png", "-threshold 0.5 -even -pad 1", "b970eecd1ff72d7a"},
		{"flat.png", "-trim-by corner -threshold 0", "9162b498893b9732"},
		{"poster.png", "-trim-by #102030 -threshold 0.0157 -even", "109a0eb6379d4d0c"},
		{"soft.png", "-threshold 0 -pad 2 -square", "9f268f414912b8ff"},
		{"soft.png", "-threshold 0.0098", "808256c4712902ce"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texcrop", filepath.Join(dir, c.in), "-o", out}, strings.Fields(c.args)...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d, %s", c.args, code, stderr.String())
		}
		if got := clikittest.Hash(clikittest.ReadNRGBA(t, out)); got != c.want {
			t.Errorf("texcrop %s %s: hash %s, want %s", c.in, c.args, got, c.want)
		}
	}
}

// TestTexCropReports checks what texcrop says of the alpha channel, the pivot and the savings, and that without -o it writes nothing, also for an image with nothing to keep.
func TestTexCropReports(t *testing.T) {
	dir := t.TempDir()
	in, blank := filepath.Join(dir, "in.png"), filepath.Join(dir, "blank.png")
	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := 2; y < 7; y++ {
		for x := 4; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, A: 255})
		}
	}
	img.SetNRGBA(5, 3, color.NRGBA{R: 200, A: 100})
	clikittest.WriteNRGBA(t, in, img)
	clikittest.WriteNRGBA(t, blank, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	report := func(args ...string) (d tcrpResult) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texcrop", "-json"}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, %s", args, code, stderr.String())
		}
		if err := json.Unmarshal(stdout.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}

	d := report(in, "-even")
	if !d.HasContent || d.CropX != 4 || d.CropY != 2 || d.CropWidth != 4 || d.CropHeight != 5 || d.OutputWidth != 4 || d.OutputHeight != 6 || d.Output != "" {
		t.Errorf("content: %+v", d)
	}
	if d.OpaquePixels != 19 || d.SemiTransPixels != 1 || d.TransparentPixels != 180 || d.RecommendedAlphaMode != "BLEND" || d.OccupiedPct != 10 || d.PixelSavingsPct != 88 {
		t.Errorf("alpha: %+v", d)
	}
	// The input's centre, 10,5, lies 6 px right of the crop's left edge and 3 below its top, in a 4x6 output.
	if d.PivotX != 1.5 || d.PivotY != 0.5 {
		t.Errorf("pivot %v,%v, want 1.5,0.5", d.PivotX, d.PivotY)
	}
	if d = report(blank); d.HasContent || d.OutputWidth != 0 || d.RecommendedAlphaMode != "MASK" || d.PixelSavingsPct != 100 {
		t.Errorf("blank: %+v", d)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 2 {
		t.Errorf("reporting wrote files: %v", files)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcrop", blank}, nil, &stdout, &stderr); code != ExitOK || !strings.Contains(stdout.String(), "empty") {
		t.Errorf("blank as text: exit %d, %q", code, stdout.String())
	}
	if code := Run([]string{"texcrop", blank, "-o", filepath.Join(dir, "out.png")}, nil, &stdout, &stderr); code != ExitFailed {
		t.Errorf("writing a blank crop: exit %d, want %d", code, ExitFailed)
	}
}
