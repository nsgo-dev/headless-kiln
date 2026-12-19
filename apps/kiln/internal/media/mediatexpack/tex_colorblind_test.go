package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tcbdRGBDist(a, b color.NRGBA) float64 {
	dr := float64(a.R) - float64(b.R)
	dg := float64(a.G) - float64(b.G)
	db := float64(a.B) - float64(b.B)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func tcbdTestSwatch() *image.NRGBA {
	// 4x2 swatch: Red, Green, Blue, Gray on row 0; Cyan, Magenta, Yellow, Semi-transparent Red on row 1.
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	img.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	img.SetNRGBA(3, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{R: 0, G: 255, B: 255, A: 200})
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 0, B: 255, A: 128})
	img.SetNRGBA(2, 1, color.NRGBA{R: 255, G: 255, B: 0, A: 64})
	img.SetNRGBA(3, 1, color.NRGBA{R: 255, G: 0, B: 0, A: 0})
	return img
}

func TestTexColorBlindSeverityZeroIdentity(t *testing.T) {
	src := tcbdTestSwatch()
	for _, mode := range []string{TexColorBlindModeSimulate, TexColorBlindModeDaltonize} {
		opts := DefaultTexColorBlindOptions()
		opts.Mode = mode
		opts.Severity = 0

		out, rep, err := TexColorBlind(src, opts)
		if err != nil {
			t.Fatalf("mode=%s severity=0: %v", mode, err)
		}
		if rep.MaxRGBDelta != 0 || rep.MeanRGBDelta != 0 || rep.Severity != 0 {
			t.Fatalf("mode=%s expected zero delta, got %+v", mode, rep)
		}
		if !bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("mode=%s severity=0 modified pixels", mode)
		}
	}
}

func TestTexColorBlindDeuteranopiaAndNeutralGray(t *testing.T) {
	src := tcbdTestSwatch()
	// Zero-value options should default to deuteranopia / simulate / severity=1.0.
	out, rep, err := TexColorBlind(src, TexColorBlindOptions{})
	if err != nil {
		t.Fatalf("TexColorBlind default: %v", err)
	}
	if rep.Type != TexColorBlindTypeDeuteranopia || rep.Mode != TexColorBlindModeSimulate || rep.Severity != 1.0 {
		t.Fatalf("unexpected default report: %+v", rep)
	}
	if rep.MeanRGBDelta <= 0 || rep.MaxRGBDelta <= 0 || rep.MaxRGBDelta > 1 {
		t.Fatalf("unexpected delta metrics: %+v", rep)
	}

	origRed := src.NRGBAAt(0, 0)
	origGreen := src.NRGBAAt(1, 0)
	simRed := out.NRGBAAt(0, 0)
	simGreen := out.NRGBAAt(1, 0)

	distBefore := tcbdRGBDist(origRed, origGreen)
	distAfter := tcbdRGBDist(simRed, simGreen)
	if distAfter >= distBefore*0.5 {
		t.Fatalf("expected red/green collapse under deuteranopia: before=%.2f after=%.2f (red=%+v green=%+v)",
			distBefore, distAfter, simRed, simGreen)
	}

	gray := out.NRGBAAt(3, 0)
	if math.Abs(float64(gray.R)-128) > 1 || math.Abs(float64(gray.G)-128) > 1 || math.Abs(float64(gray.B)-128) > 1 {
		t.Fatalf("expected neutral gray preserved, got %+v", gray)
	}
	if math.Abs(float64(gray.R)-float64(gray.G)) > 1 || math.Abs(float64(gray.G)-float64(gray.B)) > 1 {
		t.Fatalf("expected gray R≈G≈B, got %+v", gray)
	}
}

func TestTexColorBlindAchromatopsiaMonochrome(t *testing.T) {
	src := tcbdTestSwatch()
	opts := DefaultTexColorBlindOptions()
	opts.Type = TexColorBlindTypeAchromatopsia
	out, rep, err := TexColorBlind(src, opts)
	if err != nil {
		t.Fatalf("achromatopsia: %v", err)
	}
	if rep.Type != TexColorBlindTypeAchromatopsia {
		t.Fatalf("unexpected type: %+v", rep)
	}
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			c := out.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B {
				t.Fatalf("pixel (%d,%d) not monochrome: %+v", x, y, c)
			}
		}
	}
}

func TestTexColorBlindAllTypesAndDaltonize(t *testing.T) {
	src := tcbdTestSwatch()
	types := []string{
		TexColorBlindTypeProtanopia,
		TexColorBlindTypeDeuteranopia,
		TexColorBlindTypeTritanopia,
		TexColorBlindTypeAchromatopsia,
	}

	for _, cvdType := range types {
		simOpts := DefaultTexColorBlindOptions()
		simOpts.Type = cvdType
		simOpts.Mode = TexColorBlindModeSimulate
		simImg, simRep, err := TexColorBlind(src, simOpts)
		if err != nil {
			t.Fatalf("simulate %s: %v", cvdType, err)
		}

		dalOpts := DefaultTexColorBlindOptions()
		dalOpts.Type = cvdType
		dalOpts.Mode = TexColorBlindModeDaltonize
		dalImg, dalRep, err := TexColorBlind(src, dalOpts)
		if err != nil {
			t.Fatalf("daltonize %s: %v", cvdType, err)
		}

		if bytes.Equal(simImg.Pix, dalImg.Pix) {
			t.Fatalf("%s: daltonize output matched simulate output", cvdType)
		}
		if dalRep.Mode != TexColorBlindModeDaltonize || simRep.Mode != TexColorBlindModeSimulate {
			t.Fatalf("%s: unexpected modes sim=%q dal=%q", cvdType, simRep.Mode, dalRep.Mode)
		}

		// Neutral gray must remain neutral in both simulate and daltonize.
		for _, img := range []*image.NRGBA{simImg, dalImg} {
			g := img.NRGBAAt(3, 0)
			if math.Abs(float64(g.R)-128) > 1 || math.Abs(float64(g.G)-128) > 1 || math.Abs(float64(g.B)-128) > 1 {
				t.Fatalf("%s: neutral gray drifted to %+v", cvdType, g)
			}
		}

		// Alpha must be preserved verbatim for every pixel.
		for y := range src.Bounds().Dy() {
			for x := range src.Bounds().Dx() {
				wantA := src.NRGBAAt(x, y).A
				if gotA := simImg.NRGBAAt(x, y).A; gotA != wantA {
					t.Fatalf("%s simulate alpha mismatch at (%d,%d): got %d want %d", cvdType, x, y, gotA, wantA)
				}
				if gotA := dalImg.NRGBAAt(x, y).A; gotA != wantA {
					t.Fatalf("%s daltonize alpha mismatch at (%d,%d): got %d want %d", cvdType, x, y, gotA, wantA)
				}
			}
		}
	}

	// Verify daltonized red vs green under deuteranopia maintains strong separation
	// both directly and when viewed through a deuteranopia simulation.
	dalOpts := DefaultTexColorBlindOptions()
	dalOpts.Type = TexColorBlindTypeDeuteranopia
	dalOpts.Mode = TexColorBlindModeDaltonize
	dalImg, _, err := TexColorBlind(src, dalOpts)
	if err != nil {
		t.Fatalf("daltonize deuteranopia: %v", err)
	}
	simOpts := DefaultTexColorBlindOptions()
	simOpts.Type = TexColorBlindTypeDeuteranopia
	simOpts.Mode = TexColorBlindModeSimulate
	simOrig, _, err := TexColorBlind(src, simOpts)
	if err != nil {
		t.Fatalf("simulate orig: %v", err)
	}
	simDal, _, err := TexColorBlind(dalImg, simOpts)
	if err != nil {
		t.Fatalf("simulate daltonized: %v", err)
	}

	origSimBlueGap := math.Abs(float64(simOrig.NRGBAAt(0, 0).B) - float64(simOrig.NRGBAAt(1, 0).B))
	dalSimBlueGap := math.Abs(float64(simDal.NRGBAAt(0, 0).B) - float64(simDal.NRGBAAt(1, 0).B))
	if dalSimBlueGap <= origSimBlueGap {
		t.Fatalf("expected daltonize to increase blue-channel separation under deuteranopia: origGap=%.1f dalGap=%.1f",
			origSimBlueGap, dalSimBlueGap)
	}
	if dist := tcbdRGBDist(dalImg.NRGBAAt(0, 0), dalImg.NRGBAAt(1, 0)); dist < 200 {
		t.Fatalf("expected strong direct red-vs-green separation after daltonize, got %.2f", dist)
	}
}

func TestTexColorBlindDeterminismAndFileRoundTrip(t *testing.T) {
	src := tcbdTestSwatch()
	opts := DefaultTexColorBlindOptions()
	opts.Type = TexColorBlindTypeProtanopia
	opts.Mode = TexColorBlindModeSimulate
	opts.Severity = 0.75

	out1, rep1, err := TexColorBlind(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	out2, rep2, err := TexColorBlind(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("non-deterministic output: rep1=%+v rep2=%+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "hud.png")
	outPath := filepath.Join(dir, "nested", "hud_protan.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	fileRep, err := TexColorBlindFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexColorBlindFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath ||
		fileRep.Width != 4 || fileRep.Height != 2 ||
		fileRep.MeanRGBDelta != rep1.MeanRGBDelta || fileRep.MaxRGBDelta != rep1.MaxRGBDelta {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !bytes.Equal(InternalToNRGBA(decoded).Pix, out1.Pix) {
		t.Fatalf("file round-trip pixel mismatch")
	}
}

func TestTexColorBlindErrors(t *testing.T) {
	src := tcbdTestSwatch()

	if _, _, err := TexColorBlind(nil, DefaultTexColorBlindOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexColorBlind(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexColorBlindOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexColorBlindOptions{
		{Type: "invalid"},
		{Mode: "invalid"},
		{Severity: -0.1, SeveritySet: true},
		{Severity: 1.1, SeveritySet: true},
		{Severity: math.NaN(), SeveritySet: true},
		{Severity: math.Inf(1), SeveritySet: true},
	}
	for _, opts := range badOpts {
		if _, _, err := TexColorBlind(src, opts); err == nil {
			t.Fatalf("expected error for opts %+v", opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := TexColorBlindFile("", filepath.Join(dir, "out.png"), DefaultTexColorBlindOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexColorBlindFile(inPath, "", DefaultTexColorBlindOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexColorBlindFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexColorBlindOptions()); err == nil {
		t.Fatalf("expected error for non-png extension")
	}
}
