package mediatexwear

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexVoronoiFeaturesAndMetricsParsing(t *testing.T) {
	features := ListTexVoronoiFeatures()
	if len(features) != 6 {
		t.Fatalf("expected 6 features, got %d: %v", len(features), features)
	}
	for _, name := range features {
		parsed, err := ParseTexVoronoiFeature("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexVoronoiFeature(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexVoronoiFeature(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexVoronoiFeature("worley"); err == nil {
		t.Fatalf("expected error for unknown feature")
	}

	metrics := ListTexVoronoiMetrics()
	if len(metrics) != 4 {
		t.Fatalf("expected 4 metrics, got %d: %v", len(metrics), metrics)
	}
	for _, name := range metrics {
		parsed, err := ParseTexVoronoiMetric(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexVoronoiMetric(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexVoronoiMetric(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexVoronoiMetric("hamming"); err == nil {
		t.Fatalf("expected error for unknown metric")
	}
}

func TestTexVoronoiAllFeaturesAndSeamlessness(t *testing.T) {
	for _, name := range ListTexVoronoiFeatures() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexVoronoiOptions()
			opts.Feature = TexVoronoiFeature(name)
			opts.Width = 128
			opts.Height = 128
			opts.Scale = 6
			opts.Seed = 11

			img, report, err := GenerateTexVoronoi(opts)
			if err != nil {
				t.Fatalf("GenerateTexVoronoi(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image size: %v", img.Bounds())
			}
			if report.Feature != name || report.Metric != string(TexVoronoiEuclidean) || report.Width != 128 || report.Height != 128 || report.Scale != 6 {
				t.Fatalf("unexpected report: %+v", report)
			}
			expectedSeam := 0.5 * (report.HorizSeamMAE + report.VertSeamMAE)
			if math.Abs(report.SeamMAE-expectedSeam) > 1e-12 {
				t.Fatalf("unexpected SeamMAE: got %v, want %v", report.SeamMAE, expectedSeam)
			}

			// Verify strict mathematical 2D toroidal periodicity for both values and wrapped cell IDs.
			for _, scale := range []int{1, 6} {
				for _, u := range []float64{0.003, 0.19, 0.5, 0.81, 0.997} {
					for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
						s0 := tvorEval(opts.Feature, opts.Metric, u, v, scale, opts.Randomness, opts.Smoothness, opts.Exponent, opts.Seed)
						su := tvorEval(opts.Feature, opts.Metric, u+1.0, v, scale, opts.Randomness, opts.Smoothness, opts.Exponent, opts.Seed)
						sv := tvorEval(opts.Feature, opts.Metric, u, v+1.0, scale, opts.Randomness, opts.Smoothness, opts.Exponent, opts.Seed)
						if math.Abs(s0.scalar-su.scalar) > 1e-9 || s0.cellX != su.cellX || s0.cellY != su.cellY ||
							math.Abs(s0.rgb[0]-su.rgb[0]) > 1e-9 || math.Abs(s0.rgb[1]-su.rgb[1]) > 1e-9 || math.Abs(s0.rgb[2]-su.rgb[2]) > 1e-9 {
							t.Fatalf("%s horizontal periodicity mismatch (scale=%d) at (%.3f,%.3f): %+v vs %+v", name, scale, u, v, s0, su)
						}
						if math.Abs(s0.scalar-sv.scalar) > 1e-9 || s0.cellX != sv.cellX || s0.cellY != sv.cellY ||
							math.Abs(s0.rgb[0]-sv.rgb[0]) > 1e-9 || math.Abs(s0.rgb[1]-sv.rgb[1]) > 1e-9 || math.Abs(s0.rgb[2]-sv.rgb[2]) > 1e-9 {
							t.Fatalf("%s vertical periodicity mismatch (scale=%d) at (%.3f,%.3f): %+v vs %+v", name, scale, u, v, s0, sv)
						}
					}
				}
			}

			// Border seam MAE should remain small across the wrapped boundary.
			if report.SeamMAE > 0.12 {
				t.Fatalf("%s seam MAE too large: horiz=%.4f vert=%.4f seam=%.4f", name, report.HorizSeamMAE, report.VertSeamMAE, report.SeamMAE)
			}

			// Verify opaque alpha and non-trivial dynamic range.
			minR, maxR := uint8(255), uint8(0)
			hasColor := false
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, a)
				}
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if r != g || g != b {
					hasColor = true
				}
			}
			if maxR-minR < 80 {
				t.Fatalf("%s dynamic range too narrow: min=%d max=%d", name, minR, maxR)
			}
			if opts.Feature == TexVoronoiCellColor && !hasColor {
				t.Fatalf("cell-color expected non-grayscale RGB output")
			}
		})
	}
}

func TestTexVoronoiMetricsAndMinkowski(t *testing.T) {
	base := DefaultTexVoronoiOptions()
	base.Feature = TexVoronoiF1
	base.Width = 64
	base.Height = 64
	base.Scale = 4
	base.Seed = 5

	eucOpts := base
	eucOpts.Metric = TexVoronoiEuclidean
	eucImg, _, err := GenerateTexVoronoi(eucOpts)
	if err != nil {
		t.Fatalf("euclidean failed: %v", err)
	}

	manOpts := base
	manOpts.Metric = TexVoronoiManhattan
	manImg, _, err := GenerateTexVoronoi(manOpts)
	if err != nil {
		t.Fatalf("manhattan failed: %v", err)
	}

	chebOpts := base
	chebOpts.Metric = TexVoronoiChebyshev
	chebImg, _, err := GenerateTexVoronoi(chebOpts)
	if err != nil {
		t.Fatalf("chebyshev failed: %v", err)
	}

	if bytes.Equal(eucImg.Pix, manImg.Pix) || bytes.Equal(eucImg.Pix, chebImg.Pix) || bytes.Equal(manImg.Pix, chebImg.Pix) {
		t.Fatalf("expected euclidean, manhattan, and chebyshev metrics to produce distinct images")
	}

	// Minkowski with exponent=2.0 should match Euclidean; exponent=1.0 should match Manhattan.
	mink2Opts := base
	mink2Opts.Metric = TexVoronoiMinkowski
	mink2Opts.Exponent = 2.0
	mink2Img, _, err := GenerateTexVoronoi(mink2Opts)
	if err != nil {
		t.Fatalf("minkowski(2) failed: %v", err)
	}
	if !bytes.Equal(eucImg.Pix, mink2Img.Pix) {
		t.Fatalf("expected minkowski exponent=2.0 to match euclidean")
	}

	mink1Opts := base
	mink1Opts.Metric = TexVoronoiMinkowski
	mink1Opts.Exponent = 1.0
	mink1Img, _, err := GenerateTexVoronoi(mink1Opts)
	if err != nil {
		t.Fatalf("minkowski(1) failed: %v", err)
	}
	if !bytes.Equal(manImg.Pix, mink1Img.Pix) {
		t.Fatalf("expected minkowski exponent=1.0 to match manhattan")
	}

	mink05Opts := base
	mink05Opts.Metric = TexVoronoiMinkowski
	mink05Opts.Exponent = 0.5
	mink05Img, _, err := GenerateTexVoronoi(mink05Opts)
	if err != nil {
		t.Fatalf("minkowski(0.5) failed: %v", err)
	}
	if bytes.Equal(eucImg.Pix, mink05Img.Pix) {
		t.Fatalf("expected minkowski exponent=0.5 to differ from euclidean")
	}
}

func TestTexVoronoiRandomnessSmoothnessInvertColors(t *testing.T) {
	base := DefaultTexVoronoiOptions()
	base.Width = 64
	base.Height = 64
	base.Scale = 4
	base.Seed = 7

	// Randomness 0 vs 1.
	regOpts := base
	regOpts.Randomness = 0.0
	regImg, _, err := GenerateTexVoronoi(regOpts)
	if err != nil {
		t.Fatalf("randomness=0 failed: %v", err)
	}
	jitImg, _, err := GenerateTexVoronoi(base)
	if err != nil {
		t.Fatalf("randomness=1 failed: %v", err)
	}
	if bytes.Equal(regImg.Pix, jitImg.Pix) {
		t.Fatalf("expected randomness=0 to differ from randomness=1")
	}

	// Smooth-F1 with smoothness=0 matches F1; smoothness=0.5 differs.
	sf0Opts := base
	sf0Opts.Feature = TexVoronoiSmoothF1
	sf0Opts.Smoothness = 0.0
	sf0Img, _, err := GenerateTexVoronoi(sf0Opts)
	if err != nil {
		t.Fatalf("smooth-f1 smoothness=0 failed: %v", err)
	}
	if !bytes.Equal(jitImg.Pix, sf0Img.Pix) {
		t.Fatalf("expected smooth-f1 with smoothness=0 to match f1")
	}
	sf5Opts := sf0Opts
	sf5Opts.Smoothness = 0.5
	sf5Img, _, err := GenerateTexVoronoi(sf5Opts)
	if err != nil {
		t.Fatalf("smooth-f1 smoothness=0.5 failed: %v", err)
	}
	if bytes.Equal(sf0Img.Pix, sf5Img.Pix) {
		t.Fatalf("expected smooth-f1 with smoothness=0.5 to differ from smoothness=0")
	}

	// Invert flips grayscale channels.
	invOpts := base
	invOpts.Invert = true
	invImg, _, err := GenerateTexVoronoi(invOpts)
	if err != nil {
		t.Fatalf("invert failed: %v", err)
	}
	for i := 0; i < len(jitImg.Pix); i += 4 {
		diff := int(jitImg.Pix[i]) + int(invImg.Pix[i]) - 255
		if diff < -1 || diff > 1 {
			t.Fatalf("invert mismatch at pixel %d: %d + %d != 255", i/4, jitImg.Pix[i], invImg.Pix[i])
		}
	}

	// Color tinting maps grayscale scalar between ColorA and ColorB.
	tintOpts := base
	tintOpts.ColorA = "#ff0000"
	tintOpts.ColorB = "#0000ff"
	tintImg, _, err := GenerateTexVoronoi(tintOpts)
	if err != nil {
		t.Fatalf("color tint failed: %v", err)
	}
	var sawRed, sawBlue bool
	for i := 0; i < len(tintImg.Pix); i += 4 {
		r, g, b := tintImg.Pix[i], tintImg.Pix[i+1], tintImg.Pix[i+2]
		if g != 0 {
			t.Fatalf("expected zero green channel for #ff0000->#0000ff tint, got %d", g)
		}
		if r > 180 {
			sawRed = true
		}
		if b > 150 {
			sawBlue = true
		}
	}
	if !sawRed || !sawBlue {
		t.Fatalf("expected both red and blue tinted pixels (red=%v blue=%v)", sawRed, sawBlue)
	}

	// Different seeds produce different outputs.
	seed2Opts := base
	seed2Opts.Seed = 99
	seed2Img, _, err := GenerateTexVoronoi(seed2Opts)
	if err != nil {
		t.Fatalf("seed=99 failed: %v", err)
	}
	if bytes.Equal(jitImg.Pix, seed2Img.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}
}

func TestTexVoronoiDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexVoronoiOptions()
	opts.Feature = TexVoronoiDistanceToEdge
	opts.Width = 96
	opts.Height = 64
	opts.Scale = 5
	opts.Seed = 42

	img1, _, err := GenerateTexVoronoi(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, _, err := GenerateTexVoronoi(opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("output is not byte-deterministic")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "voronoi.png")
	rep, err := GenerateTexVoronoiFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexVoronoiFile failed: %v", err)
	}
	if rep.Output != outPath || rep.Width != 96 || rep.Height != 64 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open %s: %v", outPath, err)
	}
	decoded, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("decode %s: %v", outPath, err)
	}
	if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("decoded size mismatch: %v", decoded.Bounds())
	}
}

func TestTexVoronoiValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexVoronoiOptions)
	}{
		{"bad feature", func(o *TexVoronoiOptions) { o.Feature = "worley" }},
		{"bad metric", func(o *TexVoronoiOptions) { o.Metric = "cosine" }},
		{"width too small", func(o *TexVoronoiOptions) { o.Width = 8 }},
		{"width too large", func(o *TexVoronoiOptions) { o.Width = 4097 }},
		{"height too small", func(o *TexVoronoiOptions) { o.Height = 8 }},
		{"height too large", func(o *TexVoronoiOptions) { o.Height = 4097 }},
		{"scale negative", func(o *TexVoronoiOptions) { o.Scale = -1 }},
		{"scale too large", func(o *TexVoronoiOptions) { o.Scale = 256 }},
		{"randomness negative", func(o *TexVoronoiOptions) { o.Randomness = -0.1 }},
		{"randomness too large", func(o *TexVoronoiOptions) { o.Randomness = 1.5 }},
		{"randomness NaN", func(o *TexVoronoiOptions) { o.Randomness = math.NaN() }},
		{"smoothness negative", func(o *TexVoronoiOptions) { o.Smoothness = -0.1 }},
		{"smoothness too large", func(o *TexVoronoiOptions) { o.Smoothness = 1.5 }},
		{"exponent too small", func(o *TexVoronoiOptions) { o.Exponent = 0.1 }},
		{"exponent too large", func(o *TexVoronoiOptions) { o.Exponent = 32.0 }},
		{"bad color-a", func(o *TexVoronoiOptions) { o.ColorA = "not-a-color" }},
		{"bad color-b", func(o *TexVoronoiOptions) { o.ColorB = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexVoronoiOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexVoronoi(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexVoronoiFile("", DefaultTexVoronoiOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func TestTexVoronoiWideAndFBMPeriodic(t *testing.T) {
	opts := DefaultTexVoronoiOptions()
	opts.Width, opts.Height = MaxTexVoronoiDim, MinTexVoronoiDim
	opts.Scale = 2
	if _, rep, err := GenerateTexVoronoi(opts); err != nil || rep.Width != 4096 {
		t.Fatalf("4096-wide texture: %+v, %v", rep, err)
	}

	// Every fBm layer has an integer frequency, so the sum stays periodic: sampling one period further gives the same value.
	for _, feature := range []TexVoronoiFeature{TexVoronoiF1, TexVoronoiCrackle, TexVoronoiDistanceToEdge} {
		a := tvorFBM(0, 4, feature, TexVoronoiEuclidean, 0.3, 0.7, 3, 1, 0.25, 2, 5)
		b := tvorFBM(0, 4, feature, TexVoronoiEuclidean, 1.3, 0.7, 3, 1, 0.25, 2, 5)
		if math.Abs(a-b) > 1e-9 {
			t.Fatalf("%s fBm is not periodic: %v vs %v", feature, a, b)
		}
	}
}
