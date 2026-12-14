package media

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestTexPackParseChannelSpec(t *testing.T) {
	tests := []struct {
		raw       string
		wantPath  string
		wantSel   ChannelSelect
		wantInv   bool
		wantConst *float64
		wantErr   bool
	}{
		{raw: "1.0", wantConst: ptrFloat64(1.0)},
		{raw: "0", wantConst: ptrFloat64(0.0)},
		{raw: "0.25", wantConst: ptrFloat64(0.25)},
		{raw: "~0.25", wantInv: true, wantConst: ptrFloat64(0.75)},
		{raw: "ao.png", wantPath: "ao.png", wantSel: ChannelLuma},
		{raw: "orm.png:g", wantPath: "orm.png", wantSel: ChannelG},
		{raw: "orm.png:R", wantPath: "orm.png", wantSel: ChannelR},
		{raw: "orm.png.b", wantPath: "orm.png", wantSel: ChannelB},
		{raw: "~roughness.png", wantPath: "roughness.png", wantSel: ChannelLuma, wantInv: true},
		{raw: "~orm.png:a", wantPath: "orm.png", wantSel: ChannelA, wantInv: true},
		{raw: `C:\assets\orm.png:g`, wantPath: `C:\assets\orm.png`, wantSel: ChannelG},
		{raw: `C:\assets\ao.png`, wantPath: `C:\assets\ao.png`, wantSel: ChannelLuma},
		{raw: "", wantErr: true},
		{raw: "~", wantErr: true},
		{raw: "-0.1", wantErr: true},
		{raw: "1.5", wantErr: true},
		{raw: "orm.png:z", wantErr: true},
	}

	for _, tc := range tests {
		got, err := ParseChannelSpec(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseChannelSpec(%q) succeeded (%+v), want error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseChannelSpec(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if tc.wantConst != nil {
			if got.Constant == nil || math.Abs(*got.Constant-*tc.wantConst) > 1e-9 {
				t.Errorf("ParseChannelSpec(%q).Constant = %v, want %v", tc.raw, got.Constant, *tc.wantConst)
			}
			if got.Path != "" {
				t.Errorf("ParseChannelSpec(%q).Path = %q, want empty", tc.raw, got.Path)
			}
		} else {
			if got.Constant != nil {
				t.Errorf("ParseChannelSpec(%q).Constant = %v, want nil", tc.raw, *got.Constant)
			}
			if got.Path != tc.wantPath || got.Channel != tc.wantSel || got.Invert != tc.wantInv {
				t.Errorf("ParseChannelSpec(%q) = {Path:%q Channel:%q Invert:%v}, want {%q %q %v}",
					tc.raw, got.Path, got.Channel, got.Invert, tc.wantPath, tc.wantSel, tc.wantInv)
			}
		}
	}
}

func TestTexPackChannels(t *testing.T) {
	// 2x2 RGB source where each channel carries distinct values, including A=0 to verify straight-alpha preservation.
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			src.SetNRGBA(x, y, color.NRGBA{R: 50, G: 150, B: 200, A: 0})
		}
	}
	// Smaller 1x1 roughness map (0.2 -> ~51) to verify bilinear upscaling to largest input (2x2).
	rough := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	rough.SetNRGBA(0, 0, color.NRGBA{R: 51, G: 51, B: 51, A: 255})

	// Unity-mask style: R=src:b (200), G=src:r (50), B=constant 1.0 (255), A=~rough (204).
	packed, err := PackChannels(
		ChannelSource{Image: src, Channel: ChannelB},
		ChannelSource{Image: src, Channel: ChannelR},
		ChannelSource{Constant: 1.0},
		ChannelSource{Image: rough, Channel: ChannelLuma, Invert: true},
		TexPackOptions{},
	)
	if err != nil {
		t.Fatalf("PackChannels: %v", err)
	}
	if packed.Bounds().Dx() != 2 || packed.Bounds().Dy() != 2 {
		t.Fatalf("packed size = %v, want 2x2", packed.Bounds())
	}
	got := packed.NRGBAAt(1, 1)
	want := color.NRGBA{R: 200, G: 50, B: 255, A: 204}
	if got != want {
		t.Fatalf("packed pixel = %+v, want %+v", got, want)
	}

	// Verify POT rounding and explicit resize.
	nonPOT := image.NewNRGBA(image.Rect(0, 0, 3, 5))
	for y := range 5 {
		for x := range 3 {
			nonPOT.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
		}
	}
	potImg, err := PackChannels(
		ChannelSource{Image: nonPOT, Channel: ChannelR},
		ChannelSource{Constant: 0.5},
		ChannelSource{Constant: 0.0},
		ChannelSource{Constant: 0.0},
		TexPackOptions{POT: true},
	)
	if err != nil {
		t.Fatalf("PackChannels POT: %v", err)
	}
	if potImg.Bounds().Dx() != 4 || potImg.Bounds().Dy() != 8 {
		t.Fatalf("POT size = %dx%d, want 4x8", potImg.Bounds().Dx(), potImg.Bounds().Dy())
	}
	// A=0 must not zero out R/G/B in NRGBA output.
	p := potImg.NRGBAAt(2, 4)
	if p.R != 120 || p.G != 128 || p.B != 0 || p.A != 0 {
		t.Fatalf("POT pixel = %+v, want {120 128 0 0}", p)
	}
}

func TestNormalMapConversion(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 60, B: 220, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 255, A: 128})
	// Non-unit length normal (shortened vector)
	src.SetNRGBA(0, 1, color.NRGBA{R: 192, G: 128, B: 192, A: 255})
	// Degenerate zero vector
	src.SetNRGBA(1, 1, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	// 1. Flip-Y only: exact green inversion, R/B/A untouched, involution holds.
	flipped, err := ConvertNormalMap(src, NormalMapOptions{FlipY: true})
	if err != nil {
		t.Fatalf("ConvertNormalMap FlipY: %v", err)
	}
	p00 := flipped.NRGBAAt(0, 0)
	if p00 != (color.NRGBA{R: 200, G: 195, B: 220, A: 255}) {
		t.Fatalf("FlipY (0,0) = %+v, want {200 195 220 255}", p00)
	}
	roundTrip, err := ConvertNormalMap(flipped, NormalMapOptions{FlipY: true})
	if err != nil {
		t.Fatalf("ConvertNormalMap FlipY round-trip: %v", err)
	}
	if !bytes.Equal(roundTrip.Pix, src.Pix) {
		t.Fatalf("FlipY round-trip did not match source exactly")
	}

	// 2. Strength=0 flattens every normal to (0, 0, 1) -> (128, 128, 255) while preserving alpha.
	flat, err := ConvertNormalMap(src, NormalMapOptions{Strength: 0, StrengthSet: true})
	if err != nil {
		t.Fatalf("ConvertNormalMap Strength=0: %v", err)
	}
	if got := flat.NRGBAAt(0, 0); got != (color.NRGBA{R: 128, G: 128, B: 255, A: 255}) {
		t.Fatalf("Strength=0 (0,0) = %+v, want {128 128 255 255}", got)
	}
	if got := flat.NRGBAAt(1, 0); got != (color.NRGBA{R: 128, G: 128, B: 255, A: 128}) {
		t.Fatalf("Strength=0 (1,0) = %+v, want {128 128 255 128}", got)
	}

	// 3. Renormalize ensures unit length ~1.0 for every pixel.
	renorm, err := ConvertNormalMap(src, NormalMapOptions{Renormalize: true})
	if err != nil {
		t.Fatalf("ConvertNormalMap Renormalize: %v", err)
	}
	for y := range 2 {
		for x := range 2 {
			c := renorm.NRGBAAt(x, y)
			nx := (float64(c.R)/255.0)*2 - 1
			ny := (float64(c.G)/255.0)*2 - 1
			nz := (float64(c.B)/255.0)*2 - 1
			length := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if math.Abs(length-1.0) > 0.02 {
				t.Errorf("Renormalize (%d,%d) = %+v has length %.4f, want ~1.0", x, y, c, length)
			}
		}
	}

	// 4. Strength=2.0 increases XY tilt relative to Strength=0.5.
	strong, err := ConvertNormalMap(src, NormalMapOptions{Strength: 2.0, StrengthSet: true})
	if err != nil {
		t.Fatalf("ConvertNormalMap Strength=2.0: %v", err)
	}
	weak, err := ConvertNormalMap(src, NormalMapOptions{Strength: 0.5, StrengthSet: true})
	if err != nil {
		t.Fatalf("ConvertNormalMap Strength=0.5: %v", err)
	}
	if strong.NRGBAAt(0, 0).B >= weak.NRGBAAt(0, 0).B {
		t.Fatalf("expected higher strength to reduce Z (strong B=%d, weak B=%d)", strong.NRGBAAt(0, 0).B, weak.NRGBAAt(0, 0).B)
	}
}

func TestDilateAlpha(t *testing.T) {
	// 7x7 transparent image with a single opaque red pixel at center (3, 3).
	src := image.NewNRGBA(image.Rect(0, 0, 7, 7))
	island := color.NRGBA{R: 220, G: 40, B: 80, A: 255}
	src.SetNRGBA(3, 3, island)

	out := DilateAlpha(src, 2, 0)
	// Center island must be untouched.
	if got := out.NRGBAAt(3, 3); got != island {
		t.Fatalf("island pixel = %+v, want %+v", got, island)
	}
	// Pixels within Chebyshev distance <= 2 must inherit island RGB while keeping A=0.
	for y := range 7 {
		for x := range 7 {
			if x == 3 && y == 3 {
				continue
			}
			dist := max(absInt(x-3), absInt(y-3))
			got := out.NRGBAAt(x, y)
			if got.A != 0 {
				t.Errorf("(%d,%d) alpha = %d, want 0", x, y, got.A)
			}
			if dist <= 2 {
				if got.R != island.R || got.G != island.G || got.B != island.B {
					t.Errorf("(%d,%d) dist=%d rgb=(%d,%d,%d), want (%d,%d,%d)",
						x, y, dist, got.R, got.G, got.B, island.R, island.G, island.B)
				}
			} else {
				if got.R != 0 || got.G != 0 || got.B != 0 {
					t.Errorf("(%d,%d) dist=%d rgb=(%d,%d,%d), want (0,0,0)",
						x, y, dist, got.R, got.G, got.B)
				}
			}
		}
	}

	// Verify determinism on two competing islands.
	two := image.NewNRGBA(image.Rect(0, 0, 5, 1))
	two.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
	two.SetNRGBA(4, 0, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
	a := DilateAlpha(two, 3, 0)
	b := DilateAlpha(two, 3, 0)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("DilateAlpha is not deterministic")
	}
	mid := a.NRGBAAt(2, 0)
	if mid.R != 100 || mid.B != 100 || mid.A != 0 {
		t.Fatalf("midpoint between red and blue islands = %+v, want {100 0 100 0}", mid)
	}
}

func ptrFloat64(v float64) *float64 { return &v }
