package mediatexpack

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

func txaoMakePitHeightmap(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2.0, float64(h)/2.0
	for y := range h {
		for x := range w {
			dx := float64(x) - cx
			dy := float64(y) - cy
			d := math.Hypot(dx, dy)
			v := uint8(230)
			if d < 6.0 {
				v = 20
			} else if d < 10.0 {
				t := (d - 6.0) / 4.0
				v = uint8(math.Round(20.0 + t*210.0))
			}
			a := uint8(255)
			if x < 2 && y < 2 {
				a = 90
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	return img
}

func txaoMakePeriodicHeightmap(w, h, shiftX, shiftY int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := float64(txaoMod(y+shiftY, h)) / float64(h)
		for x := range w {
			sx := float64(txaoMod(x+shiftX, w)) / float64(w)
			hv := 0.5 + 0.3*math.Sin(2.0*math.Pi*sx*2.0) + 0.2*math.Cos(2.0*math.Pi*sy*2.0)
			u := txaoToU8(hv)
			img.SetNRGBA(x, y, color.NRGBA{R: u, G: u, B: u, A: 255})
		}
	}
	return img
}

func TestTexAOFlatAndAlphaPreservation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 0
			} else if x < 8 && y < 8 {
				a = 128
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: a})
		}
	}

	out, rep, err := BakeTexAO(src, TexAOOptions{})
	if err != nil {
		t.Fatalf("BakeTexAO flat: %v", err)
	}
	if rep.Width != 32 || rep.Height != 32 || rep.Radius != 12 || rep.Dirs != 16 || !rep.Tileable || rep.Invert {
		t.Fatalf("unexpected default report: %+v", rep)
	}
	if rep.MeanAO != 1.0 || rep.MinAO != 1.0 || rep.MaxAO != 1.0 || rep.SeamMAE != 0.0 {
		t.Fatalf("expected flat AO=1.0 and seamMAE=0, got %+v", rep)
	}

	for y := range 32 {
		for x := range 32 {
			sc := src.NRGBAAt(x, y)
			dc := out.NRGBAAt(x, y)
			if dc.R != 255 || dc.G != 255 || dc.B != 255 || dc.A != sc.A {
				t.Fatalf("pixel (%d,%d): got %+v want white with alpha %d", x, y, dc, sc.A)
			}
		}
	}

	invOpts := DefaultTexAOOptions()
	invOpts.Invert = true
	invOut, invRep, err := BakeTexAO(src, invOpts)
	if err != nil {
		t.Fatalf("BakeTexAO flat invert: %v", err)
	}
	if invRep.MeanAO != 0.0 || invRep.MinAO != 0.0 || invRep.MaxAO != 0.0 {
		t.Fatalf("expected flat inverted cavity=0, got %+v", invRep)
	}
	if c := invOut.NRGBAAt(16, 16); c.R != 0 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("expected black inverted flat pixel, got %+v", c)
	}
}

func TestTexAOPitOcclusionAndCavityInvert(t *testing.T) {
	src := txaoMakePitHeightmap(48, 48)
	opts := DefaultTexAOOptions()
	opts.Radius = 12
	opts.Dirs = 16
	opts.HeightScale = 12.0

	out, rep, err := BakeTexAO(src, opts)
	if err != nil {
		t.Fatalf("BakeTexAO pit: %v", err)
	}

	// Center of pit should be strongly occluded; outer plateau should be near 255.
	center := out.NRGBAAt(24, 24)
	plateau := out.NRGBAAt(2, 2)
	if center.R != center.G || center.G != center.B {
		t.Fatalf("expected grayscale RGBA output, got %+v", center)
	}
	if center.R >= 150 {
		t.Fatalf("expected pit center to be occluded (<150), got %d", center.R)
	}
	if plateau.R < 245 {
		t.Fatalf("expected outer plateau to be unoccluded (>=245), got %d", plateau.R)
	}
	if out.NRGBAAt(0, 0).A != 90 {
		t.Fatalf("expected alpha 90 preserved at (0,0), got %d", out.NRGBAAt(0, 0).A)
	}
	if rep.MinAO >= rep.MeanAO || rep.MeanAO >= rep.MaxAO {
		t.Fatalf("expected MinAO < MeanAO < MaxAO, got %+v", rep)
	}

	// Inverted cavity mask: pit center should be bright white, plateau dark.
	opts.Invert = true
	cav, _, err := BakeTexAO(src, opts)
	if err != nil {
		t.Fatalf("BakeTexAO cavity: %v", err)
	}
	cavCenter := cav.NRGBAAt(24, 24).R
	cavPlateau := cav.NRGBAAt(2, 2).R
	if cavCenter <= 105 || cavPlateau > 10 {
		t.Fatalf("expected bright cavity center and dark plateau, got center=%d plateau=%d", cavCenter, cavPlateau)
	}
}

func TestTexAOParameterEffects(t *testing.T) {
	src := txaoMakePitHeightmap(48, 48)

	// Strength = 0 should produce flat white.
	zeroStr := DefaultTexAOOptions()
	zeroStr.Strength = 0
	_, repZero, err := BakeTexAO(src, zeroStr)
	if err != nil {
		t.Fatalf("strength=0: %v", err)
	}
	if repZero.MeanAO != 1.0 || repZero.MinAO != 1.0 {
		t.Fatalf("expected strength=0 to yield AO=1.0, got %+v", repZero)
	}

	// Higher height-scale increases occlusion (lowers MeanAO).
	lowH := DefaultTexAOOptions()
	lowH.HeightScale = 2.0
	_, repLowH, err := BakeTexAO(src, lowH)
	if err != nil {
		t.Fatalf("low heightScale: %v", err)
	}
	highH := DefaultTexAOOptions()
	highH.HeightScale = 20.0
	_, repHighH, err := BakeTexAO(src, highH)
	if err != nil {
		t.Fatalf("high heightScale: %v", err)
	}
	if repHighH.MeanAO >= repLowH.MeanAO {
		t.Fatalf("expected higher heightScale to reduce MeanAO: low=%v high=%v", repLowH.MeanAO, repHighH.MeanAO)
	}

	// Higher bias suppresses occlusion (raises MeanAO).
	lowBias := DefaultTexAOOptions()
	lowBias.Bias = 0.0
	_, repLowB, err := BakeTexAO(src, lowBias)
	if err != nil {
		t.Fatalf("low bias: %v", err)
	}
	highBias := DefaultTexAOOptions()
	highBias.Bias = 0.6
	_, repHighB, err := BakeTexAO(src, highBias)
	if err != nil {
		t.Fatalf("high bias: %v", err)
	}
	if repHighB.MeanAO <= repLowB.MeanAO {
		t.Fatalf("expected higher bias to raise MeanAO: low=%v high=%v", repLowB.MeanAO, repHighB.MeanAO)
	}

	// Higher gamma (> 1) darkens midtones (lowers MeanAO).
	gamma1 := DefaultTexAOOptions()
	gamma1.Gamma = 1.0
	_, repG1, err := BakeTexAO(src, gamma1)
	if err != nil {
		t.Fatalf("gamma=1: %v", err)
	}
	gamma2 := DefaultTexAOOptions()
	gamma2.Gamma = 2.2
	_, repG2, err := BakeTexAO(src, gamma2)
	if err != nil {
		t.Fatalf("gamma=2.2: %v", err)
	}
	if repG2.MeanAO >= repG1.MeanAO {
		t.Fatalf("expected gamma>1 to darken midtones: g1=%v g2=%v", repG1.MeanAO, repG2.MeanAO)
	}
}

func TestTexAOTileableShiftInvarianceAndSeamMAE(t *testing.T) {
	w, h := 48, 48
	srcA := txaoMakePeriodicHeightmap(w, h, 0, 0)
	srcB := txaoMakePeriodicHeightmap(w, h, w/2, h/2)

	opts := DefaultTexAOOptions()
	opts.Radius = 10
	opts.Dirs = 16
	opts.Tileable = true

	outA, repA, err := BakeTexAO(srcA, opts)
	if err != nil {
		t.Fatalf("BakeTexAO A: %v", err)
	}
	outB, _, err := BakeTexAO(srcB, opts)
	if err != nil {
		t.Fatalf("BakeTexAO B: %v", err)
	}

	if repA.SeamMAE > 0.05 {
		t.Fatalf("expected low SeamMAE for periodic heightmap, got %v", repA.SeamMAE)
	}

	// Toroidal shift invariance: outB(x, y) must equal outA((x+w/2)%w, (y+h/2)%h).
	for y := range h {
		for x := range w {
			a := outA.NRGBAAt(txaoMod(x+w/2, w), txaoMod(y+h/2, h))
			b := outB.NRGBAAt(x, y)
			if a != b {
				t.Fatalf("toroidal shift mismatch at (%d,%d): got %+v want %+v", x, y, b, a)
			}
		}
	}

	// Non-tileable reports SeamMAE == 0.
	opts.Tileable = false
	_, repNonTile, err := BakeTexAO(srcA, opts)
	if err != nil {
		t.Fatalf("BakeTexAO non-tile: %v", err)
	}
	if repNonTile.Tileable || repNonTile.SeamMAE != 0 {
		t.Fatalf("expected Tileable=false and SeamMAE=0, got %+v", repNonTile)
	}
}

func TestTexAODeterminism(t *testing.T) {
	src := txaoMakePeriodicHeightmap(40, 40, 0, 0)
	opts := DefaultTexAOOptions()
	opts.Radius = 8
	opts.Dirs = 12

	out1, rep1, err := BakeTexAO(src, opts)
	if err != nil {
		t.Fatalf("pass 1: %v", err)
	}
	out2, rep2, err := BakeTexAO(src, opts)
	if err != nil {
		t.Fatalf("pass 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected bit-exact deterministic output")
	}
}

func TestTexAOValidationAndFileIO(t *testing.T) {
	if _, _, err := BakeTexAO(nil, DefaultTexAOOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	src := txaoMakePitHeightmap(24, 24)
	badOpts := []TexAOOptions{
		{Radius: 0, RadiusSet: true},
		{Radius: 65, RadiusSet: true},
		{Dirs: 3, DirsSet: true},
		{Dirs: 33, DirsSet: true},
		{HeightScale: 0, HeightScaleSet: true},
		{HeightScale: -1, HeightScaleSet: true},
		{HeightScale: math.NaN(), HeightScaleSet: true},
		{Strength: -0.1, StrengthSet: true},
		{Strength: math.Inf(1), StrengthSet: true},
		{Bias: -0.01, BiasSet: true},
		{Bias: 0.95, BiasSet: true},
		{Gamma: 0, GammaSet: true},
		{Gamma: -1, GammaSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := BakeTexAO(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatalf("create input: %v", err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatalf("encode input: %v", err)
	}
	_ = f.Close()

	if _, err := BakeTexAOFile("", filepath.Join(dir, "ao.png"), DefaultTexAOOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := BakeTexAOFile(inPath, "", DefaultTexAOOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := BakeTexAOFile(inPath, filepath.Join(dir, "ao.bmp"), DefaultTexAOOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}

	for _, ext := range []string{".png", ".jpg"} {
		outPath := filepath.Join(dir, "ao"+ext)
		opts := DefaultTexAOOptions()
		opts.Radius = 8
		opts.Dirs = 12
		rep, err := BakeTexAOFile(inPath, outPath, opts)
		if err != nil {
			t.Fatalf("BakeTexAOFile(%s): %v", ext, err)
		}
		if rep.Input != inPath || rep.Output != outPath || rep.Width != 24 || rep.Height != 24 {
			t.Fatalf("unexpected file report: %+v", rep)
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("output file %s missing: %v", outPath, err)
		}
	}
}
