package mediatrimsheet

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexWorleyModesAndMetrics(t *testing.T) {
	modes := []string{
		TexWorleyModeF1,
		TexWorleyModeF2,
		TexWorleyModeF2F1,
		TexWorleyModeEdge,
		TexWorleyModeSmoothF1,
		TexWorleyModeCellColor,
	}
	metrics := []string{
		TexWorleyMetricEuclidean,
		TexWorleyMetricManhattan,
		TexWorleyMetricChebyshev,
	}

	for _, mode := range modes {
		for _, metric := range metrics {
			opts := DefaultTexWorleyOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Mode = mode
			opts.Metric = metric
			opts.Cells = 4
			opts.Seed = 42

			img, rep, err := TexWorley(opts)
			if err != nil {
				t.Fatalf("mode=%s metric=%s: unexpected error: %v", mode, metric, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("mode=%s metric=%s: unexpected bounds %v", mode, metric, img.Bounds())
			}
			if rep.Mode != mode || rep.Metric != metric || rep.Cells != 4 || rep.Seed != 42 {
				t.Fatalf("mode=%s metric=%s: unexpected report %+v", mode, metric, rep)
			}
			if rep.MaxLuma <= rep.MinLuma {
				t.Fatalf("mode=%s metric=%s: expected non-trivial output (maxLuma > minLuma), got min=%.6f max=%.6f",
					mode, metric, rep.MinLuma, rep.MaxLuma)
			}
			if mode != TexWorleyModeCellColor && rep.SeamError > 0.12 {
				t.Fatalf("mode=%s metric=%s: expected low SeamError, got %.6f", mode, metric, rep.SeamError)
			}

			// Verify every pixel is fully opaque.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("mode=%s metric=%s: expected opaque alpha=255, got %d", mode, metric, img.Pix[i])
				}
			}
		}
	}
}

func TestTexWorleyZeroJitterSymmetry(t *testing.T) {
	opts := DefaultTexWorleyOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexWorleyModeF1
	opts.Cells = 4
	opts.Jitter = 0.0

	img, rep, err := TexWorley(opts)
	if err != nil {
		t.Fatalf("TexWorley jitter=0: %v", err)
	}
	if rep.MaxLuma <= rep.MinLuma {
		t.Fatalf("expected non-trivial regular grid, got %+v", rep)
	}

	// Regular 4x4 grid of 16x16 tiles should be horizontally and vertically mirror-symmetric,
	// and periodic every 16 pixels.
	for y := range 64 {
		for x := range 64 {
			o := y*img.Stride + x*4
			oMirrorX := y*img.Stride + (63-x)*4
			oMirrorY := (63-y)*img.Stride + x*4
			oTile := ((y+16)%64)*img.Stride + ((x+16)%64)*4
			if img.Pix[o] != img.Pix[oMirrorX] {
				t.Fatalf("expected horizontal symmetry at (%d,%d): %d vs %d", x, y, img.Pix[o], img.Pix[oMirrorX])
			}
			if img.Pix[o] != img.Pix[oMirrorY] {
				t.Fatalf("expected vertical symmetry at (%d,%d): %d vs %d", x, y, img.Pix[o], img.Pix[oMirrorY])
			}
			if img.Pix[o] != img.Pix[oTile] {
				t.Fatalf("expected 16px tile periodicity at (%d,%d): %d vs %d", x, y, img.Pix[o], img.Pix[oTile])
			}
		}
	}
}

func TestTexWorleyInvertFlipsLuma(t *testing.T) {
	baseOpts := DefaultTexWorleyOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Mode = TexWorleyModeF2F1
	baseOpts.Cells = 6
	baseOpts.Seed = 9

	imgA, repA, err := TexWorley(baseOpts)
	if err != nil {
		t.Fatalf("TexWorley normal: %v", err)
	}

	invOpts := baseOpts
	invOpts.Invert = true
	imgB, repB, err := TexWorley(invOpts)
	if err != nil {
		t.Fatalf("TexWorley inverted: %v", err)
	}

	if math.Abs((repA.MeanLuma+repB.MeanLuma)-1.0) > 0.01 {
		t.Fatalf("expected inverted mean luma to complement base: base=%.6f inv=%.6f", repA.MeanLuma, repB.MeanLuma)
	}
	for y := range 64 {
		for x := range 64 {
			o := y*imgA.Stride + x*4
			sum := int(imgA.Pix[o]) + int(imgB.Pix[o])
			if sum < 254 || sum > 256 {
				t.Fatalf("pixel (%d,%d): expected A+B≈255, got %d+%d=%d", x, y, imgA.Pix[o], imgB.Pix[o], sum)
			}
		}
	}
}

func TestTexWorleyOctavesAddDetail(t *testing.T) {
	opts1 := DefaultTexWorleyOptions()
	opts1.Width = 128
	opts1.Height = 128
	opts1.Mode = TexWorleyModeF1
	opts1.Cells = 4
	opts1.Octaves = 1
	opts1.Seed = 7

	img1, rep1, err := TexWorley(opts1)
	if err != nil {
		t.Fatalf("octaves=1: %v", err)
	}

	opts3 := opts1
	opts3.Octaves = 3
	img3, rep3, err := TexWorley(opts3)
	if err != nil {
		t.Fatalf("octaves=3: %v", err)
	}

	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected octaves=3 to differ from octaves=1")
	}
	if rep3.SeamError > 0.12 {
		t.Fatalf("expected low SeamError for octaves=3, got %.6f", rep3.SeamError)
	}

	// Measure high-frequency local gradient energy: 3 octaves should have more local variation than 1 octave.
	grad := func(pix []byte, stride, w, h int) float64 {
		sum := 0.0
		for y := range h {
			row := y * stride
			for x := range w - 1 {
				sum += math.Abs(float64(pix[row+x*4]) - float64(pix[row+(x+1)*4]))
			}
		}
		return sum / float64(h*(w-1))
	}
	g1 := grad(img1.Pix, img1.Stride, 128, 128)
	g3 := grad(img3.Pix, img3.Stride, 128, 128)
	if g3 <= g1 {
		t.Fatalf("expected octaves=3 gradient energy (%.4f) > octaves=1 (%.4f) (rep1=%+v rep3=%+v)", g3, g1, rep1, rep3)
	}
}

func TestTexWorleyDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexWorleyOptions()
	opts.Width = 64
	opts.Height = 48
	opts.Mode = TexWorleyModeEdge
	opts.Metric = TexWorleyMetricEuclidean
	opts.Cells = 5
	opts.Seed = 1234

	img1, rep1, err := TexWorley(opts)
	if err != nil {
		t.Fatalf("first TexWorley: %v", err)
	}
	img2, rep2, err := TexWorley(opts)
	if err != nil {
		t.Fatalf("second TexWorley: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected deterministic identical pixel buffers")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	outPath := filepath.Join(t.TempDir(), "sub", "worley.png")
	fileRep, err := TexWorleyFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexWorleyFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("expected Output=%q, got %q", outPath, fileRep.Output)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 48 {
		t.Fatalf("unexpected decoded bounds: %v", decoded.Bounds())
	}
}

func TestTexWorleyInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexWorleyOptions)
	}{
		{"width too small", func(o *TexWorleyOptions) { o.Width = 8 }},
		{"width too large", func(o *TexWorleyOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexWorleyOptions) { o.Height = 0 }},
		{"height too large", func(o *TexWorleyOptions) { o.Height = 5000 }},
		{"cells too small", func(o *TexWorleyOptions) { o.Cells = 0 }},
		{"cells too large", func(o *TexWorleyOptions) { o.Cells = 256 }},
		{"octaves too small", func(o *TexWorleyOptions) { o.Octaves = 0 }},
		{"octaves too large", func(o *TexWorleyOptions) { o.Octaves = 7 }},
		{"jitter negative", func(o *TexWorleyOptions) { o.Jitter = -0.1 }},
		{"jitter > 1", func(o *TexWorleyOptions) { o.Jitter = 1.1 }},
		{"jitter NaN", func(o *TexWorleyOptions) { o.Jitter = math.NaN() }},
		{"smoothness negative", func(o *TexWorleyOptions) { o.Smoothness = -0.05 }},
		{"smoothness > 1", func(o *TexWorleyOptions) { o.Smoothness = 1.5 }},
		{"smoothness Inf", func(o *TexWorleyOptions) { o.Smoothness = math.Inf(1) }},
		{"unknown mode", func(o *TexWorleyOptions) { o.Mode = "voronoi-bad" }},
		{"unknown metric", func(o *TexWorleyOptions) { o.Metric = "minkowski" }},
	}

	for _, tc := range cases {
		opts := DefaultTexWorleyOptions()
		tc.mutate(&opts)
		if _, _, err := TexWorley(opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := TexWorleyFile("", DefaultTexWorleyOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}
