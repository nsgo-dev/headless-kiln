package mediatexmagic

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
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

func TestTexLUTPresetsParseAndList(t *testing.T) {
	presets := ListTexLUTPresets()
	if len(presets) != 8 {
		t.Fatalf("expected 8 presets, got %d", len(presets))
	}
	for _, p := range presets {
		got, err := ParseTexLUTPreset("  " + string(p) + "  ")
		if err != nil {
			t.Fatalf("ParseTexLUTPreset(%q): %v", p, err)
		}
		if got != p {
			t.Fatalf("ParseTexLUTPreset(%q) = %q, want %q", p, got, p)
		}
	}
	if _, err := ParseTexLUTPreset("unknown-look"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestTexLUTGenerateSizesAndIdentityRoundTrip(t *testing.T) {
	src := tlutMakeColorTestImage(32, 32)

	for _, size := range []int{8, 16, 32} {
		lut, rep, err := GenerateStripLUT(TexLUTGenOptions{Preset: TexLUTPresetIdentity, Size: size})
		if err != nil {
			t.Fatalf("GenerateStripLUT(size=%d): %v", size, err)
		}
		if lut.Bounds().Dx() != size*size || lut.Bounds().Dy() != size {
			t.Fatalf("size %d: got strip %dx%d, want %dx%d", size, lut.Bounds().Dx(), lut.Bounds().Dy(), size*size, size)
		}
		if rep.Mode != "gen" || rep.LUTSize != size || rep.Width != size*size || rep.Height != size || rep.Preset != "identity" {
			t.Fatalf("size %d: unexpected report: %+v", size, rep)
		}

		out, err := ApplyStripLUT(src, lut, 1.0, true)
		if err != nil {
			t.Fatalf("ApplyStripLUT(size=%d): %v", size, err)
		}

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

	// Default size should be 16 (256x16).
	lutDef, repDef, err := GenerateStripLUT(TexLUTGenOptions{})
	if err != nil {
		t.Fatalf("GenerateStripLUT default: %v", err)
	}
	if lutDef.Bounds().Dx() != 256 || lutDef.Bounds().Dy() != 16 || repDef.LUTSize != 16 || repDef.Preset != "identity" {
		t.Fatalf("unexpected default LUT: %dx%d %+v", lutDef.Bounds().Dx(), lutDef.Bounds().Dy(), repDef)
	}

	// Invalid sizes must fail.
	for _, badSize := range []int{-1, 4, 12, 64} {
		if _, _, err := GenerateStripLUT(TexLUTGenOptions{Size: badSize}); err == nil {
			t.Fatalf("expected error for invalid size %d", badSize)
		}
	}
}

func TestTexLUTAllPresetsColorShift(t *testing.T) {
	src := tlutMakeColorTestImage(24, 24)

	for _, preset := range ListTexLUTPresets() {
		if preset == TexLUTPresetIdentity {
			continue
		}
		lut, rep, err := GenerateStripLUT(TexLUTGenOptions{Preset: preset, Size: 16})
		if err != nil {
			t.Fatalf("preset %s: generate: %v", preset, err)
		}
		if rep.Width != 256 || rep.Height != 16 || rep.Preset != string(preset) {
			t.Fatalf("preset %s: unexpected report %+v", preset, rep)
		}
		out, err := ApplyStripLUT(src, lut, 1.0, true)
		if err != nil {
			t.Fatalf("preset %s: apply: %v", preset, err)
		}
		if bytes.Equal(src.Pix, out.Pix) {
			t.Fatalf("preset %s produced no color change", preset)
		}
	}

	// noir-bw must produce exact R == G == B grayscale on every pixel.
	noirLUT, _, err := GenerateStripLUT(TexLUTGenOptions{Preset: TexLUTPresetNoirBW, Size: 16})
	if err != nil {
		t.Fatalf("noir-bw generate: %v", err)
	}
	noirOut, err := ApplyStripLUT(src, noirLUT, 1.0, true)
	if err != nil {
		t.Fatalf("noir-bw apply: %v", err)
	}
	for y := range noirOut.Bounds().Dy() {
		for x := range noirOut.Bounds().Dx() {
			c := noirOut.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B {
				t.Fatalf("noir-bw pixel (%d,%d) not grayscale: %+v", x, y, c)
			}
		}
	}

	// teal-orange must cool shadows (B > R) and warm highlights (R > B).
	toLUT, _, err := GenerateStripLUT(TexLUTGenOptions{Preset: TexLUTPresetTealOrange, Size: 16})
	if err != nil {
		t.Fatalf("teal-orange generate: %v", err)
	}
	swatches := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	swatches.SetNRGBA(0, 0, color.NRGBA{R: 50, G: 50, B: 50, A: 255})    // shadow
	swatches.SetNRGBA(1, 0, color.NRGBA{R: 210, G: 210, B: 210, A: 255}) // highlight
	toOut, err := ApplyStripLUT(swatches, toLUT, 1.0, true)
	if err != nil {
		t.Fatalf("teal-orange apply: %v", err)
	}
	shadow := toOut.NRGBAAt(0, 0)
	highlight := toOut.NRGBAAt(1, 0)
	if shadow.B <= shadow.R {
		t.Fatalf("teal-orange expected cooled shadow (B > R), got %+v", shadow)
	}
	if highlight.R <= highlight.B {
		t.Fatalf("teal-orange expected warmed highlight (R > B), got %+v", highlight)
	}

	// vintage-warm lifts black and warms highlights.
	vwLUT, _, _ := GenerateStripLUT(TexLUTGenOptions{Preset: TexLUTPresetVintageWarm, Size: 16})
	vwIn := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	vwIn.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	vwIn.SetNRGBA(1, 0, color.NRGBA{R: 180, G: 180, B: 180, A: 255})
	vwOut, err := ApplyStripLUT(vwIn, vwLUT, 1.0, true)
	if err != nil {
		t.Fatalf("vintage-warm apply: %v", err)
	}
	if vwOut.NRGBAAt(0, 0).R == 0 {
		t.Fatalf("vintage-warm expected lifted black, got %+v", vwOut.NRGBAAt(0, 0))
	}
	if vwOut.NRGBAAt(1, 0).R <= vwOut.NRGBAAt(1, 0).B {
		t.Fatalf("vintage-warm expected warm mid/highlight (R > B), got %+v", vwOut.NRGBAAt(1, 0))
	}
}

func TestTexLUTStrengthZeroAndPreserveAlpha(t *testing.T) {
	src := tlutMakeColorTestImage(16, 16)
	lut, _, err := GenerateStripLUT(TexLUTGenOptions{Preset: TexLUTPresetNoirBW, Size: 16})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	// Strength 0 with preserveAlpha=true must be bit-exact identity.
	out0, err := ApplyStripLUT(src, lut, 0.0, true)
	if err != nil {
		t.Fatalf("ApplyStripLUT strength 0: %v", err)
	}
	if !bytes.Equal(src.Pix, out0.Pix) {
		t.Fatalf("expected strength 0 to be exact identity")
	}

	// preserveAlpha=false forces alpha to 255.
	outOpaque, err := ApplyStripLUT(src, lut, 0.5, false)
	if err != nil {
		t.Fatalf("ApplyStripLUT preserveAlpha=false: %v", err)
	}
	for y := range outOpaque.Bounds().Dy() {
		for x := range outOpaque.Bounds().Dx() {
			if a := outOpaque.NRGBAAt(x, y).A; a != 255 {
				t.Fatalf("expected opaque alpha 255 at (%d,%d), got %d", x, y, a)
			}
		}
	}
}

func TestTexLUTValidationErrors(t *testing.T) {
	src := tlutMakeColorTestImage(8, 8)
	badLUT := image.NewNRGBA(image.Rect(0, 0, 100, 16))
	if _, err := ApplyStripLUT(src, badLUT, 1.0, true); err == nil {
		t.Fatalf("expected error for invalid strip LUT dimensions 100x16")
	}
	tinyLUT := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	if _, err := ApplyStripLUT(src, tinyLUT, 1.0, true); err == nil {
		t.Fatalf("expected error for 1x1 strip LUT")
	}
	validLUT, _, _ := GenerateStripLUT(TexLUTGenOptions{Preset: TexLUTPresetIdentity, Size: 16})
	if _, err := ApplyStripLUT(src, validLUT, -0.1, true); err == nil {
		t.Fatalf("expected error for negative strength")
	}
	if _, err := ApplyStripLUT(src, validLUT, 1.5, true); err == nil {
		t.Fatalf("expected error for strength > 1")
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

	genRep, err := GenerateStripLUTFile(lutPath, TexLUTGenOptions{Preset: TexLUTPresetTealOrange, Size: 16})
	if err != nil {
		t.Fatalf("GenerateStripLUTFile: %v", err)
	}
	if genRep.Output != lutPath || genRep.Width != 256 || genRep.Height != 16 || genRep.LUTSize != 16 {
		t.Fatalf("unexpected gen report: %+v", genRep)
	}

	applyOpts := DefaultTexLUTApplyOptions()
	applyOpts.LUTPath = lutPath
	applyOpts.Strength = 0.85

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
	presetOpts := DefaultTexLUTApplyOptions()
	presetOpts.Preset = TexLUTPresetNoirBW
	presetRep, err := ApplyLUTFile(inPath, outPreset, presetOpts)
	if err != nil {
		t.Fatalf("ApplyLUTFile preset: %v", err)
	}
	if presetRep.Preset != "noir-bw" || presetRep.LUT != "" || presetRep.LUTSize != 32 {
		t.Fatalf("unexpected preset report: %+v", presetRep)
	}
}
