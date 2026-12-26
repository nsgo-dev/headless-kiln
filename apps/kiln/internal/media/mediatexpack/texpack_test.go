package mediatexpack

import (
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

func ptrFloat64(v float64) *float64 { return &v }
