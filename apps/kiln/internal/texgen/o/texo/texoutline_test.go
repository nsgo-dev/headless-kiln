package texo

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

func TestTexOutlineCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 10; y < 22; y++ {
		for x := 10; x < 22; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Outline + glow + shadow + expand + -json.
	outPath := filepath.Join(dir, "outlined.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texoutline", inPath,
		"-outline-width", "2",
		"-outline-color", "#ff0000",
		"-glow-radius", "4",
		"-glow-color", "#ffdd44",
		"-glow-intensity", "0.8",
		"-shadow-dx", "3",
		"-shadow-dy", "3",
		"-shadow-blur", "2",
		"-shadow-color", "#000000",
		"-shadow-opacity", "0.6",
		"-expand",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc toutResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texoutline" || doc.Output != outPath ||
		doc.WidthBefore != 32 || doc.HeightBefore != 32 ||
		doc.WidthAfter <= 32 || doc.HeightAfter <= 32 ||
		doc.OutlineWidth != 2 || doc.GlowRadius != 4 || !doc.HasShadow || doc.PixelsAdded <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != doc.WidthAfter || got.Bounds().Dy() != doc.HeightAfter {
		t.Fatalf("image size %v != report %dx%d", got.Bounds(), doc.WidthAfter, doc.HeightAfter)
	}

	// Plain text output without -expand.
	plainOut := filepath.Join(dir, "plain.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texoutline", inPath, "-outline-width", "2", "-outline-color", "#ff0000", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texoutline plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotPlain := clikittest.ReadNRGBA(t, plainOut)
	if gotPlain.NRGBAAt(9, 15) != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected opaque red outline at (9,15), got %v", gotPlain.NRGBAAt(9, 15))
	}
	if gotPlain.NRGBAAt(15, 15) != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected white interior at (15,15), got %v", gotPlain.NRGBAAt(15, 15))
	}
}

func TestTexOutlineCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texoutline"},
		{"texoutline", inPath},
		{"texoutline", inPath, "-alpha-threshold", "-1", "-o", outPath},
		{"texoutline", inPath, "-alpha-threshold", "256", "-o", outPath},
		{"texoutline", inPath, "-outline-width", "-1", "-o", outPath},
		{"texoutline", inPath, "-outline-width", "513", "-o", outPath},
		{"texoutline", inPath, "-outline-color", "red", "-o", outPath},
		{"texoutline", inPath, "-glow-radius", "-1", "-o", outPath},
		{"texoutline", inPath, "-glow-radius", "65", "-o", outPath},
		{"texoutline", inPath, "-glow-color", "#123", "-o", outPath},
		{"texoutline", inPath, "-glow-intensity", "-0.1", "-o", outPath},
		{"texoutline", inPath, "-glow-intensity", "2.5", "-o", outPath},
		{"texoutline", inPath, "-shadow-blur", "-1", "-o", outPath},
		{"texoutline", inPath, "-shadow-blur", "257", "-o", outPath},
		{"texoutline", inPath, "-shadow-color", "000000", "-o", outPath},
		{"texoutline", inPath, "-shadow-opacity", "-0.1", "-o", outPath},
		{"texoutline", inPath, "-shadow-opacity", "1.5", "-o", outPath},
		{"texoutline", inPath, "-shadow-spread", "-1", "-o", outPath},
		{"texoutline", inPath, "-shadow-spread", "129", "-o", outPath},
		{"texoutline", inPath, "-outline-only", "-shadow-spread", "1", "-o", outPath},
		{"texoutline", inPath, "-shadow-only", "-outline-width", "1", "-o", outPath},
		{"texoutline", inPath, "-shadow-only", "-outline-only", "-o", outPath},
		{"texoutline", inPath, "-shadow-only", "-glow-radius", "2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexOutlineDrawsAsTexoutline2d holds texoutline to the images the merged texoutline2d wrote.
func TestTexOutlineDrawsAsTexoutline2d(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, filepath.Join(dir, "soft.png"), clikittest.Sprite(37, 29, true))
	clikittest.WriteNRGBA(t, filepath.Join(dir, "hard.png"), clikittest.Sprite(37, 29, false))
	for _, c := range []struct{ in, args, want string }{
		{"hard.png", "-outline-width 2.25 -feather 0.5", "364192311a606057"},
		{"hard.png", "-outline-width 3 -feather 0 -outline-only", "9c98888aae2afd4d"},
		{"hard.png", "-outline-width 3 -feather 2 -outline-color #ff8000c0 -expand", "70f60f45099482af"},
		{"soft.png", "-mode pixel4 -outline-width 1.5", "145afdc92f29d802"},
		{"soft.png", "-mode pixel8 -outline-width 2 -outline-color #ff800080 -alpha-threshold 200", "3ce9569832892071"},
		{"soft.png", "-mode pixel8 -outline-only", "de133404e29f888d"},
		{"soft.png", "-mode inner -outline-width 2.25 -feather 0.5 -outline-color #ff8000c0", "8ec03bcbf3d52458"},
		{"soft.png", "-mode inner -outline-width 3 -feather 0 -outline-only", "829a6f0a9b0a0e4d"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texoutline", filepath.Join(dir, c.in), "-o", out}, strings.Fields(c.args)...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d, %s", c.args, code, stderr.String())
		}
		if got := clikittest.Hash(clikittest.ReadNRGBA(t, out)); got != c.want {
			t.Errorf("texoutline %s %s: hash %s, want %s", c.in, c.args, got, c.want)
		}
	}
}

// TestTexOutlineModes counts the outline pixels of an 8x8 square: 32 beside its sides, 36 with its corners and 28 along the inside of its edge; the sprite's canvas grows only for an outline outside it.
func TestTexOutlineModes(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, in, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 255, A: 255}))
	for mode, want := range map[string][2]int{"pixel4": {32, 10}, "pixel8": {36, 10}, "inner": {28, 8}} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"texoutline", in, "-o", out, "-mode", mode, "-outline-width", "1", "-feather", "0", "-expand", "-json"}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d, %s", mode, code, stderr.String())
		}
		var d toutResult
		if err := json.Unmarshal(stdout.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		if d.Mode != mode || d.OutlinePixels != want[0] || d.WidthAfter != want[1] {
			t.Errorf("%s: %+v, want %d outline pixels and a width of %d", mode, d, want[0], want[1])
		}
	}
	for _, args := range [][]string{{"-mode", "dashed"}, {"-feather", "-1"}, {"-outline-width", "600"}, {"-outline-only", "-glow-radius", "3"}, {"-outline-only", "-shadow-dx", "3"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texoutline", in, "-o", out}, args...), nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}
