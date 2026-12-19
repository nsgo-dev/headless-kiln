package mediatrimsheet

import (
	"bytes"
	"math"
	"testing"
)

func TestBakeCausticsAllStyles(t *testing.T) {
	for _, name := range CausticStyles() {
		style, err := ParseCausticStyle(name)
		if err != nil {
			t.Fatalf("ParseCausticStyle(%q): %v", name, err)
		}
		res, err := BakeCaustics(CausticOptions{
			Style:      style,
			Cols:       4,
			Rows:       2,
			FrameSize:  32,
			Scale:      1,
			Dispersion: 0.25,
			Seed:       42,
			WithHeight: true,
		})
		if err != nil {
			t.Fatalf("BakeCaustics(%s): %v", style, err)
		}
		if res.Frames != 8 || res.Width != 128 || res.Height != 64 {
			t.Fatalf("style %s: got %d frames %dx%d, want 8 frames 128x64", style, res.Frames, res.Width, res.Height)
		}
		if res.Caustics.Bounds().Dx() != 128 || res.Caustics.Bounds().Dy() != 64 {
			t.Fatalf("style %s: caustics bounds %v", style, res.Caustics.Bounds())
		}
		if res.WaterNormal.Bounds().Dx() != 128 || res.WaterNormal.Bounds().Dy() != 64 {
			t.Fatalf("style %s: normal bounds %v", style, res.WaterNormal.Bounds())
		}
		if res.WaterHeight == nil || res.WaterHeight.Bounds().Dx() != 128 || res.WaterHeight.Bounds().Dy() != 64 {
			t.Fatalf("style %s: height bounds invalid", style)
		}

		// Verify non-trivial luminance and contrast in caustics.
		minL, maxL := 255.0, 0.0
		for i := 0; i < len(res.Caustics.Pix); i += 4 {
			l := 0.299*float64(res.Caustics.Pix[i]) + 0.587*float64(res.Caustics.Pix[i+1]) + 0.114*float64(res.Caustics.Pix[i+2])
			if l < minL {
				minL = l
			}
			if l > maxL {
				maxL = l
			}
			if res.Caustics.Pix[i+3] != 255 {
				t.Fatalf("style %s: expected opaque alpha 255, got %d", style, res.Caustics.Pix[i+3])
			}
		}
		if maxL-minL < 40 {
			t.Errorf("style %s: caustic luminance range too flat: min=%.1f max=%.1f", style, minL, maxL)
		}
	}
}

func TestCausticsExactTorusPeriodicity(t *testing.T) {
	// Mathematical guarantee on T^2 x S^1: shifting u, v, or t by 1 must produce identical results.
	coords := [][3]float64{
		{0.0, 0.0, 0.0},
		{0.13, 0.71, 0.25},
		{0.5, 0.5, 0.5},
		{0.89, 0.37, 0.875},
	}
	for _, name := range CausticStyles() {
		style := CausticStyle(name)
		seed := uint64(7) ^ 0x9e3779b97f4a7c15
		for _, c := range coords {
			u, v, tm := c[0], c[1], c[2]
			r0, g0, b0, h0 := evalCausticPixel(style, u, v, tm, 2, 0.3, seed)

			// X wrap: u + 1
			rx, gx, bx, hx := evalCausticPixel(style, u+1.0, v, tm, 2, 0.3, seed)
			if math.Abs(r0-rx) > 1e-11 || math.Abs(g0-gx) > 1e-11 || math.Abs(b0-bx) > 1e-11 || math.Abs(h0-hx) > 1e-11 {
				t.Fatalf("style %s X-wrap mismatch at (%v,%v,%v): (%v,%v,%v,%v) vs (%v,%v,%v,%v)",
					style, u, v, tm, r0, g0, b0, h0, rx, gx, bx, hx)
			}

			// Y wrap: v + 1
			ry, gy, by, hy := evalCausticPixel(style, u, v+1.0, tm, 2, 0.3, seed)
			if math.Abs(r0-ry) > 1e-11 || math.Abs(g0-gy) > 1e-11 || math.Abs(b0-by) > 1e-11 || math.Abs(h0-hy) > 1e-11 {
				t.Fatalf("style %s Y-wrap mismatch at (%v,%v,%v): (%v,%v,%v,%v) vs (%v,%v,%v,%v)",
					style, u, v, tm, r0, g0, b0, h0, ry, gy, by, hy)
			}

			// Time wrap: t + 1
			rt, gt, bt, ht := evalCausticPixel(style, u, v, tm+1.0, 2, 0.3, seed)
			if math.Abs(r0-rt) > 1e-11 || math.Abs(g0-gt) > 1e-11 || math.Abs(b0-bt) > 1e-11 || math.Abs(h0-ht) > 1e-11 {
				t.Fatalf("style %s T-wrap mismatch at (%v,%v,%v): (%v,%v,%v,%v) vs (%v,%v,%v,%v)",
					style, u, v, tm, r0, g0, b0, h0, rt, gt, bt, ht)
			}
		}
	}
}

func TestCausticsSpatialTileabilityPerFrame(t *testing.T) {
	const (
		cols      = 2
		rows      = 2
		frameSize = 64
	)
	for _, name := range CausticStyles() {
		style := CausticStyle(name)
		res, err := BakeCaustics(CausticOptions{
			Style:      style,
			Cols:       cols,
			Rows:       rows,
			FrameSize:  frameSize,
			Dispersion: 0.2,
			Seed:       11,
		})
		if err != nil {
			t.Fatalf("BakeCaustics(%s): %v", style, err)
		}

		for f := range res.Frames {
			ox := (f % cols) * frameSize
			oy := (f / cols) * frameSize
			for imgName, img := range map[string]*struct {
				pix    []uint8
				stride int
			}{
				"caustics": {res.Caustics.Pix, res.Caustics.Stride},
				"normal":   {res.WaterNormal.Pix, res.WaterNormal.Stride},
			} {
				pixDiff := func(x0, y0, x1, y1 int) float64 {
					o0 := (oy+y0)*img.stride + (ox+x0)*4
					o1 := (oy+y1)*img.stride + (ox+x1)*4
					d := math.Abs(float64(img.pix[o0+0])-float64(img.pix[o1+0])) +
						math.Abs(float64(img.pix[o0+1])-float64(img.pix[o1+1])) +
						math.Abs(float64(img.pix[o0+2])-float64(img.pix[o1+2]))
					return d / (3.0 * 255.0)
				}
				var seamX, maxColX, seamY, maxRowY float64
				for y := range frameSize {
					seamX += pixDiff(0, y, frameSize-1, y)
				}
				seamX /= float64(frameSize)
				for x := range frameSize - 1 {
					var col float64
					for y := range frameSize {
						col += pixDiff(x, y, x+1, y)
					}
					col /= float64(frameSize)
					if col > maxColX {
						maxColX = col
					}
				}

				for x := range frameSize {
					seamY += pixDiff(x, 0, x, frameSize-1)
				}
				seamY /= float64(frameSize)
				for y := range frameSize - 1 {
					var row float64
					for x := range frameSize {
						row += pixDiff(x, y, x, y+1)
					}
					row /= float64(frameSize)
					if row > maxRowY {
						maxRowY = row
					}
				}

				// Wrap column/row gradient must not exceed interior column/row gradients (no tiling seam).
				if seamX > maxColX*1.15+0.01 {
					t.Errorf("style %s frame %d %s X seam exceeds interior max: seam=%.4f maxInterior=%.4f", style, f, imgName, seamX, maxColX)
				}
				if seamY > maxRowY*1.15+0.01 {
					t.Errorf("style %s frame %d %s Y seam exceeds interior max: seam=%.4f maxInterior=%.4f", style, f, imgName, seamY, maxRowY)
				}
			}
		}
	}
}

func TestCausticsTemporalLoopSmoothness(t *testing.T) {
	const (
		cols      = 4
		rows      = 4
		frameSize = 32
	)
	for _, name := range CausticStyles() {
		style := CausticStyle(name)
		res, err := BakeCaustics(CausticOptions{
			Style:      style,
			Cols:       cols,
			Rows:       rows,
			FrameSize:  frameSize,
			Dispersion: 0.2,
			Seed:       5,
		})
		if err != nil {
			t.Fatalf("BakeCaustics(%s): %v", style, err)
		}

		frameDiff := func(f0, f1 int) float64 {
			ox0, oy0 := (f0%cols)*frameSize, (f0/cols)*frameSize
			ox1, oy1 := (f1%cols)*frameSize, (f1/cols)*frameSize
			var sum float64
			for py := range frameSize {
				r0 := (oy0 + py) * res.Caustics.Stride
				r1 := (oy1 + py) * res.Caustics.Stride
				for px := range frameSize {
					o0 := r0 + (ox0+px)*4
					o1 := r1 + (ox1+px)*4
					sum += math.Abs(float64(res.Caustics.Pix[o0+0]) - float64(res.Caustics.Pix[o1+0]))
					sum += math.Abs(float64(res.Caustics.Pix[o0+1]) - float64(res.Caustics.Pix[o1+1]))
					sum += math.Abs(float64(res.Caustics.Pix[o0+2]) - float64(res.Caustics.Pix[o1+2]))
				}
			}
			return sum / float64(frameSize*frameSize*3*255)
		}

		var interiorSum float64
		for f := 0; f < res.Frames-1; f++ {
			interiorSum += frameDiff(f, f+1)
		}
		meanInterior := interiorSum / float64(res.Frames-1)
		wrapDelta := frameDiff(res.Frames-1, 0)

		if meanInterior < 0.005 {
			t.Errorf("style %s: animation appears static (meanInterior=%.5f)", style, meanInterior)
		}
		// Wrap step from last frame back to frame 0 must be as smooth as interior frame steps.
		if wrapDelta > meanInterior*1.5+0.01 {
			t.Errorf("style %s: temporal loop pop detected: wrapDelta=%.4f vs meanInterior=%.4f", style, wrapDelta, meanInterior)
		}
	}
}

func TestCausticsWaterNormalsValidUnitPlusZ(t *testing.T) {
	for _, name := range CausticStyles() {
		style := CausticStyle(name)
		res, err := BakeCaustics(CausticOptions{
			Style:          style,
			Cols:           2,
			Rows:           2,
			FrameSize:      32,
			NormalStrength: 2.5,
			Seed:           9,
		})
		if err != nil {
			t.Fatalf("BakeCaustics(%s): %v", style, err)
		}

		minNX, maxNX := 1.0, -1.0
		minNY, maxNY := 1.0, -1.0
		for i := 0; i < len(res.WaterNormal.Pix); i += 4 {
			nx := (float64(res.WaterNormal.Pix[i+0])/255.0)*2.0 - 1.0
			ny := (float64(res.WaterNormal.Pix[i+1])/255.0)*2.0 - 1.0
			nz := (float64(res.WaterNormal.Pix[i+2])/255.0)*2.0 - 1.0
			if res.WaterNormal.Pix[i+3] != 255 {
				t.Fatalf("style %s: normal alpha %d != 255", style, res.WaterNormal.Pix[i+3])
			}
			if nz <= 0 {
				t.Fatalf("style %s: expected +Z tangent normal, got nz=%.4f", style, nz)
			}
			length := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if math.Abs(length-1.0) > 0.03 {
				t.Fatalf("style %s: non-unit normal (%.3f, %.3f, %.3f) len=%.4f", style, nx, ny, nz, length)
			}
			if nx < minNX {
				minNX = nx
			}
			if nx > maxNX {
				maxNX = nx
			}
			if ny < minNY {
				minNY = ny
			}
			if ny > maxNY {
				maxNY = ny
			}
		}
		if maxNX-minNX < 0.1 || maxNY-minNY < 0.1 {
			t.Errorf("style %s: water normals too flat: nx=[%.3f,%.3f] ny=[%.3f,%.3f]", style, minNX, maxNX, minNY, maxNY)
		}
	}
}

func TestCausticsChromaticDispersion(t *testing.T) {
	noDisp, err := BakeCaustics(CausticOptions{
		Style:      CausticStylePool,
		Cols:       2,
		Rows:       2,
		FrameSize:  48,
		Dispersion: 0.0,
		Seed:       3,
	})
	if err != nil {
		t.Fatalf("BakeCaustics(dispersion=0): %v", err)
	}
	withDisp, err := BakeCaustics(CausticOptions{
		Style:      CausticStylePool,
		Cols:       2,
		Rows:       2,
		FrameSize:  48,
		Dispersion: 0.75,
		Seed:       3,
	})
	if err != nil {
		t.Fatalf("BakeCaustics(dispersion=0.75): %v", err)
	}

	if bytes.Equal(noDisp.Caustics.Pix, withDisp.Caustics.Pix) {
		t.Fatalf("expected chromatic dispersion to alter caustics.png pixels")
	}
	// Water normal map is geometric and unaffected by optical chromatic dispersion.
	if !bytes.Equal(noDisp.WaterNormal.Pix, withDisp.WaterNormal.Pix) {
		t.Fatalf("expected water_normal.png to remain identical regardless of chromatic dispersion")
	}

	// Measure R-B divergence difference when dispersion is enabled.
	var rbDiffDelta float64
	nPix := len(noDisp.Caustics.Pix) / 4
	for i := 0; i < len(noDisp.Caustics.Pix); i += 4 {
		d0 := float64(noDisp.Caustics.Pix[i+0]) - float64(noDisp.Caustics.Pix[i+2])
		d1 := float64(withDisp.Caustics.Pix[i+0]) - float64(withDisp.Caustics.Pix[i+2])
		rbDiffDelta += math.Abs(d1 - d0)
	}
	rbDiffDelta /= float64(nPix)
	if rbDiffDelta < 1.5 {
		t.Errorf("expected measurable RGB chromatic divergence, got mean |Δ(R-B)| = %.3f", rbDiffDelta)
	}
}

func TestCausticsDeterminism(t *testing.T) {
	opts := CausticOptions{
		Style:      CausticStyleOcean,
		Cols:       2,
		Rows:       2,
		FrameSize:  32,
		Scale:      2,
		Dispersion: 0.35,
		Seed:       12345,
		WithHeight: true,
	}
	a, err := BakeCaustics(opts)
	if err != nil {
		t.Fatalf("first BakeCaustics: %v", err)
	}
	b, err := BakeCaustics(opts)
	if err != nil {
		t.Fatalf("second BakeCaustics: %v", err)
	}
	if !bytes.Equal(a.Caustics.Pix, b.Caustics.Pix) {
		t.Fatalf("caustics output is not deterministic")
	}
	if !bytes.Equal(a.WaterNormal.Pix, b.WaterNormal.Pix) {
		t.Fatalf("water normal output is not deterministic")
	}
	if !bytes.Equal(a.WaterHeight.Pix, b.WaterHeight.Pix) {
		t.Fatalf("water height output is not deterministic")
	}
}

func TestCausticsValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CausticOptions
	}{
		{"bad style", CausticOptions{Style: "invalid"}},
		{"cols too high", CausticOptions{Cols: 32}},
		{"frame size too small", CausticOptions{FrameSize: 4}},
		{"dispersion negative", CausticOptions{Dispersion: -0.1}},
		{"dispersion > 1", CausticOptions{Dispersion: 1.5}},
		{"negative normal strength", CausticOptions{NormalStrength: -1}},
		{"scale too high", CausticOptions{Scale: 99}},
	}
	for _, tc := range cases {
		if _, err := BakeCaustics(tc.opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}
