package mediatexmagic

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func tlutMakeColorTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(w-1, 1))
			g := uint8((y * 255) / max(h-1, 1))
			b := uint8(((x + y) * 255) / max(w+h-2, 1))
			a := uint8(64 + ((x*3 + y*5) % 192))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func tlutAbsDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func tlutGrade(preset mediatrimsheet.ColorLUTPreset) mediatrimsheet.ColorGradeOptions {
	grade := mediatrimsheet.DefaultColorGradeOptions()
	grade.Preset = preset
	return grade
}

// tlutStrip returns the strip image of a preset, and tlutApply grades src through a LUT image the way ApplyLUTFile does.
func tlutStrip(t *testing.T, preset mediatrimsheet.ColorLUTPreset, size int) *image.NRGBA {
	t.Helper()
	grade := mediatrimsheet.DefaultColorGradeOptions()
	grade.Preset, grade.Size = preset, size
	lut, err := mediatrimsheet.GenerateColorLUT(grade)
	if err != nil {
		t.Fatalf("GenerateColorLUT(%s, %d): %v", preset, size, err)
	}
	return lut.StripImage()
}

func tlutApply(t *testing.T, src, lutImage *image.NRGBA, mix float64, preserveAlpha bool) *image.NRGBA {
	t.Helper()
	lut, format, err := mediatrimsheet.ColorLUTFromImage(lutImage)
	if err != nil {
		t.Fatalf("ColorLUTFromImage: %v", err)
	}
	if format != mediatrimsheet.LUTFormatStrip {
		t.Fatalf("a strip was read as %q", format)
	}
	return lut.ApplyImage(src, mix, preserveAlpha)
}

func TestTexLUTGenerateSizesAndIdentityRoundTrip(t *testing.T) {
	src := tlutMakeColorTestImage(32, 32)

	for _, size := range []int{8, 16, 32} {
		lut := tlutStrip(t, mediatrimsheet.LUTPresetIdentity, size)
		if lut.Bounds().Dx() != size*size || lut.Bounds().Dy() != size {
			t.Fatalf("size %d: got strip %dx%d, want %dx%d", size, lut.Bounds().Dx(), lut.Bounds().Dy(), size*size, size)
		}
		out := tlutApply(t, src, lut, 1.0, true)

		maxDiff := 0
		for y := range src.Bounds().Dy() {
			for x := range src.Bounds().Dx() {
				c0 := src.NRGBAAt(x, y)
				c1 := out.NRGBAAt(x, y)
				if c1.A != c0.A {
					t.Fatalf("size %d pixel (%d,%d): alpha %d != %d", size, x, y, c1.A, c0.A)
				}
				for _, d := range []int{tlutAbsDiffU8(c0.R, c1.R), tlutAbsDiffU8(c0.G, c1.G), tlutAbsDiffU8(c0.B, c1.B)} {
					if d > maxDiff {
						maxDiff = d
					}
				}
			}
		}
		if maxDiff > 1 {
			t.Fatalf("identity %d^3 LUT max channel diff = %d, want <= 1", size, maxDiff)
		}
		if size == 16 && maxDiff != 0 {
			t.Fatalf("identity 16^3 LUT expected exact 0 diff (255/15=17), got %d", maxDiff)
		}
	}
}

func TestResolveTexLUTSize(t *testing.T) {
	for _, c := range []struct {
		format     string
		size, want int
	}{
		{mediatrimsheet.LUTFormatStrip, 0, 16}, {mediatrimsheet.LUTFormatStrip, 2, 2}, {mediatrimsheet.LUTFormatStrip, 65, 65},
		{mediatrimsheet.LUTFormatCube, 0, 32}, {mediatrimsheet.LUTFormatCube, 33, 33},
		{mediatrimsheet.LUTFormatHald, 0, 64}, {mediatrimsheet.LUTFormatHald, 4, 4}, {mediatrimsheet.LUTFormatHald, 256, 256},
	} {
		if got, err := ResolveTexLUTSize(c.format, c.size); err != nil || got != c.want {
			t.Errorf("ResolveTexLUTSize(%s, %d) = %d, %v, want %d", c.format, c.size, got, err, c.want)
		}
	}
	for _, c := range []struct {
		format string
		size   int
	}{
		{mediatrimsheet.LUTFormatStrip, -1}, {mediatrimsheet.LUTFormatStrip, 1}, {mediatrimsheet.LUTFormatStrip, 66},
		{mediatrimsheet.LUTFormatCube, 66}, {mediatrimsheet.LUTFormatHald, 15}, {mediatrimsheet.LUTFormatHald, 289}, {"all", 16},
	} {
		if got, err := ResolveTexLUTSize(c.format, c.size); err == nil {
			t.Errorf("ResolveTexLUTSize(%s, %d) = %d, want an error", c.format, c.size, got)
		}
	}
}

func TestTexLUTAllPresetsColorShift(t *testing.T) {
	src := tlutMakeColorTestImage(24, 24)

	for _, preset := range mediatrimsheet.ColorLUTPresets() {
		if preset.Name == mediatrimsheet.LUTPresetIdentity {
			continue
		}
		if out := tlutApply(t, src, tlutStrip(t, preset.Name, 16), 1.0, true); bytes.Equal(src.Pix, out.Pix) {
			t.Fatalf("preset %s produced no color change", preset.Name)
		}
	}

	// noir-bw must produce exact R == G == B grayscale on every pixel.
	noirLUT := tlutStrip(t, mediatrimsheet.LUTPresetNoirBW, 16)
	noirOut := tlutApply(t, src, noirLUT, 1.0, true)
	for y := range noirOut.Bounds().Dy() {
		for x := range noirOut.Bounds().Dx() {
			c := noirOut.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B {
				t.Fatalf("noir-bw pixel (%d,%d) not grayscale: %+v", x, y, c)
			}
		}
	}

	// teal-orange must cool shadows (B > R) and warm highlights (R > B).
	toLUT := tlutStrip(t, mediatrimsheet.LUTPresetTealOrange, 16)
	swatches := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	swatches.SetNRGBA(0, 0, color.NRGBA{R: 50, G: 50, B: 50, A: 255})    // shadow
	swatches.SetNRGBA(1, 0, color.NRGBA{R: 210, G: 210, B: 210, A: 255}) // highlight
	toOut := tlutApply(t, swatches, toLUT, 1.0, true)
	shadow := toOut.NRGBAAt(0, 0)
	highlight := toOut.NRGBAAt(1, 0)
	if shadow.B <= shadow.R {
		t.Fatalf("teal-orange expected cooled shadow (B > R), got %+v", shadow)
	}
	if highlight.R <= highlight.B {
		t.Fatalf("teal-orange expected warmed highlight (R > B), got %+v", highlight)
	}

	// vintage-warm lifts black and warms highlights.
	vwLUT := tlutStrip(t, mediatrimsheet.LUTPresetVintageWarm, 16)
	vwIn := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	vwIn.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	vwIn.SetNRGBA(1, 0, color.NRGBA{R: 180, G: 180, B: 180, A: 255})
	vwOut := tlutApply(t, vwIn, vwLUT, 1.0, true)
	if vwOut.NRGBAAt(0, 0).R == 0 {
		t.Fatalf("vintage-warm expected lifted black, got %+v", vwOut.NRGBAAt(0, 0))
	}
	if vwOut.NRGBAAt(1, 0).R <= vwOut.NRGBAAt(1, 0).B {
		t.Fatalf("vintage-warm expected warm mid/highlight (R > B), got %+v", vwOut.NRGBAAt(1, 0))
	}
}

func TestTexLUTStrengthZeroAndPreserveAlpha(t *testing.T) {
	src := tlutMakeColorTestImage(16, 16)
	lut := tlutStrip(t, mediatrimsheet.LUTPresetNoirBW, 16)

	// Strength 0 with preserveAlpha=true must be bit-exact identity.
	out0 := tlutApply(t, src, lut, 0.0, true)
	if !bytes.Equal(src.Pix, out0.Pix) {
		t.Fatalf("expected strength 0 to be exact identity")
	}

	// preserveAlpha=false forces alpha to 255.
	outOpaque := tlutApply(t, src, lut, 0.5, false)
	for y := range outOpaque.Bounds().Dy() {
		for x := range outOpaque.Bounds().Dx() {
			if a := outOpaque.NRGBAAt(x, y).A; a != 255 {
				t.Fatalf("expected opaque alpha 255 at (%d,%d), got %d", x, y, a)
			}
		}
	}
}

func TestTexLUTValidationErrors(t *testing.T) {
	for _, size := range []image.Point{{X: 100, Y: 16}, {X: 1, Y: 1}} {
		if _, _, err := mediatrimsheet.ColorLUTFromImage(image.NewNRGBA(image.Rectangle{Max: size})); err == nil {
			t.Fatalf("expected error for a %dx%d LUT image", size.X, size.Y)
		}
	}
}

func TestTexLUTFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	lutPath := filepath.Join(dir, "teal_orange.png")
	inPath := filepath.Join(dir, "input.png")
	outPNG1 := filepath.Join(dir, "out1.png")
	outPNG2 := filepath.Join(dir, "out2.png")
	outJPG := filepath.Join(dir, "out.jpg")
	outPreset := filepath.Join(dir, "preset.png")

	src := tlutMakeColorTestImage(20, 20)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG input: %v", err)
	}

	genRep, err := GenerateLUTFile(lutPath, TexLUTGenOptions{Grade: tlutGrade(mediatrimsheet.LUTPresetTealOrange), Format: mediatrimsheet.LUTFormatStrip, Size: 16})
	if err != nil {
		t.Fatalf("GenerateLUTFile: %v", err)
	}
	if genRep.Output != lutPath || genRep.Width != 256 || genRep.Height != 16 || genRep.LUTSize != 16 {
		t.Fatalf("unexpected gen report: %+v", genRep)
	}

	applyOpts := TexLUTApplyOptions{LUTPath: lutPath, Strength: 0.85, PreserveAlpha: true}

	rep1, err := ApplyLUTFile(inPath, outPNG1, applyOpts)
	if err != nil {
		t.Fatalf("ApplyLUTFile 1: %v", err)
	}
	rep2, err := ApplyLUTFile(inPath, outPNG2, applyOpts)
	if err != nil {
		t.Fatalf("ApplyLUTFile 2: %v", err)
	}
	if rep1.Mode != "apply" || rep1.LUT != lutPath || rep1.LUTSize != 16 || rep1.Width != 20 || rep1.Height != 20 {
		t.Fatalf("unexpected apply report: %+v", rep1)
	}
	if rep1.Output != outPNG1 || rep2.Output != outPNG2 {
		t.Fatalf("unexpected outputs: %+v / %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(outPNG1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPNG2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic byte-identical PNG output")
	}

	// JPEG output round-trip.
	jpgRep, err := ApplyLUTFile(inPath, outJPG, applyOpts)
	if err != nil {
		t.Fatalf("ApplyLUTFile JPEG: %v", err)
	}
	if jpgRep.Width != 20 || jpgRep.Height != 20 {
		t.Fatalf("unexpected JPEG report: %+v", jpgRep)
	}
	jf, err := os.Open(outJPG)
	if err != nil {
		t.Fatalf("open JPEG: %v", err)
	}
	defer jf.Close()
	if _, format, err := image.Decode(jf); err != nil || format != "jpeg" {
		t.Fatalf("decode JPEG: format=%q err=%v", format, err)
	}

	// Direct preset mode.
	presetOpts := TexLUTApplyOptions{Grade: tlutGrade(mediatrimsheet.LUTPresetNoirBW), Strength: 1, PreserveAlpha: true}
	presetRep, err := ApplyLUTFile(inPath, outPreset, presetOpts)
	if err != nil {
		t.Fatalf("ApplyLUTFile preset: %v", err)
	}
	if presetRep.Preset != "noir-bw" || presetRep.LUT != "" || presetRep.LUTSize != 32 {
		t.Fatalf("unexpected preset report: %+v", presetRep)
	}
}
