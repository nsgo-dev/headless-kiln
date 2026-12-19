package mediatexfoam

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexFlipbookAllEffects(t *testing.T) {
	effects := []struct {
		name    string
		looping bool
	}{
		{TexFlipbookEffectExplosion, false},
		{TexFlipbookEffectSmoke, false},
		{TexFlipbookEffectSpark, false},
		{TexFlipbookEffectShockwave, false},
		{TexFlipbookEffectPortal, true},
		{TexFlipbookEffectFlame, true},
	}

	for _, tc := range effects {
		t.Run(tc.name, func(t *testing.T) {
			opts := TexFlipbookOptions{
				Effect:   tc.name,
				Cols:     4,
				Rows:     3,
				CellSize: 32,
				Seed:     7,
			}
			img, rep, err := TexFlipbook(opts)
			if err != nil {
				t.Fatalf("TexFlipbook(%s) failed: %v", tc.name, err)
			}

			wantW := opts.Cols * opts.CellSize
			wantH := opts.Rows * opts.CellSize
			if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
				t.Fatalf("bounds = %v, want %dx%d", img.Bounds(), wantW, wantH)
			}
			if rep.Effect != tc.name || rep.Cols != opts.Cols || rep.Rows != opts.Rows ||
				rep.FrameCount != opts.Cols*opts.Rows || rep.CellSize != opts.CellSize ||
				rep.Width != wantW || rep.Height != wantH || rep.Seed != opts.Seed {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.Looping != tc.looping {
				t.Fatalf("Looping = %v, want %v", rep.Looping, tc.looping)
			}
			if rep.NonEmptyFrames <= 0 {
				t.Fatalf("expected NonEmptyFrames > 0, got %d", rep.NonEmptyFrames)
			}

			// Verify every cell border pixel has alpha == 0.
			for row := range opts.Rows {
				for col := range opts.Cols {
					ox := col * opts.CellSize
					oy := row * opts.CellSize
					for i := range opts.CellSize {
						borders := [][2]int{
							{ox + i, oy},
							{ox + i, oy + opts.CellSize - 1},
							{ox, oy + i},
							{ox + opts.CellSize - 1, oy + i},
						}
						for _, pt := range borders {
							a := img.NRGBAAt(pt[0], pt[1]).A
							if a != 0 {
								t.Fatalf("cell (%d,%d) border pixel (%d,%d) has alpha=%d, want 0", col, row, pt[0], pt[1], a)
							}
						}
					}
				}
			}

			// Verify frames evolve: frame 0 != frame mid != last frame.
			frame0 := tfbkExtractCell(img, 0, opts.Cols, opts.CellSize)
			frameMid := tfbkExtractCell(img, rep.FrameCount/2, opts.Cols, opts.CellSize)
			frameLast := tfbkExtractCell(img, rep.FrameCount-1, opts.Cols, opts.CellSize)
			if bytes.Equal(frame0, frameMid) {
				t.Fatalf("%s: frame 0 and frame mid are identical", tc.name)
			}
			if bytes.Equal(frameMid, frameLast) {
				t.Fatalf("%s: frame mid and last frame are identical", tc.name)
			}
			if bytes.Equal(frame0, frameLast) {
				t.Fatalf("%s: frame 0 and last frame are identical", tc.name)
			}
		})
	}
}

func TestTexFlipbookSeamlessLoopWrap(t *testing.T) {
	palPortal := tfbkEffectPalette(TexFlipbookEffectPortal, false, [3]float64{})
	palFlame := tfbkEffectPalette(TexFlipbookEffectFlame, false, [3]float64{})

	samples := [][2]float64{
		{0.0, 0.0},
		{0.25, -0.35},
		{-0.4, 0.2},
		{0.15, 0.45},
		{-0.1, -0.5},
	}

	for _, pt := range samples {
		nx, ny := pt[0], pt[1]
		rad := math.Hypot(nx, ny)

		c0, a0 := tfbkEvalPortal(nx, ny, rad, 0.0, palPortal, 11)
		c1, a1 := tfbkEvalPortal(nx, ny, rad, 1.0, palPortal, 11)
		if tfbkAbsDiff(a0, a1) > 1e-9 || tfbkAbsDiff(c0[0], c1[0]) > 1e-9 || tfbkAbsDiff(c0[1], c1[1]) > 1e-9 || tfbkAbsDiff(c0[2], c1[2]) > 1e-9 {
			t.Fatalf("portal t=0 vs t=1 mismatch at (%v,%v): (%v,%v) vs (%v,%v)", nx, ny, c0, a0, c1, a1)
		}

		f0, fa0 := tfbkEvalFlame(nx, ny, rad, 0.0, palFlame, 11)
		f1, fa1 := tfbkEvalFlame(nx, ny, rad, 1.0, palFlame, 11)
		if tfbkAbsDiff(fa0, fa1) > 1e-9 || tfbkAbsDiff(f0[0], f1[0]) > 1e-9 || tfbkAbsDiff(f0[1], f1[1]) > 1e-9 || tfbkAbsDiff(f0[2], f1[2]) > 1e-9 {
			t.Fatalf("flame t=0 vs t=1 mismatch at (%v,%v): (%v,%v) vs (%v,%v)", nx, ny, f0, fa0, f1, fa1)
		}
	}
}

func TestTexFlipbookColorTintShiftsHue(t *testing.T) {
	baseOpts := TexFlipbookOptions{
		Effect:   TexFlipbookEffectExplosion,
		Cols:     2,
		Rows:     2,
		CellSize: 32,
		Seed:     3,
	}
	baseImg, _, err := TexFlipbook(baseOpts)
	if err != nil {
		t.Fatalf("base TexFlipbook: %v", err)
	}

	tintedOpts := baseOpts
	tintedOpts.Color = "#00FF44"
	tintedImg, _, err := TexFlipbook(tintedOpts)
	if err != nil {
		t.Fatalf("tinted TexFlipbook: %v", err)
	}

	baseR, baseG, _ := tfbkMeanWeightedRGB(baseImg)
	tintR, tintG, _ := tfbkMeanWeightedRGB(tintedImg)
	if !(baseR > baseG) {
		t.Fatalf("expected default explosion to be warmer (R > G), got R=%.3f G=%.3f", baseR, baseG)
	}
	if !(tintG > tintR) {
		t.Fatalf("expected #00FF44 tinted explosion to shift hue to green (G > R), got R=%.3f G=%.3f", tintR, tintG)
	}
}

func TestTexFlipbookDeterminism(t *testing.T) {
	opts := DefaultTexFlipbookOptions()
	opts.Cols = 2
	opts.Rows = 2
	opts.CellSize = 32
	opts.Seed = 42

	img1, rep1, err := TexFlipbook(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := TexFlipbook(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("report mismatch: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("pixel output is not deterministic for same seed")
	}

	opts.Seed = 99
	img3, _, err := TexFlipbook(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexFlipbookFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "flipbook.png")

	opts := TexFlipbookOptions{
		Effect:   TexFlipbookEffectPortal,
		Cols:     3,
		Rows:     2,
		CellSize: 32,
		Seed:     5,
	}
	rep, err := TexFlipbookFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexFlipbookFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != 96 || rep.Height != 64 || !rep.Looping {
		t.Fatalf("unexpected report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output png: %v", err)
	}
	defer f.Close()

	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("decoded bounds = %v, want 96x64", decoded.Bounds())
	}
}

func TestTexFlipbookInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexFlipbookOptions
	}{
		{"unknown effect", TexFlipbookOptions{Effect: "laser"}},
		{"cols negative", TexFlipbookOptions{Cols: -1}},
		{"cols too large", TexFlipbookOptions{Cols: 17}},
		{"rows negative", TexFlipbookOptions{Rows: -2}},
		{"rows too large", TexFlipbookOptions{Rows: 17}},
		{"cell-size too small", TexFlipbookOptions{CellSize: 8}},
		{"cell-size too large", TexFlipbookOptions{CellSize: 1024}},
		{"invalid color", TexFlipbookOptions{Color: "#GGGGGG"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := TexFlipbook(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexFlipbookFile("", DefaultTexFlipbookOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tfbkExtractCell(img *image.NRGBA, frameIdx, cols, cellSize int) []byte {
	col := frameIdx % cols
	row := frameIdx / cols
	ox := col * cellSize
	oy := row * cellSize
	out := make([]byte, 0, cellSize*cellSize*4)
	for y := range cellSize {
		start := (oy+y)*img.Stride + ox*4
		out = append(out, img.Pix[start:start+cellSize*4]...)
	}
	return out
}

func tfbkMeanWeightedRGB(img *image.NRGBA) (r, g, b float64) {
	var sumR, sumG, sumB, sumA float64
	for i := 0; i < len(img.Pix); i += 4 {
		a := float64(img.Pix[i+3]) / 255.0
		if a == 0 {
			continue
		}
		sumR += float64(img.Pix[i+0]) * a
		sumG += float64(img.Pix[i+1]) * a
		sumB += float64(img.Pix[i+2]) * a
		sumA += a
	}
	if sumA == 0 {
		return 0, 0, 0
	}
	return sumR / sumA, sumG / sumA, sumB / sumA
}

func tfbkAbsDiff(a, b float64) float64 {
	return math.Abs(a - b)
}
