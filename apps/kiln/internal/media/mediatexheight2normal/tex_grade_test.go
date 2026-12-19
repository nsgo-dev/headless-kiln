package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tgrdSolidImg(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestGradeIdentity(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 32),
				G: uint8(y * 32),
				B: uint8((x + y) * 16),
				A: uint8(100 + x*15),
			})
		}
	}

	for name, opts := range map[string]GradeOptions{
		"zero-value": {},
		"defaults":   DefaultGradeOptions(),
	} {
		t.Run(name, func(t *testing.T) {
			out, rep, err := GradeImage(src, opts)
			if err != nil {
				t.Fatalf("GradeImage(%s): %v", name, err)
			}
			if !bytes.Equal(out.Pix, src.Pix) {
				t.Fatalf("identity changed pixels")
			}
			if rep.Width != 8 || rep.Height != 8 {
				t.Fatalf("unexpected dimensions: %+v", rep)
			}
			if math.Abs(rep.MeanLumaBefore-rep.MeanLumaAfter) > 1e-12 {
				t.Fatalf("luma changed on identity: before=%v after=%v", rep.MeanLumaBefore, rep.MeanLumaAfter)
			}
			if math.Abs(rep.MeanSatBefore-rep.MeanSatAfter) > 1e-12 {
				t.Fatalf("sat changed on identity: before=%v after=%v", rep.MeanSatBefore, rep.MeanSatAfter)
			}
		})
	}
}

func TestGradeHSV(t *testing.T) {
	red := tgrdSolidImg(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 200})

	// Hue +120 turns pure red into pure green.
	out, _, err := GradeImage(red, GradeOptions{Hue: 120})
	if err != nil {
		t.Fatalf("hue shift: %v", err)
	}
	p := out.NRGBAAt(0, 0)
	if p != (color.NRGBA{R: 0, G: 255, B: 0, A: 200}) {
		t.Fatalf("hue +120 red = %+v, want {0 255 0 200}", p)
	}

	// Hue -120 turns pure red into pure blue.
	out, _, err = GradeImage(red, GradeOptions{Hue: -120})
	if err != nil {
		t.Fatalf("hue -120: %v", err)
	}
	p = out.NRGBAAt(0, 0)
	if p != (color.NRGBA{R: 0, G: 0, B: 255, A: 200}) {
		t.Fatalf("hue -120 red = %+v, want {0 0 255 200}", p)
	}

	// Saturation 0 removes saturation completely.
	opts := DefaultGradeOptions()
	opts.Saturation = 0
	out, rep, err := GradeImage(red, opts)
	if err != nil {
		t.Fatalf("saturation 0: %v", err)
	}
	p = out.NRGBAAt(0, 0)
	if p.R != p.G || p.G != p.B || p.R != 255 {
		t.Fatalf("sat=0 red = %+v, want white (V=1, S=0)", p)
	}
	if rep.MeanSatBefore < 0.99 || rep.MeanSatAfter > 1e-9 {
		t.Fatalf("unexpected sat report: before=%v after=%v", rep.MeanSatBefore, rep.MeanSatAfter)
	}

	// Value 0.5 halves brightness.
	opts = DefaultGradeOptions()
	opts.Value = 0.5
	out, rep, err = GradeImage(red, opts)
	if err != nil {
		t.Fatalf("value 0.5: %v", err)
	}
	p = out.NRGBAAt(0, 0)
	if p.R < 126 || p.R > 129 || p.G != 0 || p.B != 0 {
		t.Fatalf("value=0.5 red = %+v, want ~{128 0 0 200}", p)
	}
	if rep.MeanLumaAfter >= rep.MeanLumaBefore {
		t.Fatalf("expected luma drop: before=%v after=%v", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}
}

func TestGradeLevelsRemap(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 51, G: 51, B: 51, A: 255})    // 0.2
	img.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255}) // ~0.5
	img.SetNRGBA(2, 0, color.NRGBA{R: 204, G: 204, B: 204, A: 255}) // 0.8

	opts := DefaultGradeOptions()
	opts.LevelsInMin = 0.2
	opts.LevelsInMax = 0.8
	out, _, err := GradeImage(img, opts)
	if err != nil {
		t.Fatalf("levels remap: %v", err)
	}
	if out.NRGBAAt(0, 0).R != 0 {
		t.Fatalf("inMin pixel = %d, want 0", out.NRGBAAt(0, 0).R)
	}
	if mid := out.NRGBAAt(1, 0).R; mid < 125 || mid > 131 {
		t.Fatalf("midpoint pixel = %d, want ~128", mid)
	}
	if out.NRGBAAt(2, 0).R != 255 {
		t.Fatalf("inMax pixel = %d, want 255", out.NRGBAAt(2, 0).R)
	}
}

func TestGradeBrightnessContrast(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 64, G: 64, B: 64, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{R: 192, G: 192, B: 192, A: 255})

	// Contrast 2.0 pushes 0.25 -> 0 and 0.75 -> 1.
	opts := DefaultGradeOptions()
	opts.Contrast = 2.0
	out, _, err := GradeImage(img, opts)
	if err != nil {
		t.Fatalf("contrast: %v", err)
	}
	if out.NRGBAAt(0, 0).R > 2 {
		t.Fatalf("dark pixel after contrast 2 = %d, want ~0", out.NRGBAAt(0, 0).R)
	}
	if out.NRGBAAt(1, 0).R < 253 {
		t.Fatalf("bright pixel after contrast 2 = %d, want ~255", out.NRGBAAt(1, 0).R)
	}

	// Brightness +0.25 lifts mid-gray 128 to ~192.
	mid := tgrdSolidImg(2, 2, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	out, _, err = GradeImage(mid, GradeOptions{Brightness: 0.25})
	if err != nil {
		t.Fatalf("brightness: %v", err)
	}
	if v := out.NRGBAAt(0, 0).R; v < 190 || v > 194 {
		t.Fatalf("mid-gray +0.25 brightness = %d, want ~192", v)
	}
}

func TestGradeGamma(t *testing.T) {
	mid := tgrdSolidImg(2, 2, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	// Gamma 2.0 darkens 0.5 -> 0.25 (~64).
	dark, _, err := GradeImage(mid, GradeOptions{Gamma: 2.0})
	if err != nil {
		t.Fatalf("gamma 2.0: %v", err)
	}
	if v := dark.NRGBAAt(0, 0).R; v < 62 || v > 66 {
		t.Fatalf("gamma 2.0 mid-gray = %d, want ~64", v)
	}

	// Gamma 0.5 brightens 0.5 -> ~0.707 (~180).
	bright, _, err := GradeImage(mid, GradeOptions{Gamma: 0.5})
	if err != nil {
		t.Fatalf("gamma 0.5: %v", err)
	}
	if v := bright.NRGBAAt(0, 0).R; v < 178 || v > 183 {
		t.Fatalf("gamma 0.5 mid-gray = %d, want ~181", v)
	}
}

func TestGradeTemperature(t *testing.T) {
	mid := tgrdSolidImg(2, 2, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	warm, _, err := GradeImage(mid, GradeOptions{Temp: 0.8})
	if err != nil {
		t.Fatalf("warm temp: %v", err)
	}
	wp := warm.NRGBAAt(0, 0)
	if !(wp.R > 128 && wp.B < 128 && wp.R > wp.B) {
		t.Fatalf("warm temp expected R > 128 > B, got %+v", wp)
	}

	cool, _, err := GradeImage(mid, GradeOptions{Temp: -0.8})
	if err != nil {
		t.Fatalf("cool temp: %v", err)
	}
	cp := cool.NRGBAAt(0, 0)
	if !(cp.B > 128 && cp.R < 128 && cp.B > cp.R) {
		t.Fatalf("cool temp expected B > 128 > R, got %+v", cp)
	}
}

func TestGradeTint(t *testing.T) {
	white := tgrdSolidImg(2, 2, color.NRGBA{R: 255, G: 255, B: 255, A: 180})

	// Default tint strength (0.5) with #ff0000 gives R=255, G=128, B=128.
	out, _, err := GradeImage(white, GradeOptions{Tint: "#ff0000"})
	if err != nil {
		t.Fatalf("default tint: %v", err)
	}
	p := out.NRGBAAt(0, 0)
	if p.R != 255 || p.G < 126 || p.G > 129 || p.B < 126 || p.B > 129 || p.A != 180 {
		t.Fatalf("default tint #ff0000 on white = %+v, want ~{255 128 128 180}", p)
	}

	// Full strength 1.0 multiplies directly.
	opts := DefaultGradeOptions()
	opts.Tint = "#0080ff"
	opts.TintStrength = 1.0
	out, _, err = GradeImage(white, opts)
	if err != nil {
		t.Fatalf("full tint: %v", err)
	}
	p = out.NRGBAAt(0, 0)
	if p != (color.NRGBA{R: 0, G: 128, B: 255, A: 180}) {
		t.Fatalf("full tint #0080ff on white = %+v, want {0 128 255 180}", p)
	}
}

func TestGradeInvertAndAlpha(t *testing.T) {
	src := tgrdSolidImg(2, 2, color.NRGBA{R: 40, G: 100, B: 200, A: 123})

	// Invert preserving alpha (default).
	out, _, err := GradeImage(src, GradeOptions{Invert: true})
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	if p := out.NRGBAAt(0, 0); p != (color.NRGBA{R: 215, G: 155, B: 55, A: 123}) {
		t.Fatalf("invert preserving alpha = %+v, want {215 155 55 123}", p)
	}

	// PreserveAlpha: false forces opaque alpha 255.
	opts := DefaultGradeOptions()
	opts.PreserveAlpha = false
	out, _, err = GradeImage(src, opts)
	if err != nil {
		t.Fatalf("opaque alpha: %v", err)
	}
	if p := out.NRGBAAt(0, 0); p != (color.NRGBA{R: 40, G: 100, B: 200, A: 255}) {
		t.Fatalf("preserveAlpha=false = %+v, want {40 100 200 255}", p)
	}
}

func TestGradeValidationErrors(t *testing.T) {
	src := tgrdSolidImg(2, 2, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	if _, _, err := GradeImage(nil, DefaultGradeOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := GradeImage(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultGradeOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	bad := []GradeOptions{
		{Hue: 200},
		{Hue: math.NaN()},
		{Saturation: 4},
		{Value: -0.1, ValueSet: true},
		{Brightness: 1.5},
		{Contrast: 3.5},
		{Gamma: 0.05},
		{Gamma: 6.0},
		{Temp: -1.5},
		{Tint: "#xyz123"},
		{Tint: "#fff"},
		{Tint: "#ff0000", TintStrength: 1.5, TintStrengthSet: true},
		{LevelsInMin: 0.8, LevelsInMax: 0.2, LevelsInMaxSet: true},
		{LevelsInMin: 0.5, LevelsInMax: 0.5, LevelsInMaxSet: true},
	}
	for i, opts := range bad {
		if _, _, err := GradeImage(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error, got nil", i, opts)
		}
	}
}

func TestGradeFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPNG := filepath.Join(dir, "in.png")
	outPNG := filepath.Join(dir, "sub", "out.png")
	outJPG := filepath.Join(dir, "out.jpg")
	outFromJPG := filepath.Join(dir, "from_jpg.png")

	src := tgrdSolidImg(8, 8, color.NRGBA{R: 200, G: 100, B: 50, A: 220})
	if err := mediaexr.WritePNG(inPNG, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultGradeOptions()
	opts.Invert = true
	rep, err := GradeFile(inPNG, outPNG, opts)
	if err != nil {
		t.Fatalf("GradeFile PNG->PNG: %v", err)
	}
	if rep.Input != inPNG || rep.Output != outPNG || rep.Width != 8 || rep.Height != 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Verify output PNG pixels.
	f, err := os.Open(outPNG)
	if err != nil {
		t.Fatalf("open outPNG: %v", err)
	}
	decoded, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatalf("decode outPNG: %v", err)
	}
	got := mediatexpack.InternalToNRGBA(decoded)
	if p := got.NRGBAAt(0, 0); p != (color.NRGBA{R: 55, G: 155, B: 205, A: 220}) {
		t.Fatalf("PNG round-trip pixel = %+v, want {55 155 205 220}", p)
	}

	// PNG -> JPEG and JPEG -> PNG.
	if _, err := GradeFile(inPNG, outJPG, DefaultGradeOptions()); err != nil {
		t.Fatalf("GradeFile PNG->JPG: %v", err)
	}
	jf, err := os.Open(outJPG)
	if err != nil {
		t.Fatalf("open outJPG: %v", err)
	}
	if _, err := jpeg.Decode(jf); err != nil {
		jf.Close()
		t.Fatalf("decode outJPG as jpeg: %v", err)
	}
	jf.Close()

	if _, err := GradeFile(outJPG, outFromJPG, GradeOptions{Temp: 0.3}); err != nil {
		t.Fatalf("GradeFile JPG->PNG: %v", err)
	}

	// Unsupported extension rejected.
	if _, err := GradeFile(inPNG, filepath.Join(dir, "out.bmp"), DefaultGradeOptions()); err == nil {
		t.Fatal("expected error for unsupported output extension")
	}
}
