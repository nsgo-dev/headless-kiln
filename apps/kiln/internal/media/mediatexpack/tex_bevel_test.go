package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tbvlMakeCenteredSquare(size, sq int, fg color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	start := (size - sq) / 2
	end := start + sq
	for y := start; y < end; y++ {
		for x := start; x < end; x++ {
			img.SetNRGBA(x, y, fg)
		}
	}
	return img
}

func TestTexBevelProfilesAndParse(t *testing.T) {
	profiles := ListTexBevelProfiles()
	if len(profiles) != 4 {
		t.Fatalf("expected 4 profiles, got %d", len(profiles))
	}
	for _, p := range profiles {
		got, err := ParseTexBevelProfile(" " + string(p) + " ")
		if err != nil || got != p {
			t.Fatalf("ParseTexBevelProfile(%q) = %q, %v", p, got, err)
		}
	}
	if _, err := ParseTexBevelProfile("unknown"); err == nil {
		t.Fatalf("expected error for unknown profile")
	}
	for _, s := range []string{"", "alpha", "luma", " LUMA "} {
		if _, err := ParseTexBevelSource(s); err != nil {
			t.Fatalf("ParseTexBevelSource(%q) unexpected error: %v", s, err)
		}
	}
	if _, err := ParseTexBevelSource("blue"); err == nil {
		t.Fatalf("expected error for invalid source")
	}
}

func TestTexBevelCenteredSquareProfiles(t *testing.T) {
	// 32x32 mid-gray opaque square centered in 64x64 transparent canvas: [16..47] x [16..47].
	src := tbvlMakeCenteredSquare(64, 32, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	midHeights := make(map[TexBevelProfile]uint8, 4)
	for _, prof := range ListTexBevelProfiles() {
		opts := DefaultTexBevelOptions()
		opts.Profile = prof
		opts.Width = 8.0

		emb, nrm, hgt, rep, err := GenerateTextureBevel(src, opts)
		if err != nil {
			t.Fatalf("profile %s: %v", prof, err)
		}
		if rep.ImgWidth != 64 || rep.ImgHeight != 64 || rep.ForegroundPixels != 32*32 || rep.Profile != string(prof) {
			t.Fatalf("profile %s: unexpected report %+v", prof, rep)
		}
		if rep.MeanHeight <= 0 || rep.MeanHeight >= 1 {
			t.Fatalf("profile %s: expected 0 < MeanHeight < 1, got %v", prof, rep.MeanHeight)
		}

		// Outside is height 0; deep interior (32, 32) is 255.
		if got := hgt.NRGBAAt(4, 4).R; got != 0 {
			t.Fatalf("profile %s: outside height = %d, want 0", prof, got)
		}
		if got := hgt.NRGBAAt(32, 32).R; got != 255 {
			t.Fatalf("profile %s: interior height = %d, want 255", prof, got)
		}

		// Monotonic non-decreasing ramp from left border x=16 inward to x=24 at y=32.
		prev := uint8(0)
		for x := 16; x <= 24; x++ {
			cur := hgt.NRGBAAt(x, 32).R
			if cur < prev {
				t.Fatalf("profile %s: height not monotonic at x=%d: %d < %d", prof, x, cur, prev)
			}
			prev = cur
		}
		// Border pixel at x=16 has distance 1 -> strictly between 0 and 255.
		if b := hgt.NRGBAAt(16, 32).R; b == 0 || b == 255 {
			t.Fatalf("profile %s: expected intermediate bevel height at border x=16, got %d", prof, b)
		}
		midHeights[prof] = hgt.NRGBAAt(17, 32).R

		// Deep interior normal is flat (128, 128, 255).
		cNrm := nrm.NRGBAAt(32, 32)
		if cNrm.R != 128 || cNrm.G != 128 || cNrm.B != 255 || cNrm.A != 255 {
			t.Fatalf("profile %s: center normal = %+v, want (128,128,255,255)", prof, cNrm)
		}

		// Embossed alpha matches source alpha everywhere.
		for y := range 64 {
			for x := range 64 {
				if emb.NRGBAAt(x, y).A != src.NRGBAAt(x, y).A {
					t.Fatalf("profile %s: alpha mismatch at (%d,%d): got %d want %d", prof, x, y, emb.NRGBAAt(x, y).A, src.NRGBAAt(x, y).A)
				}
			}
		}
	}

	// Profiles should produce distinct ramp values near the border (x=17, d=2, t=0.25).
	// smooth(0.25)=0.156 < linear(0.25)=0.25 < chisel(0.25)=0.50 < round(0.25)=0.661.
	if !(midHeights[TexBevelSmooth] < midHeights[TexBevelLinear] &&
		midHeights[TexBevelLinear] < midHeights[TexBevelChisel] &&
		midHeights[TexBevelChisel] < midHeights[TexBevelRound]) {
		t.Fatalf("expected smooth < linear < chisel < round at t=0.25, got %+v", midHeights)
	}
}

func TestTexBevelNormalDirectionsAndDirectX(t *testing.T) {
	src := tbvlMakeCenteredSquare(64, 32, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	optsGL := DefaultTexBevelOptions()
	optsGL.Profile = TexBevelLinear
	optsGL.Width = 8.0
	optsGL.DirectX = false

	_, nrmGL, _, _, err := GenerateTextureBevel(src, optsGL)
	if err != nil {
		t.Fatalf("OpenGL bevel: %v", err)
	}

	// Left bevel (x=18, y=32): normal tilts left (-X -> R < 128).
	if p := nrmGL.NRGBAAt(18, 32); p.R >= 128 {
		t.Fatalf("left bevel OpenGL normal R=%d, want < 128", p.R)
	}
	// Right bevel (x=45, y=32): normal tilts right (+X -> R > 128).
	if p := nrmGL.NRGBAAt(45, 32); p.R <= 128 {
		t.Fatalf("right bevel OpenGL normal R=%d, want > 128", p.R)
	}
	// Top bevel (x=32, y=18): normal tilts up (+Y OpenGL -> G > 128).
	topGL := nrmGL.NRGBAAt(32, 18)
	if topGL.G <= 128 {
		t.Fatalf("top bevel OpenGL normal G=%d, want > 128", topGL.G)
	}
	// Bottom bevel (x=32, y=45): normal tilts down (-Y OpenGL -> G < 128).
	botGL := nrmGL.NRGBAAt(32, 45)
	if botGL.G >= 128 {
		t.Fatalf("bottom bevel OpenGL normal G=%d, want < 128", botGL.G)
	}

	optsDX := optsGL
	optsDX.DirectX = true
	_, nrmDX, _, _, err := GenerateTextureBevel(src, optsDX)
	if err != nil {
		t.Fatalf("DirectX bevel: %v", err)
	}

	topDX := nrmDX.NRGBAAt(32, 18)
	botDX := nrmDX.NRGBAAt(32, 45)
	if topDX.G >= 128 {
		t.Fatalf("top bevel DirectX normal G=%d, want < 128", topDX.G)
	}
	if botDX.G <= 128 {
		t.Fatalf("bottom bevel DirectX normal G=%d, want > 128", botDX.G)
	}
	if topDX.R != topGL.R || topDX.B != topGL.B {
		t.Fatalf("DirectX should only flip G: GL=%+v DX=%+v", topGL, topDX)
	}
}

func TestTexBevelEmbossedLightingAndLumaSource(t *testing.T) {
	src := tbvlMakeCenteredSquare(64, 32, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	// Default top-left light (315 deg, 45 deg elevation).
	emb, _, _, _, err := GenerateTextureBevel(src, TexBevelOptions{})
	if err != nil {
		t.Fatalf("GenerateTextureBevel: %v", err)
	}

	center := emb.NRGBAAt(32, 32)
	if center.R != 128 || center.G != 128 || center.B != 128 || center.A != 255 {
		t.Fatalf("expected flat interior unchanged (128,128,128,255), got %+v", center)
	}

	topLeft := emb.NRGBAAt(18, 18)
	botRight := emb.NRGBAAt(45, 45)
	if topLeft.R <= 128 || topLeft.G <= 128 || topLeft.B <= 128 {
		t.Fatalf("expected top-left bevel brightened > 128, got %+v", topLeft)
	}
	if botRight.R >= 128 || botRight.G >= 128 || botRight.B >= 128 {
		t.Fatalf("expected bottom-right bevel darkened < 128, got %+v", botRight)
	}

	// Luma source on opaque image: white 32x32 square on black background.
	lumaSrc := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
			if x >= 16 && x < 48 && y >= 16 && y < 48 {
				c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			lumaSrc.SetNRGBA(x, y, c)
		}
	}
	opts := DefaultTexBevelOptions()
	opts.Source = "luma"
	_, _, hgt, rep, err := GenerateTextureBevel(lumaSrc, opts)
	if err != nil {
		t.Fatalf("luma bevel: %v", err)
	}
	if rep.ForegroundPixels != 32*32 {
		t.Fatalf("luma foreground pixels = %d, want %d", rep.ForegroundPixels, 32*32)
	}
	if hgt.NRGBAAt(4, 4).R != 0 || hgt.NRGBAAt(32, 32).R != 255 {
		t.Fatalf("luma height unexpected: out=%d in=%d", hgt.NRGBAAt(4, 4).R, hgt.NRGBAAt(32, 32).R)
	}
}

func TestTexBevelFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "icon.png")
	src := tbvlMakeCenteredSquare(64, 32, color.NRGBA{R: 90, G: 150, B: 210, A: 255})
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexBevelOptions()
	opts.Profile = TexBevelRound
	opts.Width = 6.0

	emb1 := filepath.Join(dir, "emb1.png")
	nrm1 := filepath.Join(dir, "nrm1.png")
	hgt1 := filepath.Join(dir, "hgt1.png")
	rep1, err := GenerateTextureBevelFile(inPath, emb1, nrm1, hgt1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if rep1.Input != inPath || rep1.Output != emb1 || rep1.NormalOut != nrm1 || rep1.HeightOut != hgt1 {
		t.Fatalf("unexpected report paths: %+v", rep1)
	}

	emb2 := filepath.Join(dir, "emb2.png")
	nrm2 := filepath.Join(dir, "nrm2.png")
	hgt2 := filepath.Join(dir, "hgt2.png")
	rep2, err := GenerateTextureBevelFile(inPath, emb2, nrm2, hgt2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1.MeanHeight != rep2.MeanHeight || rep1.ForegroundPixels != rep2.ForegroundPixels {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	for _, pair := range [][2]string{{emb1, emb2}, {nrm1, nrm2}, {hgt1, hgt2}} {
		b1, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatalf("read %s: %v", pair[0], err)
		}
		b2, err := os.ReadFile(pair[1])
		if err != nil {
			t.Fatalf("read %s: %v", pair[1], err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic PNG output between %s and %s", pair[0], pair[1])
		}
		img, err := png.Decode(bytes.NewReader(b1))
		if err != nil {
			t.Fatalf("decode %s: %v", pair[0], err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("unexpected decoded size for %s: %v", pair[0], img.Bounds())
		}
	}
}

func TestTexBevelValidationErrors(t *testing.T) {
	if _, _, _, _, err := GenerateTextureBevel(nil, DefaultTexBevelOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	src := tbvlMakeCenteredSquare(16, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	badOpts := []TexBevelOptions{
		{Profile: "bogus"},
		{Width: 0.5, WidthSet: true},
		{Width: 200, WidthSet: true},
		{Source: "z"},
		{Cutoff: -0.1, CutoffSet: true},
		{Cutoff: 1.5, CutoffSet: true},
		{Strength: 0.05, StrengthSet: true},
		{Strength: 40, StrengthSet: true},
		{LightElevationDeg: 2, LightElevationDegSet: true},
		{LightElevationDeg: 89, LightElevationDegSet: true},
	}
	for i, opts := range badOpts {
		if _, _, _, _, err := GenerateTextureBevel(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}
	if _, err := GenerateTextureBevelFile("", "a.png", "", "", DefaultTexBevelOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := GenerateTextureBevelFile("in.png", "", "", "", DefaultTexBevelOptions()); err == nil {
		t.Fatalf("expected error when no output paths are provided")
	}
	if _, err := GenerateTextureBevelFile("in.png", "out.bmp", "", "", DefaultTexBevelOptions()); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}
}
