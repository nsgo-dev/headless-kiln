package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexRampTypeParsing(t *testing.T) {
	types := ListTexRampTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 ramp types, got %d", len(types))
	}
	for _, rt := range types {
		got, err := ParseTexRampType(" " + string(rt) + " ")
		if err != nil {
			t.Fatalf("ParseTexRampType(%q) error: %v", rt, err)
		}
		if got != rt {
			t.Fatalf("ParseTexRampType(%q) = %q, want %q", rt, got, rt)
		}
	}
	if _, err := ParseTexRampType("unknown"); err == nil {
		t.Fatalf("expected error for unknown ramp type")
	}
}

func TestTexRampParseStops(t *testing.T) {
	// Auto-spaced 2 stops.
	stops, err := ParseTexRampStops("#000000,#ffffff")
	if err != nil {
		t.Fatalf("ParseTexRampStops auto-spaced: %v", err)
	}
	if len(stops) != 2 || stops[0].Pos != 0 || stops[1].Pos != 1 {
		t.Fatalf("unexpected auto-spaced stops: %+v", stops)
	}
	if stops[0].Color != (color.NRGBA{0, 0, 0, 255}) || stops[1].Color != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatalf("unexpected colors: %+v", stops)
	}

	// Explicit positions + #RRGGBBAA alpha + unsorted input.
	stops, err = ParseTexRampStops("#0000ff80:1,#ff0000ff:0,#00ff0040:0.5")
	if err != nil {
		t.Fatalf("ParseTexRampStops explicit alpha: %v", err)
	}
	if len(stops) != 3 {
		t.Fatalf("expected 3 stops, got %d", len(stops))
	}
	if stops[0].Pos != 0 || stops[0].Color != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("stop 0 mismatch: %+v", stops[0])
	}
	if stops[1].Pos != 0.5 || stops[1].Color != (color.NRGBA{0, 255, 0, 0x40}) {
		t.Fatalf("stop 1 mismatch: %+v", stops[1])
	}
	if stops[2].Pos != 1 || stops[2].Color != (color.NRGBA{0, 0, 255, 0x80}) {
		t.Fatalf("stop 2 mismatch: %+v", stops[2])
	}

	// Invalid cases.
	badSpecs := []string{
		"",
		"#ffffff",
		"#zzzzzz,#ffffff",
		"#fff,#ffffff",
		"#000000:-0.1,#ffffff:1",
		"#000000:0,#ffffff:1.5",
		"#000000:nan,#ffffff:1",
		"#000000,,#ffffff",
	}
	for _, spec := range badSpecs {
		if _, err := ParseTexRampStops(spec); err == nil {
			t.Fatalf("expected error for invalid stops spec %q", spec)
		}
	}
}

func TestTexRampLinearAndAngle90(t *testing.T) {
	stops, err := ParseTexRampStops("#ff0000,#0000ff")
	if err != nil {
		t.Fatalf("ParseTexRampStops: %v", err)
	}

	// Default angle 0: left-to-right exact start/end colors.
	img, rep, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampLinear,
		Width:  17,
		Height: 9,
		Stops:  stops,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp linear: %v", err)
	}
	if rep.Type != "linear" || rep.Width != 17 || rep.Height != 9 || rep.StopCount != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if got := img.NRGBAAt(0, 4); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("left edge = %v, want red", got)
	}
	if got := img.NRGBAAt(16, 4); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatalf("right edge = %v, want blue", got)
	}
	mid := img.NRGBAAt(8, 4)
	if mid.R < 126 || mid.R > 129 || mid.B < 126 || mid.B > 129 {
		t.Fatalf("midpoint = %v, want ~128 purple", mid)
	}

	// Angle 90: top-to-bottom exact start/end colors.
	img90, _, err := GenerateTexRamp(TexRampOptions{
		Type:     TexRampLinear,
		Width:    9,
		Height:   17,
		Stops:    stops,
		AngleDeg: 90,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp linear angle 90: %v", err)
	}
	if got := img90.NRGBAAt(4, 0); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("top edge at angle 90 = %v, want red", got)
	}
	if got := img90.NRGBAAt(4, 16); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatalf("bottom edge at angle 90 = %v, want blue", got)
	}
}

func TestTexRampRadialWithAlpha(t *testing.T) {
	stops, err := ParseTexRampStops("#ffffffff,#ff800000")
	if err != nil {
		t.Fatalf("ParseTexRampStops: %v", err)
	}
	img, _, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampRadial,
		Width:  33,
		Height: 33,
		Stops:  stops,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp radial: %v", err)
	}
	// Exact center (16,16) has t=0 -> stop0.
	if got := img.NRGBAAt(16, 16); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatalf("radial center = %v, want opaque white", got)
	}
	// Edge midpoints and corners have t=1 -> stop1 (alpha 0).
	for _, pt := range []image.Point{{0, 16}, {32, 16}, {16, 0}, {16, 32}, {0, 0}, {32, 32}} {
		if got := img.NRGBAAt(pt.X, pt.Y); got != (color.NRGBA{255, 128, 0, 0}) {
			t.Fatalf("radial edge %v = %v, want stop1", pt, got)
		}
	}
	// Halfway radius (8, 16) -> t=0.5 -> alpha ~128.
	half := img.NRGBAAt(8, 16)
	if half.A < 126 || half.A > 129 {
		t.Fatalf("radial half-radius alpha = %d, want ~128", half.A)
	}
}

func TestTexRampAngular(t *testing.T) {
	img0, _, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampAngular,
		Width:  33,
		Height: 33,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp angular: %v", err)
	}
	// Right of center (angle 0) -> t=0 -> black; bottom (angle +90 deg) -> t=0.25 -> ~64; left (180 deg) -> t=0.5 -> ~128.
	right := img0.NRGBAAt(32, 16)
	bottom := img0.NRGBAAt(16, 32)
	left := img0.NRGBAAt(0, 16)
	top := img0.NRGBAAt(16, 0)
	if right.R != 0 {
		t.Fatalf("angular right = %d, want 0", right.R)
	}
	if bottom.R < 62 || bottom.R > 66 {
		t.Fatalf("angular bottom = %d, want ~64", bottom.R)
	}
	if left.R < 126 || left.R > 129 {
		t.Fatalf("angular left = %d, want ~128", left.R)
	}
	if top.R < 189 || top.R > 193 {
		t.Fatalf("angular top = %d, want ~191", top.R)
	}

	// Rotating by 90 degrees shifts t=0 to bottom.
	img90, _, err := GenerateTexRamp(TexRampOptions{
		Type:     TexRampAngular,
		Width:    33,
		Height:   33,
		AngleDeg: 90,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp angular 90: %v", err)
	}
	if got := img90.NRGBAAt(16, 32).R; got != 0 {
		t.Fatalf("angular rotated 90 bottom = %d, want 0", got)
	}
}

func TestTexRampDiamond(t *testing.T) {
	img, _, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampDiamond,
		Width:  33,
		Height: 33,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp diamond: %v", err)
	}
	if got := img.NRGBAAt(16, 16).R; got != 0 {
		t.Fatalf("diamond center = %d, want 0", got)
	}
	// Edge midpoints and corners clamp to 1.0 -> 255.
	for _, pt := range []image.Point{{0, 16}, {32, 16}, {16, 0}, {16, 32}, {0, 0}} {
		if got := img.NRGBAAt(pt.X, pt.Y).R; got != 255 {
			t.Fatalf("diamond edge %v = %d, want 255", pt, got)
		}
	}
	// Halfway along axis (8, 16) -> dx=0.5, dy=0 -> t=0.5 -> ~128.
	if got := img.NRGBAAt(8, 16).R; got < 126 || got > 129 {
		t.Fatalf("diamond half-axis = %d, want ~128", got)
	}
	// Diagonal (8, 8) -> dx=0.5, dy=0.5 -> t=1.0 -> 255 (distinguishes diamond from radial).
	if got := img.NRGBAAt(8, 8).R; got != 255 {
		t.Fatalf("diamond diagonal (8,8) = %d, want 255", got)
	}
}

func TestTexRampChecker(t *testing.T) {
	stops, _ := ParseTexRampStops("#102030,#f0e0d0")
	img, _, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampChecker,
		Width:  32,
		Height: 32,
		Cells:  4,
		Stops:  stops,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp checker: %v", err)
	}
	c0 := color.NRGBA{0x10, 0x20, 0x30, 255}
	c1 := color.NRGBA{0xf0, 0xe0, 0xd0, 255}
	// 32/4 = 8px per cell.
	if got := img.NRGBAAt(0, 0); got != c0 {
		t.Fatalf("cell (0,0) = %v, want %v", got, c0)
	}
	if got := img.NRGBAAt(8, 0); got != c1 {
		t.Fatalf("cell (1,0) = %v, want %v", got, c1)
	}
	if got := img.NRGBAAt(0, 8); got != c1 {
		t.Fatalf("cell (0,1) = %v, want %v", got, c1)
	}
	if got := img.NRGBAAt(8, 8); got != c0 {
		t.Fatalf("cell (1,1) = %v, want %v", got, c0)
	}
}

func TestTexRampGrid(t *testing.T) {
	stops, _ := ParseTexRampStops("#000000,#00ff00")
	img, _, err := GenerateTexRamp(TexRampOptions{
		Type:      TexRampGrid,
		Width:     64,
		Height:    64,
		Cells:     8,
		LineWidth: 2,
		Stops:     stops,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp grid: %v", err)
	}
	bg := color.NRGBA{0, 0, 0, 255}
	line := color.NRGBA{0, 255, 0, 255}
	// Each cell is 8px; pixels 0,1, 8,9, ... are lines; pixels 2..7 are background.
	if got := img.NRGBAAt(0, 4); got != line {
		t.Fatalf("grid line (0,4) = %v, want %v", got, line)
	}
	if got := img.NRGBAAt(1, 4); got != line {
		t.Fatalf("grid line (1,4) = %v, want %v", got, line)
	}
	if got := img.NRGBAAt(4, 0); got != line {
		t.Fatalf("grid line (4,0) = %v, want %v", got, line)
	}
	if got := img.NRGBAAt(8, 4); got != line {
		t.Fatalf("grid line (8,4) = %v, want %v", got, line)
	}
	if got := img.NRGBAAt(4, 4); got != bg {
		t.Fatalf("grid interior (4,4) = %v, want %v", got, bg)
	}
	if got := img.NRGBAAt(12, 12); got != bg {
		t.Fatalf("grid interior (12,12) = %v, want %v", got, bg)
	}
}

func TestTexRampGammaAndSmooth(t *testing.T) {
	// Gamma 2.0: at t=0.5, 0.5^2 = 0.25 -> ~64.
	imgGamma, rep, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampLinear,
		Width:  17,
		Height: 1,
		Gamma:  2.0,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp gamma: %v", err)
	}
	if rep.Gamma != 2.0 {
		t.Fatalf("report gamma = %v, want 2.0", rep.Gamma)
	}
	if got := imgGamma.NRGBAAt(8, 0).R; got < 62 || got > 66 {
		t.Fatalf("gamma 2.0 midpoint = %d, want ~64", got)
	}

	// Smoothstep vs linear at t=0.25: linear=64, smoothstep=3*(0.25)^2 - 2*(0.25)^3 = 0.15625 -> ~40.
	imgLin, _, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampLinear,
		Width:  17,
		Height: 1,
		Smooth: false,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp linear: %v", err)
	}
	imgSmooth, _, err := GenerateTexRamp(TexRampOptions{
		Type:   TexRampLinear,
		Width:  17,
		Height: 1,
		Smooth: true,
	})
	if err != nil {
		t.Fatalf("GenerateTexRamp smooth: %v", err)
	}
	linQ := imgLin.NRGBAAt(4, 0).R
	smoothQ := imgSmooth.NRGBAAt(4, 0).R
	if smoothQ >= linQ {
		t.Fatalf("expected smoothstep at t=0.25 (%d) < linear (%d)", smoothQ, linQ)
	}
	if smoothQ < 38 || smoothQ > 42 {
		t.Fatalf("smoothstep at t=0.25 = %d, want ~40", smoothQ)
	}
}

func TestTexRampFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "ramp_a.png")
	outB := filepath.Join(dir, "ramp_b.png")

	stops, err := ParseTexRampStops("#ff2200ff:0,#ffaa00cc:0.4,#00000000:1")
	if err != nil {
		t.Fatalf("ParseTexRampStops: %v", err)
	}
	opts := TexRampOptions{
		Type:   TexRampRadial,
		Width:  64,
		Height: 64,
		Stops:  stops,
		Gamma:  1.6,
		Smooth: true,
	}

	repA, err := GenerateTexRampFile(outA, opts)
	if err != nil {
		t.Fatalf("GenerateTexRampFile A: %v", err)
	}
	repB, err := GenerateTexRampFile(outB, opts)
	if err != nil {
		t.Fatalf("GenerateTexRampFile B: %v", err)
	}
	if repA.Output != outA || repA.Width != 64 || repA.Height != 64 || repA.StopCount != 3 {
		t.Fatalf("unexpected report: %+v", repA)
	}
	if repB.Output != outB {
		t.Fatalf("unexpected report B: %+v", repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic PNG outputs")
	}

	decoded, err := png.Decode(bytes.NewReader(bytesA))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("decoded bounds = %v, want 64x64", decoded.Bounds())
	}
}

func TestTexRampValidationErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		opts TexRampOptions
	}{
		{"bad type", TexRampOptions{Type: "bogus"}},
		{"width too large", TexRampOptions{Width: 5000}},
		{"width negative", TexRampOptions{Width: -1}},
		{"height too large", TexRampOptions{Height: 5000}},
		{"single stop", TexRampOptions{Stops: []TexRampStop{{Pos: 0}}}},
		{"stop pos out of range", TexRampOptions{Stops: []TexRampStop{{Pos: -0.1}, {Pos: 1}}}},
		{"gamma too low", TexRampOptions{Gamma: 0.05}},
		{"gamma too high", TexRampOptions{Gamma: 9.0}},
		{"gamma NaN", TexRampOptions{Gamma: math.NaN()}},
		{"angle Inf", TexRampOptions{AngleDeg: math.Inf(1)}},
		{"cells too low", TexRampOptions{Cells: 1}},
		{"cells too high", TexRampOptions{Cells: 200}},
		{"lineWidth too high", TexRampOptions{LineWidth: 32}},
	}
	for _, tc := range cases {
		if _, _, err := GenerateTexRamp(tc.opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexRampFile("", TexRampOptions{}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := GenerateTexRampFile(filepath.Join(dir, "out.jpg"), TexRampOptions{}); err == nil {
		t.Fatalf("expected error for non-.png output path")
	}
}
