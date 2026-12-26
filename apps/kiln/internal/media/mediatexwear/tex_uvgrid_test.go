package mediatexwear

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTexUVGridAllStyles(t *testing.T) {
	for _, style := range ListTexUVGridStyles() {
		t.Run(style, func(t *testing.T) {
			opts := DefaultTexUVGridOptions()
			opts.Size = 256
			opts.Tiles = 8
			opts.Style = style

			img, rep, err := TexUVGrid(opts)
			if err != nil {
				t.Fatalf("TexUVGrid(%s): %v", style, err)
			}
			if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
				t.Fatalf("got bounds %v, want 256x256", img.Bounds())
			}
			if rep.Size != 256 || rep.Tiles != 8 || rep.SubDiv != 2 || rep.Style != style {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.TilePixels != 32.0 {
				t.Fatalf("got TilePixels=%v, want 32", rep.TilePixels)
			}
			if checker := TexUVGridIsChecker(style); !rep.Labels && style != "radial" && style != "gradient" || rep.Circles == checker || rep.Arrows == checker {
				t.Fatalf("unexpected feature flags in report: %+v", rep)
			}

			// Verify every pixel is opaque.
			for y := range 256 {
				rowOff := y * img.Stride
				for x := range 256 {
					if a := img.Pix[rowOff+x*4+3]; a != 255 {
						t.Fatalf("pixel (%d,%d) alpha=%d, want 255", x, y, a)
					}
				}
			}

			if style == "color" && rep.UniqueColors < 40 {
				t.Fatalf("color style expected many distinct colors, got %d", rep.UniqueColors)
			}
			if style == "mono" {
				// Interior pixels outside the 6px bottom/left axis-tick margin must be strictly monochrome.
				margin := 8
				chromaOutside := 0
				chromaAxis := 0
				for y := range 256 {
					rowOff := y * img.Stride
					for x := range 256 {
						o := rowOff + x*4
						r, g, b := img.Pix[o+0], img.Pix[o+1], img.Pix[o+2]
						isChroma := r != g || g != b
						if x >= margin && y < 256-margin {
							if isChroma {
								chromaOutside++
							}
						} else if isChroma {
							chromaAxis++
						}
					}
				}
				if chromaOutside != 0 {
					t.Fatalf("mono style had %d non-monochrome pixels outside axis ticks", chromaOutside)
				}
				if chromaAxis == 0 {
					t.Fatalf("mono style expected colored U/V axis ticks on edges")
				}
			}
		})
	}
}

func TestTexUVGridFeatureToggles(t *testing.T) {
	base := DefaultTexUVGridOptions()
	base.Size = 256
	base.Tiles = 4

	fullImg, _, err := TexUVGrid(base)
	if err != nil {
		t.Fatalf("TexUVGrid base: %v", err)
	}

	noLabels := base
	noLabels.Labels = false
	noLabelsImg, repNL, err := TexUVGrid(noLabels)
	if err != nil {
		t.Fatalf("TexUVGrid noLabels: %v", err)
	}
	if repNL.Labels {
		t.Fatalf("expected Labels=false in report")
	}
	if bytes.Equal(fullImg.Pix, noLabelsImg.Pix) {
		t.Fatalf("Labels=true and Labels=false produced identical images")
	}

	noCircles := base
	noCircles.Circles = false
	noCirclesImg, repNC, err := TexUVGrid(noCircles)
	if err != nil {
		t.Fatalf("TexUVGrid noCircles: %v", err)
	}
	if repNC.Circles {
		t.Fatalf("expected Circles=false in report")
	}
	if bytes.Equal(fullImg.Pix, noCirclesImg.Pix) {
		t.Fatalf("Circles=true and Circles=false produced identical images")
	}

	noArrows := base
	noArrows.Arrows = false
	noArrowsImg, repNA, err := TexUVGrid(noArrows)
	if err != nil {
		t.Fatalf("TexUVGrid noArrows: %v", err)
	}
	if repNA.Arrows {
		t.Fatalf("expected Arrows=false in report")
	}
	if bytes.Equal(fullImg.Pix, noArrowsImg.Pix) {
		t.Fatalf("Arrows=true and Arrows=false produced identical images")
	}

	// Verify Circles toggle also differs cleanly in texel style.
	texelOn := base
	texelOn.Style = "texel"
	texelOff := texelOn
	texelOff.Circles = false
	tOn, _, err := TexUVGrid(texelOn)
	if err != nil {
		t.Fatalf("texel on: %v", err)
	}
	tOff, _, err := TexUVGrid(texelOff)
	if err != nil {
		t.Fatalf("texel off: %v", err)
	}
	if bytes.Equal(tOn.Pix, tOff.Pix) {
		t.Fatalf("texel style Circles=true vs false produced identical images")
	}
}

func TestTexUVGridSizesAndTiles(t *testing.T) {
	cases := []struct {
		size   int
		tiles  int
		subDiv int
	}{
		{size: 128, tiles: 4, subDiv: 2},
		{size: 512, tiles: 8, subDiv: 2},
		{size: 512, tiles: 16, subDiv: 4},
		{size: 64, tiles: 26, subDiv: 1},
	}

	for _, tc := range cases {
		opts := DefaultTexUVGridOptions()
		opts.Size = tc.size
		opts.Tiles = tc.tiles
		opts.SubDiv = tc.subDiv

		img, rep, err := TexUVGrid(opts)
		if err != nil {
			t.Fatalf("TexUVGrid(%+v): %v", tc, err)
		}
		if img.Bounds() != image.Rect(0, 0, tc.size, tc.size) {
			t.Fatalf("got bounds %v, want %dx%d", img.Bounds(), tc.size, tc.size)
		}
		if rep.Tiles != tc.tiles || rep.SubDiv != tc.subDiv {
			t.Fatalf("unexpected report: %+v", rep)
		}
	}
}

func TestTexUVGridDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexUVGridOptions()
	opts.Size = 256
	opts.Tiles = 8
	opts.Style = "color"

	img1, rep1, err := TexUVGrid(opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, rep2, err := TexUVGrid(opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("TexUVGrid is not deterministic")
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	outPath := filepath.Join(t.TempDir(), "sub", "uvgrid.png")
	fileRep, err := TexUVGridFile(outPath, opts)
	if err != nil {
		t.Fatalf("TexUVGridFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("got Output=%q, want %q", fileRep.Output, outPath)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read PNG: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 256 || decoded.Bounds().Dy() != 256 {
		t.Fatalf("decoded bounds %v, want 256x256", decoded.Bounds())
	}
	// Spot-check center pixel matches in-memory render.
	r1, g1, b1, a1 := img1.At(128, 128).RGBA()
	r2, g2, b2, a2 := decoded.At(128, 128).RGBA()
	if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
		t.Fatalf("decoded pixel mismatch at (128,128)")
	}
}

func TestTexUVGridInvalidOptions(t *testing.T) {
	base := DefaultTexUVGridOptions()

	cases := []struct {
		name   string
		mutate func(*TexUVGridOptions)
	}{
		{"size too small", func(o *TexUVGridOptions) { o.Size = 32 }},
		{"size too large", func(o *TexUVGridOptions) { o.Size = 8192 }},
		{"tiles too small", func(o *TexUVGridOptions) { o.Tiles = 1 }},
		{"tiles too large", func(o *TexUVGridOptions) { o.Tiles = 27 }},
		{"subdiv too small", func(o *TexUVGridOptions) { o.SubDiv = 0 }},
		{"subdiv too large", func(o *TexUVGridOptions) { o.SubDiv = 9 }},
		{"unknown style", func(o *TexUVGridOptions) { o.Style = "rainbow" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := TexUVGrid(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := TexUVGridFile("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
