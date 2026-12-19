package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tcmxMakeTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x*37 + y*19 + 25) % 256)
			g := uint8((x*13 + y*53 + 80) % 256)
			b := uint8((x*61 + y*29 + 140) % 256)
			a := uint8((x*17 + y*43 + 90) % 256)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestTexChannelMixIdentityAndAlpha(t *testing.T) {
	src := tcmxMakeTestImage(12, 10)
	out, rep, err := TexChannelMix(src, DefaultTexChannelMixOptions())
	if err != nil {
		t.Fatalf("TexChannelMix identity: %v", err)
	}
	if rep.Width != 12 || rep.Height != 10 || rep.Preset != TexChannelMixPresetCustom || rep.Mix != 1.0 || rep.Linear {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !bytes.Equal(src.Pix, out.Pix) {
		t.Fatalf("identity matrix altered pixels")
	}
	for i := range 3 {
		if math.Abs(rep.MeanRGBBefore[i]-rep.MeanRGBAfter[i]) > 1e-9 {
			t.Fatalf("MeanRGB[%d] before=%v after=%v, want equal", i, rep.MeanRGBBefore[i], rep.MeanRGBAfter[i])
		}
	}
}

func TestTexChannelMixPresets(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 110, B: 50, A: 185})
		}
	}

	// swap-rb swaps exact R and B channels while preserving G and A.
	opts := DefaultTexChannelMixOptions()
	opts.Preset = TexChannelMixPresetSwapRB
	swapped, rep, err := TexChannelMix(src, opts)
	if err != nil {
		t.Fatalf("swap-rb: %v", err)
	}
	if rep.Preset != TexChannelMixPresetSwapRB {
		t.Fatalf("preset = %q, want %q", rep.Preset, TexChannelMixPresetSwapRB)
	}
	p := swapped.NRGBAAt(0, 0)
	if p.R != 50 || p.G != 110 || p.B != 200 || p.A != 185 {
		t.Fatalf("swap-rb pixel = %+v, want {R:50 G:110 B:200 A:185}", p)
	}

	// nightvision boosts Green strongly over R and B.
	nvOpts := DefaultTexChannelMixOptions()
	nvOpts.Preset = TexChannelMixPresetNightvision
	nv, nvRep, err := TexChannelMix(src, nvOpts)
	if err != nil {
		t.Fatalf("nightvision: %v", err)
	}
	nvP := nv.NRGBAAt(0, 0)
	if nvP.A != 185 {
		t.Fatalf("nightvision alpha = %d, want 185", nvP.A)
	}
	if nvRep.MeanRGBAfter[1] <= nvRep.MeanRGBAfter[0]*2 || nvRep.MeanRGBAfter[1] <= nvRep.MeanRGBAfter[2]*2 {
		t.Fatalf("nightvision did not boost green strongly over R/B: %+v", nvRep.MeanRGBAfter)
	}

	// All 8 non-custom presets run cleanly and preserve alpha.
	presets := []string{
		TexChannelMixPresetSepia,
		TexChannelMixPresetNightvision,
		TexChannelMixPresetInfrared,
		TexChannelMixPresetCrossProcess,
		TexChannelMixPresetSwapRB,
		TexChannelMixPresetCyberTeal,
		TexChannelMixPresetWarmAmber,
		TexChannelMixPresetBleached,
	}
	for _, name := range presets {
		pOpts, err := TexChannelMixPresetOptions(name)
		if err != nil {
			t.Fatalf("TexChannelMixPresetOptions(%q): %v", name, err)
		}
		out, r, err := TexChannelMix(src, pOpts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", name, err)
		}
		if r.Preset != name {
			t.Fatalf("preset %q report preset = %q", name, r.Preset)
		}
		if out.NRGBAAt(3, 3).A != 185 {
			t.Fatalf("preset %q altered alpha: got %d, want 185", name, out.NRGBAAt(3, 3).A)
		}
	}
}

func TestTexChannelMixCustomRotationNormalizeMixLinear(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 40, A: 123})
		}
	}

	// Cyclic rotation RGB -> GBR.
	rotOpts := DefaultTexChannelMixOptions()
	rotOpts.Red = [3]float64{0, 1, 0}
	rotOpts.Green = [3]float64{0, 0, 1}
	rotOpts.Blue = [3]float64{1, 0, 0}
	rotImg, _, err := TexChannelMix(src, rotOpts)
	if err != nil {
		t.Fatalf("cyclic rotation: %v", err)
	}
	rp := rotImg.NRGBAAt(0, 0)
	if rp.R != 100 || rp.G != 40 || rp.B != 200 || rp.A != 123 {
		t.Fatalf("cyclic rotation pixel = %+v, want {R:100 G:40 B:200 A:123}", rp)
	}

	// NormalizeRows normalizes [2,2,0] -> [0.5,0.5,0] and leaves zero-sum rows alone.
	normOpts := DefaultTexChannelMixOptions()
	normOpts.Red = [3]float64{2, 2, 0}    // -> [0.5, 0.5, 0] => 0.5*200 + 0.5*100 = 150
	normOpts.Green = [3]float64{1, -1, 0} // sum == 0, left unchanged => (200-100) = 100
	normOpts.Blue = [3]float64{0, 0, 3}   // -> [0, 0, 1] => 40
	normOpts.NormalizeRows = true
	normImg, _, err := TexChannelMix(src, normOpts)
	if err != nil {
		t.Fatalf("normalize rows: %v", err)
	}
	np := normImg.NRGBAAt(0, 0)
	if np.R != 150 || np.G != 100 || np.B != 40 || np.A != 123 {
		t.Fatalf("normalize rows pixel = %+v, want {R:150 G:100 B:40 A:123}", np)
	}

	// Mix=0.5 blends halfway between original (200,100,40) and rotated (100,40,200) -> (150,70,120).
	mixOpts := rotOpts
	mixOpts.Mix = 0.5
	mixImg, mixRep, err := TexChannelMix(src, mixOpts)
	if err != nil {
		t.Fatalf("mix=0.5: %v", err)
	}
	if mixRep.Mix != 0.5 {
		t.Fatalf("mix report Mix = %v, want 0.5", mixRep.Mix)
	}
	mp := mixImg.NRGBAAt(0, 0)
	if mp.R != 150 || mp.G != 70 || mp.B != 120 || mp.A != 123 {
		t.Fatalf("mix=0.5 pixel = %+v, want {R:150 G:70 B:120 A:123}", mp)
	}

	// Linear=true differs from sRGB for non-trivial blends and preserves identity on identity matrix.
	linOpts := DefaultTexChannelMixOptions()
	linOpts.Red = [3]float64{0.5, 0.5, 0}
	linOpts.Linear = true
	linImg, linRep, err := TexChannelMix(src, linOpts)
	if err != nil {
		t.Fatalf("linear: %v", err)
	}
	if !linRep.Linear {
		t.Fatalf("linear report Linear = false, want true")
	}
	srgbOpts := linOpts
	srgbOpts.Linear = false
	srgbImg, _, err := TexChannelMix(src, srgbOpts)
	if err != nil {
		t.Fatalf("srgb: %v", err)
	}
	if linImg.NRGBAAt(0, 0).R == srgbImg.NRGBAAt(0, 0).R {
		t.Fatalf("expected linear-light average to differ from sRGB average (both R=%d)", linImg.NRGBAAt(0, 0).R)
	}
	if linImg.NRGBAAt(0, 0).A != 123 {
		t.Fatalf("linear alpha = %d, want 123", linImg.NRGBAAt(0, 0).A)
	}

	// Linear identity round-trips identically.
	linID := DefaultTexChannelMixOptions()
	linID.Linear = true
	linIDImg, _, err := TexChannelMix(src, linID)
	if err != nil {
		t.Fatalf("linear identity: %v", err)
	}
	if !bytes.Equal(src.Pix, linIDImg.Pix) {
		t.Fatalf("linear identity altered pixels")
	}
}

func TestTexChannelMixDeterminismAndFileRoundTrip(t *testing.T) {
	src := tcmxMakeTestImage(16, 16)
	opts, err := TexChannelMixPresetOptions(TexChannelMixPresetCyberTeal)
	if err != nil {
		t.Fatalf("preset options: %v", err)
	}
	opts.Mix = 0.8
	opts.Linear = true

	out1, rep1, err := TexChannelMix(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := TexChannelMix(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("TexChannelMix is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	fRep, err := TexChannelMixFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexChannelMixFile: %v", err)
	}
	if fRep.Input != inPath || fRep.Output != outPath || fRep.Width != 16 || fRep.Height != 16 {
		t.Fatalf("unexpected file report: %+v", fRep)
	}
	if fRep.MeanRGBAfter != rep1.MeanRGBAfter {
		t.Fatalf("file report MeanRGBAfter %+v != memory %+v", fRep.MeanRGBAfter, rep1.MeanRGBAfter)
	}
}

func TestTexChannelMixErrors(t *testing.T) {
	src := tcmxMakeTestImage(4, 4)

	if _, _, err := TexChannelMix(nil, DefaultTexChannelMixOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexChannelMix(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexChannelMixOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexChannelMixOptions{
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Preset = "unknown"; return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Red[0] = math.NaN(); return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Green[1] = math.Inf(1); return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Blue[2] = math.Inf(-1); return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Offset[0] = 1.5; return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Offset[2] = -1.1; return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Mix = -0.01; return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Mix = 1.01; return o }(),
		func() TexChannelMixOptions { o := DefaultTexChannelMixOptions(); o.Mix = math.NaN(); return o }(),
	}
	for i, o := range badOpts {
		if _, _, err := TexChannelMix(src, o); err == nil {
			t.Fatalf("case %d: expected error for invalid options %+v", i, o)
		}
	}

	dir := t.TempDir()
	if _, err := TexChannelMixFile("", filepath.Join(dir, "out.png"), DefaultTexChannelMixOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexChannelMixFile(filepath.Join(dir, "in.png"), "", DefaultTexChannelMixOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexChannelMixFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.bmp"), DefaultTexChannelMixOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}
