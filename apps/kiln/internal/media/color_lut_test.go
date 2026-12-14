package media

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestColorLUTNeutralIdentityRoundTrip(t *testing.T) {
	opts := DefaultColorGradeOptions()
	opts.Preset = LUTPresetNeutral
	opts.Size = 16

	lut, err := GenerateColorLUT(opts)
	if err != nil {
		t.Fatalf("GenerateColorLUT neutral: %v", err)
	}

	// Build a diverse test image covering corners, midtones, gradients and varying alpha.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / 31),
				G: uint8((y * 255) / 31),
				B: uint8(((x + y) * 255) / 62),
				A: uint8(128 + (x*127)/31),
			})
		}
	}

	dst := lut.ApplyImage(src)
	if dst.Bounds() != src.Bounds() {
		t.Fatalf("bounds mismatch: got %v, want %v", dst.Bounds(), src.Bounds())
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			sc := src.NRGBAAt(x, y)
			dc := dst.NRGBAAt(x, y)
			if absDiffU8(sc.R, dc.R) > 1 || absDiffU8(sc.G, dc.G) > 1 || absDiffU8(sc.B, dc.B) > 1 {
				t.Fatalf("pixel (%d,%d) neutral round-trip drift > 1/255: src=%v dst=%v", x, y, sc, dc)
			}
			if sc.A != dc.A {
				t.Fatalf("pixel (%d,%d) alpha not preserved: src=%d dst=%d", x, y, sc.A, dc.A)
			}
		}
	}
}

func TestColorLUTAllTenPresetsDistinct(t *testing.T) {
	presets := ColorLUTPresets()
	if len(presets) != 10 {
		t.Fatalf("preset count = %d, want 10", len(presets))
	}

	luts := make([]*ColorLUT3D, len(presets))
	for i, p := range presets {
		opts := DefaultColorGradeOptions()
		opts.Preset = p.Name
		opts.Size = 16
		lut, err := GenerateColorLUT(opts)
		if err != nil {
			t.Fatalf("GenerateColorLUT(%s): %v", p.Name, err)
		}
		luts[i] = lut
	}

	for i := 0; i < len(luts); i++ {
		for j := i + 1; j < len(luts); j++ {
			var diff float64
			for k := range luts[i].Data {
				for ch := 0; ch < 3; ch++ {
					diff += math.Abs(luts[i].Data[k][ch] - luts[j].Data[k][ch])
				}
			}
			meanDiff := diff / float64(len(luts[i].Data)*3)
			if meanDiff < 0.005 {
				t.Errorf("presets %s and %s are too similar (mean channel diff = %.6f)", presets[i].Name, presets[j].Name, meanDiff)
			}
		}
	}
}

func TestColorLUTEncodeCubeSyntaxAndOrder(t *testing.T) {
	opts := DefaultColorGradeOptions()
	opts.Preset = LUTPresetNeutral
	opts.Size = 16
	opts.Title = "Kiln Test"

	lut, err := GenerateColorLUT(opts)
	if err != nil {
		t.Fatalf("GenerateColorLUT: %v", err)
	}
	raw := string(lut.EncodeCube())
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) < 5 {
		t.Fatalf("too few lines in .cube: %d", len(lines))
	}
	if lines[0] != `TITLE "Kiln Test"` {
		t.Fatalf("line 0 = %q, want TITLE", lines[0])
	}
	if lines[1] != "DOMAIN_MIN 0.000000 0.000000 0.000000" {
		t.Fatalf("line 1 = %q, want DOMAIN_MIN", lines[1])
	}
	if lines[2] != "DOMAIN_MAX 1.000000 1.000000 1.000000" {
		t.Fatalf("line 2 = %q, want DOMAIN_MAX", lines[2])
	}
	if lines[3] != "LUT_3D_SIZE 16" {
		t.Fatalf("line 3 = %q, want LUT_3D_SIZE 16", lines[3])
	}

	dataLines := lines[4:]
	wantEntries := 16 * 16 * 16
	if len(dataLines) != wantEntries {
		t.Fatalf("entry count = %d, want %d", len(dataLines), wantEntries)
	}
	for i, line := range dataLines {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			t.Fatalf("entry %d has %d fields: %q", i, len(fields), line)
		}
		for ch, f := range fields {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil || v < 0 || v > 1 {
				t.Fatalf("entry %d ch %d invalid float %q: %v", i, ch, f, err)
			}
		}
	}

	// Verify red-fastest, green-middle, blue-slowest ordering on neutral corners.
	if dataLines[0] != "0.000000 0.000000 0.000000" {
		t.Fatalf("origin = %q, want 0 0 0", dataLines[0])
	}
	if dataLines[15] != "1.000000 0.000000 0.000000" {
		t.Fatalf("(1,0,0) = %q, want 1 0 0", dataLines[15])
	}
	if dataLines[15*16] != "0.000000 1.000000 0.000000" {
		t.Fatalf("(0,1,0) = %q, want 0 1 0", dataLines[15*16])
	}
	if dataLines[15*16*16] != "0.000000 0.000000 1.000000" {
		t.Fatalf("(0,0,1) = %q, want 0 0 1", dataLines[15*16*16])
	}
	if dataLines[wantEntries-1] != "1.000000 1.000000 1.000000" {
		t.Fatalf("(1,1,1) = %q, want 1 1 1", dataLines[wantEntries-1])
	}
}

func TestColorLUTStripAndHaldDimensions(t *testing.T) {
	for _, n := range []int{16, 32} {
		opts := DefaultColorGradeOptions()
		opts.Preset = LUTPresetNeutral
		opts.Size = n
		lut, err := GenerateColorLUT(opts)
		if err != nil {
			t.Fatalf("GenerateColorLUT(N=%d): %v", n, err)
		}
		strip := lut.StripImage()
		if strip.Bounds().Dx() != n*n || strip.Bounds().Dy() != n {
			t.Fatalf("N=%d strip dims = %dx%d, want %dx%d", n, strip.Bounds().Dx(), strip.Bounds().Dy(), n*n, n)
		}
		// Verify strip corners: (r=0,g=0,b=0) at (0,0), (r=N-1,g=0,b=0) at (N-1,0), (r=N-1,g=N-1,b=N-1) at (N*N-1,N-1).
		if got := strip.NRGBAAt(0, 0); got != (color.NRGBA{0, 0, 0, 255}) {
			t.Fatalf("strip(0,0) = %v, want black", got)
		}
		if got := strip.NRGBAAt(n-1, 0); got != (color.NRGBA{255, 0, 0, 255}) {
			t.Fatalf("strip(N-1,0) = %v, want pure red", got)
		}
		if got := strip.NRGBAAt(0, n-1); got != (color.NRGBA{0, 255, 0, 255}) {
			t.Fatalf("strip(0,N-1) = %v, want pure green", got)
		}
		if got := strip.NRGBAAt((n-1)*n, 0); got != (color.NRGBA{0, 0, 255, 255}) {
			t.Fatalf("strip((N-1)*N,0) = %v, want pure blue", got)
		}
		if got := strip.NRGBAAt(n*n-1, n-1); got != (color.NRGBA{255, 255, 255, 255}) {
			t.Fatalf("strip(N*N-1,N-1) = %v, want white", got)
		}
	}

	// Hald-CLUT level 4 -> 64x64, level 8 -> 512x512.
	for _, tc := range []struct {
		level int
		side  int
	}{{4, 64}, {8, 512}} {
		opts := DefaultColorGradeOptions()
		opts.Preset = LUTPresetNeutral
		hald, err := GenerateHaldImage(opts, tc.level)
		if err != nil {
			t.Fatalf("GenerateHaldImage(level=%d): %v", tc.level, err)
		}
		if hald.Bounds().Dx() != tc.side || hald.Bounds().Dy() != tc.side {
			t.Fatalf("level=%d hald dims = %dx%d, want %dx%d", tc.level, hald.Bounds().Dx(), hald.Bounds().Dy(), tc.side, tc.side)
		}
		if got := hald.NRGBAAt(0, 0); got != (color.NRGBA{0, 0, 0, 255}) {
			t.Fatalf("hald(0,0) = %v, want black", got)
		}
		if got := hald.NRGBAAt(tc.side-1, tc.side-1); got != (color.NRGBA{255, 255, 255, 255}) {
			t.Fatalf("hald(end,end) = %v, want white", got)
		}
	}
}

func TestColorLUTComposableControlsAndDeterminism(t *testing.T) {
	// Exposure +1 EV brightens mid-gray.
	expOpts := DefaultColorGradeOptions()
	expOpts.Size = 16
	expOpts.Exposure = 1.0
	expLUT, err := GenerateColorLUT(expOpts)
	if err != nil {
		t.Fatalf("exposure lut: %v", err)
	}
	r, g, b := expLUT.Sample(0.5, 0.5, 0.5)
	if r <= 0.6 || g <= 0.6 || b <= 0.6 {
		t.Fatalf("+1 EV mid-gray = (%.3f,%.3f,%.3f), want > 0.6", r, g, b)
	}

	// Saturation 0 yields monochrome.
	satOpts := DefaultColorGradeOptions()
	satOpts.Preset = LUTPresetCyberpunk
	satOpts.Size = 16
	satOpts.Saturation = 0
	satLUT, err := GenerateColorLUT(satOpts)
	if err != nil {
		t.Fatalf("sat=0 lut: %v", err)
	}
	sr, sg, sb := satLUT.Sample(0.8, 0.3, 0.1)
	if math.Abs(sr-sg) > 1e-6 || math.Abs(sg-sb) > 1e-6 {
		t.Fatalf("sat=0 not monochrome: (%.6f,%.6f,%.6f)", sr, sg, sb)
	}

	// Warm temperature pushes R > B on neutral gray.
	tempOpts := DefaultColorGradeOptions()
	tempOpts.Size = 16
	tempOpts.Temperature = 0.6
	tempLUT, err := GenerateColorLUT(tempOpts)
	if err != nil {
		t.Fatalf("temp lut: %v", err)
	}
	tr, _, tb := tempLUT.Sample(0.5, 0.5, 0.5)
	if tr <= tb {
		t.Fatalf("warm temperature expected R > B, got R=%.3f B=%.3f", tr, tb)
	}

	// Lift raises black while keeping white pinned at 1.
	liftOpts := DefaultColorGradeOptions()
	liftOpts.Size = 16
	liftOpts.Lift = [3]float64{0.1, 0.05, 0.0}
	liftLUT, err := GenerateColorLUT(liftOpts)
	if err != nil {
		t.Fatalf("lift lut: %v", err)
	}
	lr, lg, lb := liftLUT.Sample(0, 0, 0)
	if math.Abs(lr-0.1) > 1e-6 || math.Abs(lg-0.05) > 1e-6 || lb != 0 {
		t.Fatalf("lift black = (%.4f,%.4f,%.4f), want (0.1,0.05,0)", lr, lg, lb)
	}
	wr, wg, wb := liftLUT.Sample(1, 1, 1)
	if wr != 1 || wg != 1 || wb != 1 {
		t.Fatalf("lift white = (%.4f,%.4f,%.4f), want (1,1,1)", wr, wg, wb)
	}

	// Determinism check across identical builds.
	detOpts := DefaultColorGradeOptions()
	detOpts.Preset = LUTPresetFilmic
	detOpts.Size = 16
	detOpts.Exposure = 0.25
	detOpts.Contrast = 1.15
	detOpts.Temperature = 0.2
	detOpts.Tint = -0.1
	detOpts.Lift = [3]float64{0.02, 0.01, 0.03}
	detOpts.Gamma = [3]float64{1.05, 1.0, 0.95}
	detOpts.Gain = [3]float64{1.05, 1.02, 0.98}

	lutA, err := GenerateColorLUT(detOpts)
	if err != nil {
		t.Fatalf("det lutA: %v", err)
	}
	lutB, err := GenerateColorLUT(detOpts)
	if err != nil {
		t.Fatalf("det lutB: %v", err)
	}
	if !bytes.Equal(lutA.EncodeCube(), lutB.EncodeCube()) {
		t.Fatal("non-deterministic .cube output")
	}
	if !bytes.Equal(lutA.StripImage().Pix, lutB.StripImage().Pix) {
		t.Fatal("non-deterministic strip PNG pixels")
	}
	haldA, err := GenerateHaldImage(detOpts, 4)
	if err != nil {
		t.Fatalf("det haldA: %v", err)
	}
	haldB, err := GenerateHaldImage(detOpts, 4)
	if err != nil {
		t.Fatalf("det haldB: %v", err)
	}
	if !bytes.Equal(haldA.Pix, haldB.Pix) {
		t.Fatal("non-deterministic hald PNG pixels")
	}
}

func TestColorLUTValidationErrors(t *testing.T) {
	if _, err := ParseColorLUTPreset("unknown"); err == nil {
		t.Fatal("expected error for unknown preset")
	}
	if _, err := ParseColorLUTFormat("tiff"); err == nil {
		t.Fatal("expected error for unknown format")
	}
	opts := DefaultColorGradeOptions()
	opts.Size = 1
	if _, err := GenerateColorLUT(opts); err == nil {
		t.Fatal("expected error for lut size < 2")
	}
	opts = DefaultColorGradeOptions()
	opts.Gamma = [3]float64{0, 1, 1}
	if _, err := GenerateColorLUT(opts); err == nil {
		t.Fatal("expected error for gamma <= 0")
	}
	opts = DefaultColorGradeOptions()
	opts.Temperature = 2.0
	if _, err := GenerateColorLUT(opts); err == nil {
		t.Fatal("expected error for temperature out of [-1,1]")
	}
	if _, err := GenerateHaldImage(DefaultColorGradeOptions(), 1); err == nil {
		t.Fatal("expected error for hald level < 2")
	}
}

func absDiffU8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
