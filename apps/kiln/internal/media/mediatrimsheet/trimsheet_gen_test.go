package mediatrimsheet

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestTrimSheetAllStyles(t *testing.T) {
	styles := TrimStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 trimpack styles, got %d", len(styles))
	}

	expectedStripCounts := map[TrimStyle]int{
		TrimStyleSciFi:      7,
		TrimStyleMedieval:   6,
		TrimStyleIndustrial: 6,
		TrimStyleWood:       6,
	}

	for _, name := range styles {
		st := TrimStyle(name)
		t.Run(name, func(t *testing.T) {
			const sz = 256
			res, err := GenerateTrimSheet(TrimSheetOptions{
				Style: st,
				Size:  sz,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("GenerateTrimSheet(%s) failed: %v", name, err)
			}
			if res.Style != st || res.Size != sz || res.BitDepth != DefaultTrimPackBitDepth {
				t.Fatalf("unexpected metadata: style=%s size=%d bitDepth=%d", res.Style, res.Size, res.BitDepth)
			}
			if want := expectedStripCounts[st]; len(res.Strips) != want {
				t.Fatalf("%s: got %d strips, want %d", name, len(res.Strips), want)
			}

			// 1. Verify non-overlapping contiguous V-bands covering [0, 1] and exact pixel bounds.
			seenNames := make(map[string]bool, len(res.Strips))
			prevV := 0.0
			prevY := 0
			for i, strip := range res.Strips {
				if strip.Name == "" || seenNames[strip.Name] {
					t.Fatalf("%s strip[%d]: invalid or duplicate name %q", name, i, strip.Name)
				}
				seenNames[strip.Name] = true
				if strip.U0 != 0.0 || strip.U1 != 1.0 || !strip.TileU {
					t.Fatalf("%s strip %s: unexpected U band [%v, %v] tileU=%v", name, strip.Name, strip.U0, strip.U1, strip.TileU)
				}
				if math.Abs(strip.V0-prevV) > 1e-12 {
					t.Fatalf("%s strip %s: V0=%v does not match previous V1=%v", name, strip.Name, strip.V0, prevV)
				}
				if strip.V1 <= strip.V0 || strip.V1 > 1.0+1e-12 {
					t.Fatalf("%s strip %s: invalid V range [%v, %v]", name, strip.Name, strip.V0, strip.V1)
				}
				if strip.PixelY[0] != prevY || strip.PixelY[1] <= strip.PixelY[0] {
					t.Fatalf("%s strip %s: invalid PixelY=%v (prevY=%d)", name, strip.Name, strip.PixelY, prevY)
				}
				wantRect := [4]int{0, strip.PixelY[0], sz, strip.PixelY[1] - strip.PixelY[0]}
				if strip.PixelRect != wantRect {
					t.Fatalf("%s strip %s: PixelRect=%v, want %v", name, strip.Name, strip.PixelRect, wantRect)
				}
				prevV = strip.V1
				prevY = strip.PixelY[1]
			}
			if math.Abs(prevV-1.0) > 1e-12 || prevY != sz {
				t.Fatalf("%s: strips do not cover [0, 1] / [0, %d): endV=%v endY=%d", name, sz, prevV, prevY)
			}

			// 2. Verify valid OpenGL (+Y-up) tangent-space normal map in every strip.
			for _, strip := range res.Strips {
				tilted := 0
				for y := strip.PixelY[0]; y < strip.PixelY[1]; y++ {
					row := y * res.Normal.Stride
					for x := range sz {
						off := row + x*4
						rx := res.Normal.Pix[off+0]
						ry := res.Normal.Pix[off+1]
						rz := res.Normal.Pix[off+2]
						ra := res.Normal.Pix[off+3]
						if ra != 255 {
							t.Fatalf("%s/%s: normal alpha=%d, want 255", name, strip.Name, ra)
						}
						if rz < 128 {
							t.Fatalf("%s/%s: normal Z=%d < 128 at (%d,%d)", name, strip.Name, rz, x, y)
						}
						nx := float64(rx)/127.5 - 1.0
						ny := float64(ry)/127.5 - 1.0
						nz := float64(rz)/127.5 - 1.0
						length := math.Sqrt(nx*nx + ny*ny + nz*nz)
						if math.Abs(length-1.0) > 0.05 {
							t.Fatalf("%s/%s: non-unit normal len=%.4f at (%d,%d)", name, strip.Name, length, x, y)
						}
						if math.Abs(float64(int(rx)-128)) > 6 || math.Abs(float64(int(ry)-128)) > 6 {
							tilted++
						}
					}
				}
				if tilted == 0 {
					t.Fatalf("%s/%s: expected height-derived tilted normals, got flat normal band", name, strip.Name)
				}
			}

			// 3. Verify ORM channels (R=AO, G=Roughness, B=Metallic, A=255).
			var minAO, maxMetal uint8 = 255, 0
			var minRough, maxRough uint8 = 255, 0
			for i := 0; i < len(res.ORM.Pix); i += 4 {
				ao := res.ORM.Pix[i+0]
				rough := res.ORM.Pix[i+1]
				metal := res.ORM.Pix[i+2]
				a := res.ORM.Pix[i+3]
				if a != 255 {
					t.Fatalf("%s: ORM alpha=%d, want 255", name, a)
				}
				if ao < minAO {
					minAO = ao
				}
				if rough < minRough {
					minRough = rough
				}
				if rough > maxRough {
					maxRough = rough
				}
				if metal > maxMetal {
					maxMetal = metal
				}
			}
			if minAO > 180 {
				t.Fatalf("%s: expected occluded crevices in AO (minAO <= 180), got %d", name, minAO)
			}
			if maxRough-minRough < 30 {
				t.Fatalf("%s: expected roughness variation >= 30, got [%d, %d]", name, minRough, maxRough)
			}
			if maxMetal < 180 {
				t.Fatalf("%s: expected metallic trim features (maxMetal >= 180), got %d", name, maxMetal)
			}

			// 4. Verify 16-bit height map has real dynamic range.
			h16, ok := res.Height.(*image.Gray16)
			if !ok {
				t.Fatalf("%s: expected *image.Gray16 height map, got %T", name, res.Height)
			}
			var minH, maxH uint16 = 65535, 0
			for y := range sz {
				for x := range sz {
					v := h16.Gray16At(x, y).Y
					if v < minH {
						minH = v
					}
					if v > maxH {
						maxH = v
					}
				}
			}
			if maxH-minH < 15000 {
				t.Fatalf("%s: expected strong height dynamic range, got [%d, %d]", name, minH, maxH)
			}
		})
	}
}

func TestTrimSheetSeamlessUWrap(t *testing.T) {
	// 1. Exact analytical periodicity check: evalTrimStripPixel(kind, u, lv) == evalTrimStripPixel(kind, u+1, lv)
	// for every strip in every style.
	for _, name := range TrimStyles() {
		st := TrimStyle(name)
		defs := trimStyleDefs(st)
		for _, d := range defs {
			seed := uint64(12345) ^ uint64(d.kind+1)*9973
			for _, lv := range []float64{0.05, 0.25, 0.5, 0.75, 0.95} {
				for _, u := range []float64{0.0, 0.001, 0.125, 0.333, 0.75, 0.999} {
					r0, g0, b0, h0, ao0, ro0, m0 := evalTrimStripPixel(d.kind, u, lv, seed)
					r1, g1, b1, h1, ao1, ro1, m1 := evalTrimStripPixel(d.kind, u+1.0, lv, seed)
					const eps = 1e-9
					if math.Abs(r0-r1) > eps || math.Abs(g0-g1) > eps || math.Abs(b0-b1) > eps ||
						math.Abs(h0-h1) > eps || math.Abs(ao0-ao1) > eps || math.Abs(ro0-ro1) > eps || math.Abs(m0-m1) > eps {
						t.Fatalf("%s/%s not U-periodic at u=%v lv=%v: (%.6f,%.6f,%.6f,%.6f) vs (%.6f,%.6f,%.6f,%.6f)",
							name, d.name, u, lv, r0, g0, b0, h0, r1, g1, b1, h1)
					}
				}
			}
		}
	}

	// 2. Rasterized pixel wrap continuity check between x=0 and x=W-1 vs interior adjacent columns.
	for _, name := range TrimStyles() {
		st := TrimStyle(name)
		t.Run(name, func(t *testing.T) {
			const sz = 256
			res, err := GenerateTrimSheet(TrimSheetOptions{
				Style: st,
				Size:  sz,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("GenerateTrimSheet(%s): %v", name, err)
			}

			checkWrap := func(label string, img *image.NRGBA) {
				var seamDiff, interiorDiff float64
				for y := range sz {
					row := y * img.Stride
					off0 := row
					off1 := row + 4
					offLast := row + (sz-1)*4
					for c := range 3 {
						seamDiff += math.Abs(float64(img.Pix[off0+c]) - float64(img.Pix[offLast+c]))
						interiorDiff += math.Abs(float64(img.Pix[off0+c]) - float64(img.Pix[off1+c]))
					}
				}
				seamAvg := seamDiff / float64(sz*3)
				intAvg := interiorDiff / float64(sz*3)
				// Across a seamless wrap seam, the mean adjacent-pixel delta must be comparable to interior deltas.
				limit := math.Max(intAvg*2.2+2.0, 6.0)
				if seamAvg > limit {
					t.Fatalf("%s %s U-seam discontinuity: seamAvg=%.2f > limit=%.2f (interiorAvg=%.2f)",
						name, label, seamAvg, limit, intAvg)
				}
			}

			checkWrap("albedo", res.Albedo)
			checkWrap("normal", res.Normal)
			checkWrap("orm", res.ORM)
		})
	}
}

func TestTrimSheetDeterminismAndBitDepth(t *testing.T) {
	opts := TrimSheetOptions{
		Style:    TrimStyleIndustrial,
		Size:     128,
		Seed:     99,
		BitDepth: 8,
	}
	a, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("first GenerateTrimSheet: %v", err)
	}
	b, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("second GenerateTrimSheet: %v", err)
	}

	if !bytes.Equal(a.Albedo.Pix, b.Albedo.Pix) {
		t.Fatalf("albedo is not deterministic")
	}
	if !bytes.Equal(a.Normal.Pix, b.Normal.Pix) {
		t.Fatalf("normal is not deterministic")
	}
	if !bytes.Equal(a.ORM.Pix, b.ORM.Pix) {
		t.Fatalf("orm is not deterministic")
	}
	ha, okA := a.Height.(*image.Gray)
	hb, okB := b.Height.(*image.Gray)
	if !okA || !okB {
		t.Fatalf("expected 8-bit *image.Gray height, got %T and %T", a.Height, b.Height)
	}
	if !bytes.Equal(ha.Pix, hb.Pix) {
		t.Fatalf("height is not deterministic")
	}

	// Different seed must produce different pixels.
	opts.Seed = 100
	c, err := GenerateTrimSheet(opts)
	if err != nil {
		t.Fatalf("third GenerateTrimSheet: %v", err)
	}
	if bytes.Equal(a.Albedo.Pix, c.Albedo.Pix) {
		t.Fatalf("different seeds produced identical albedo")
	}
}

func TestTrimSheetValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TrimSheetOptions
	}{
		{"bad style", TrimSheetOptions{Style: "cyberpunk"}},
		{"too small", TrimSheetOptions{Size: 16}},
		{"too large", TrimSheetOptions{Size: 8192}},
		{"negative width", TrimSheetOptions{WorldWidth: -1}},
		{"negative normal strength", TrimSheetOptions{NormalStrength: -2}},
		{"bad bit depth", TrimSheetOptions{BitDepth: 12}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := GenerateTrimSheet(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
